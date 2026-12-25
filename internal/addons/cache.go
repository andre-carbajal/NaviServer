package addons

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"naviserver/internal/domain"
)

func addonCacheFilePath(addonDir string) string {
	return filepath.Join(addonDir, ".cache", "naviserver-addons.json")
}

func addonProvenanceFilePath(addonDir string) string {
	return filepath.Join(addonDir, ".cache", "naviserver-addon-provenance.json")
}

func readAddonProvenance(addonDir string) (*addonProvenanceStore, error) {
	content, err := os.ReadFile(addonProvenanceFilePath(addonDir))
	if err != nil {
		return nil, err
	}
	var store addonProvenanceStore
	if err := json.Unmarshal(content, &store); err != nil {
		return nil, err
	}
	if store.SchemaVersion != addonProvenanceSchemaVersion {
		return nil, fmt.Errorf("addon provenance schema mismatch")
	}
	if store.Entries == nil {
		store.Entries = map[string]addonProvenanceEntry{}
	}
	return &store, nil
}

func writeAddonProvenance(addonDir string, store *addonProvenanceStore) error {
	if store == nil {
		return fmt.Errorf("addon provenance store is nil")
	}
	if store.Entries == nil {
		store.Entries = map[string]addonProvenanceEntry{}
	}
	store.SchemaVersion = addonProvenanceSchemaVersion
	store.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	cacheDir := filepath.Dir(addonProvenanceFilePath(addonDir))
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return err
	}
	target := addonProvenanceFilePath(addonDir)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, payload, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

func validAddonProvenanceSource(source AddonSource) bool {
	return source == AddonSourceModrinth || source == AddonSourceCurseForge
}

func (store *addonProvenanceStore) entryForItem(item scannedAddonFile) (addonProvenanceEntry, bool) {
	if store == nil {
		return addonProvenanceEntry{}, false
	}
	entry, ok := store.Entries[item.fileName]
	if !ok || !validAddonProvenanceSource(entry.Source) {
		return addonProvenanceEntry{}, false
	}
	if entry.Size != item.size || entry.ModifiedAtUnix != item.modifiedAt.UnixNano() {
		return addonProvenanceEntry{}, false
	}
	return entry, true
}

func addonProvenanceRevision(store *addonProvenanceStore) string {
	if store == nil {
		return ""
	}
	if strings.TrimSpace(store.UpdatedAt) != "" {
		return store.UpdatedAt
	}
	return strconv.Itoa(len(store.Entries))
}

func (m *Manager) recordAddonProvenance(addonDir, fileName string, entry addonProvenanceEntry) error {
	if !validAddonProvenanceSource(entry.Source) {
		return fmt.Errorf("invalid addon provenance source %q", entry.Source)
	}
	info, err := os.Stat(filepath.Join(addonDir, fileName))
	if err != nil {
		return err
	}
	entry.Size = info.Size()
	entry.ModifiedAtUnix = info.ModTime().UnixNano()

	m.provenanceMu.Lock()
	defer m.provenanceMu.Unlock()
	store, err := readAddonProvenance(addonDir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("failed to read addon provenance: %w", err)
		}
		store = &addonProvenanceStore{Entries: map[string]addonProvenanceEntry{}}
	}
	store.Entries[filepath.Base(fileName)] = entry
	return writeAddonProvenance(addonDir, store)
}

func (m *Manager) removeAddonProvenance(addonDir, fileName string) error {
	m.provenanceMu.Lock()
	defer m.provenanceMu.Unlock()
	store, err := readAddonProvenance(addonDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to read addon provenance: %w", err)
	}
	key := filepath.Base(fileName)
	if _, ok := store.Entries[key]; !ok {
		return nil
	}
	delete(store.Entries, key)
	return writeAddonProvenance(addonDir, store)
}

func (m *Manager) renameAddonProvenance(addonDir, oldFileName, newFileName string) error {
	m.provenanceMu.Lock()
	defer m.provenanceMu.Unlock()
	store, err := readAddonProvenance(addonDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to read addon provenance: %w", err)
	}
	oldKey := filepath.Base(oldFileName)
	entry, ok := store.Entries[oldKey]
	if !ok {
		return nil
	}
	newKey := filepath.Base(newFileName)
	if info, statErr := os.Stat(filepath.Join(addonDir, newKey)); statErr == nil {
		entry.Size = info.Size()
		entry.ModifiedAtUnix = info.ModTime().UnixNano()
	}
	delete(store.Entries, oldKey)
	store.Entries[newKey] = entry
	return writeAddonProvenance(addonDir, store)
}

func applyAddonProvenanceFallback(addon *Addon, entry addonProvenanceEntry) {
	addon.Source = entry.Source
	addon.Status = AddonStatusInstalled
	addon.ProjectID = entry.ProjectID
	addon.VersionID = entry.VersionID
	if entry.Source == AddonSourceCurseForge && entry.FileID > 0 {
		addon.VersionID = strconv.FormatInt(entry.FileID, 10)
	}
}

func readPersistentAddonCache(addonDir string, srv *domain.Server, addonType AddonType) (*persistentAddonCache, error) {
	content, err := os.ReadFile(addonCacheFilePath(addonDir))
	if err != nil {
		return nil, err
	}
	var cache persistentAddonCache
	if err := json.Unmarshal(content, &cache); err != nil {
		return nil, err
	}
	if cache.SchemaVersion != 1 || cache.ServerID != srv.ID || cache.Loader != srv.Loader || cache.Version != srv.Version || cache.AddonType != addonType {
		return nil, fmt.Errorf("addon cache metadata mismatch")
	}
	if cache.Entries == nil {
		cache.Entries = map[string]persistentAddonEntry{}
	}
	return &cache, nil
}

func writePersistentAddonCache(addonDir string, srv *domain.Server, addonType AddonType, response *ListResponse) error {
	cache := persistentAddonCache{
		SchemaVersion: 1,
		ServerID:      srv.ID,
		Loader:        srv.Loader,
		Version:       srv.Version,
		AddonType:     addonType,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Entries:       make(map[string]persistentAddonEntry, len(response.Items)),
	}
	for _, addon := range response.Items {
		cache.Entries[addon.FileName] = persistentAddonEntry{
			Size:           addon.Size,
			ModifiedAtUnix: addonModifiedUnix(addon.ModifiedAt),
			Addon:          addon,
		}
	}
	cacheDir := filepath.Dir(addonCacheFilePath(addonDir))
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	target := addonCacheFilePath(addonDir)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, payload, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

func addonModifiedUnix(value string) int64 {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return 0
	}
	return parsed.UnixNano()
}

func cachedAddonForItem(cache *persistentAddonCache, item scannedAddonFile, addonType AddonType) (Addon, bool) {
	return cachedAddonForItemWithProvenance(cache, nil, item, addonType)
}

func cachedAddonForItemWithProvenance(
	cache *persistentAddonCache,
	provenance *addonProvenanceStore,
	item scannedAddonFile,
	addonType AddonType,
) (Addon, bool) {
	if cache == nil {
		return Addon{}, false
	}
	entry, ok := cache.Entries[item.fileName]
	if !ok || entry.Size != item.size || entry.ModifiedAtUnix != item.modifiedAt.UnixNano() {
		return Addon{}, false
	}
	addon := entry.Addon
	if source, ok := provenance.entryForItem(item); ok {
		if addon.Source != source.Source ||
			(source.ProjectID != "" && addon.ProjectID != source.ProjectID) ||
			(source.VersionID != "" && addon.VersionID != source.VersionID) {
			// The persistent metadata predates a source-aware installation, or
			// was produced by an older version of the same artifact. Re-resolve
			// this file so its recorded provenance wins.
			return Addon{}, false
		}
	}
	if addon.Source == AddonSourceCurseForge &&
		strings.TrimSpace(addon.ProjectID) != "" &&
		strings.TrimSpace(addon.IconURL) == "" {
		// Older caches were created before CurseForge mod metadata was loaded.
		// Re-resolve these entries so the logo can be populated and persisted.
		return Addon{}, false
	}
	addon.ID = item.fileName
	addon.FileName = item.fileName
	addon.Path = item.relPath
	addon.Type = addonType
	addon.Size = item.size
	addon.ModifiedAt = item.modifiedAt.UTC().Format(time.RFC3339Nano)
	addon.Disabled = item.disabled
	return addon, true
}

func addonListCacheKey(serverID string, srv *domain.Server, items []scannedAddonFile, provenance *addonProvenanceStore) string {
	var builder strings.Builder
	builder.WriteString(serverID)
	builder.WriteString("|")
	builder.WriteString(srv.Loader)
	builder.WriteString("|")
	builder.WriteString(srv.Version)
	builder.WriteString("|")
	builder.WriteString(addonProvenanceRevision(provenance))
	for _, item := range items {
		builder.WriteString("|")
		builder.WriteString(item.fileName)
		builder.WriteString(":")
		builder.WriteString(strconv.FormatInt(item.size, 10))
		builder.WriteString(":")
		builder.WriteString(strconv.FormatInt(item.modifiedAt.UnixNano(), 10))
	}
	return builder.String()
}

func cloneAddonListResponse(response *ListResponse) *ListResponse {
	if response == nil {
		return nil
	}
	clone := &ListResponse{
		AddonType: response.AddonType,
		Items:     make([]Addon, len(response.Items)),
	}
	copy(clone.Items, response.Items)
	return clone
}

func (m *Manager) getCachedAddonList(serverID, key string) (*ListResponse, bool) {
	m.addonCacheMu.Lock()
	defer m.addonCacheMu.Unlock()
	if m.addonCache == nil {
		return nil, false
	}
	entry, ok := m.addonCache[serverID]
	if !ok || entry.key != key || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	return cloneAddonListResponse(entry.response), true
}

func (m *Manager) storeCachedAddonList(serverID, key string, response *ListResponse) {
	m.addonCacheMu.Lock()
	defer m.addonCacheMu.Unlock()
	if m.addonCache == nil {
		m.addonCache = make(map[string]addonCacheEntry)
	}
	m.addonCache[serverID] = addonCacheEntry{
		key:       key,
		expiresAt: time.Now().Add(addonListCacheDuration),
		response:  cloneAddonListResponse(response),
	}
}

func (m *Manager) invalidateAddonListCache(serverID string) {
	m.addonCacheMu.Lock()
	defer m.addonCacheMu.Unlock()
	if m.addonCache != nil {
		delete(m.addonCache, serverID)
	}
}
