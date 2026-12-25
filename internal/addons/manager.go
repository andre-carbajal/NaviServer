package addons

import (
	"context"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/logging"
	"naviserver/internal/server"
)

type Manager struct {
	adapterServer        *domain.Server
	adapterRoot          string
	adapterCurseForgeKey string
	serverManager        *server.Manager
	httpClient           *http.Client
	userAgent            string
	addonCacheMu         sync.Mutex
	addonCache           map[string]addonCacheEntry
	categoryCacheMu      sync.Mutex
	categoryCache        map[string]categoryCacheEntry
	provenanceMu         sync.Mutex
}

func NewManager(serverManager *server.Manager) *Manager {
	return &Manager{
		serverManager: serverManager,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		userAgent:     "andre-carbajal/naviserver",
		addonCache:    make(map[string]addonCacheEntry),
		categoryCache: make(map[string]categoryCacheEntry),
	}
}

func (m *Manager) resolveCurseForgeAPIKey() string {
	return strings.TrimSpace(m.adapterCurseForgeKey)
}

func (m *Manager) preloadModrinthIcons(ctx context.Context, versions map[string]modrinthVersion) map[string]string {
	projectIDs := make(map[string]struct{})
	for _, version := range versions {
		projectID := strings.TrimSpace(version.ProjectID)
		if projectID != "" {
			projectIDs[projectID] = struct{}{}
		}
	}
	if len(projectIDs) == 0 {
		return map[string]string{}
	}

	icons := make(map[string]string, len(projectIDs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)

	for projectID := range projectIDs {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}

			iconURL, err := m.getModrinthProjectIcon(ctx, projectID)
			if err != nil || strings.TrimSpace(iconURL) == "" {
				return
			}

			mu.Lock()
			icons[projectID] = iconURL
			mu.Unlock()
		})
	}

	wg.Wait()
	return icons
}

func (m *Manager) ListAddons(ctx context.Context, serverID string) (*ListResponse, error) {
	return m.listAddons(ctx, serverID, false)
}

func (m *Manager) SyncAddons(ctx context.Context, serverID string) (*ListResponse, error) {
	return m.listAddons(ctx, serverID, true)
}

func (m *Manager) listAddons(ctx context.Context, serverID string, forceRefresh bool) (*ListResponse, error) {
	return m.listAddonsWithOptions(ctx, serverID, forceRefresh, true, true)
}

func (m *Manager) listAddonsReadOnly(ctx context.Context, serverID string) (*ListResponse, error) {
	return m.listAddonsWithOptions(ctx, serverID, false, false, false)
}

func (m *Manager) listAddonsWithOptions(
	ctx context.Context,
	serverID string,
	forceRefresh,
	createAddonDir,
	persist bool,
) (*ListResponse, error) {
	srv, root, addonType, addonDir, loaders, err := m.resolveServerAddonContextWithOptions(serverID, createAddonDir)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(addonDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &ListResponse{AddonType: addonType, Items: []Addon{}}, nil
		}
		return nil, fmt.Errorf("failed to read addons directory: %w", err)
	}

	scannedItems := make([]scannedAddonFile, 0)
	for _, entry := range entries {
		if entry.IsDir() || !isAddonJarFile(entry.Name()) {
			continue
		}
		entryName := entry.Name()
		fullPath := filepath.Join(addonDir, entryName)
		info, err := entry.Info()
		if err != nil {
			continue
		}
		relPath := strings.ReplaceAll(strings.TrimPrefix(fullPath, root), "\\", "/")
		if !strings.HasPrefix(relPath, "/") {
			relPath = "/" + relPath
		}
		scannedItems = append(scannedItems, scannedAddonFile{
			fileName:   entryName,
			fullPath:   fullPath,
			relPath:    relPath,
			size:       info.Size(),
			modifiedAt: info.ModTime(),
			disabled:   isAddonDisabledFile(entryName),
		})
	}

	provenance, provenanceErr := readAddonProvenance(addonDir)
	if provenanceErr != nil && !errors.Is(provenanceErr, os.ErrNotExist) {
		// A damaged or unknown provenance file must not hide installed addons.
		// Fall back to the catalog matchers, which preserve legacy behavior.
		logging.Component("addons").Warn("failed to read addon provenance", "err", provenanceErr)
		provenance = nil
	}

	cacheKey := addonListCacheKey(serverID, srv, scannedItems, provenance)
	if !forceRefresh {
		if cached, ok := m.getCachedAddonList(serverID, cacheKey); ok {
			return cached, nil
		}
	}

	persistentCache, err := readPersistentAddonCache(addonDir, srv, addonType)
	if err != nil {
		persistentCache = nil
	}

	cachedAddons := make([]Addon, 0, len(scannedItems))
	itemsToRefresh := make([]scannedAddonFile, 0, len(scannedItems))
	for _, item := range scannedItems {
		if !forceRefresh {
			if addon, ok := cachedAddonForItemWithProvenance(persistentCache, provenance, item, addonType); ok {
				cachedAddons = append(cachedAddons, addon)
				continue
			}
		}
		sha1Hash, sha512Hash, fp, err := computeJarMetadata(item.fullPath)
		if err != nil {
			continue
		}
		item.sha1 = sha1Hash
		item.sha512 = sha512Hash
		item.fingerprint = fp
		itemsToRefresh = append(itemsToRefresh, item)
	}

	if len(scannedItems) == 0 {
		response := &ListResponse{AddonType: addonType, Items: []Addon{}}
		if persist {
			m.storeCachedAddonList(serverID, cacheKey, response)
			_ = writePersistentAddonCache(addonDir, srv, addonType, response)
		}
		return response, nil
	}

	if len(itemsToRefresh) == 0 {
		response := &ListResponse{AddonType: addonType, Items: cachedAddons}
		sortAddons(response.Items)
		if persist {
			m.storeCachedAddonList(serverID, cacheKey, response)
			_ = writePersistentAddonCache(addonDir, srv, addonType, response)
		}
		return response, nil
	}

	modrinthCurrent := map[string]modrinthVersion{}
	modrinthLatest := map[string]modrinthVersion{}
	curseMatches := map[uint32]curseMatch{}

	var metadataWG sync.WaitGroup
	metadataWG.Add(3)
	go func() {
		defer metadataWG.Done()
		if result, err := m.modrinthVersionsFromHashes(ctx, itemsToRefresh); err == nil {
			modrinthCurrent = result
		}
	}()
	go func() {
		defer metadataWG.Done()
		if result, err := m.modrinthLatestFromHashes(ctx, itemsToRefresh, loaders, []string{srv.Version}); err == nil {
			modrinthLatest = result
		}
	}()
	go func() {
		defer metadataWG.Done()
		if result, err := m.curseForgeByFingerprints(ctx, itemsToRefresh); err == nil {
			curseMatches = result
		}
	}()
	metadataWG.Wait()
	if len(curseMatches) > 0 {
		if err := m.enrichCurseForgeMatches(ctx, curseMatches); err != nil {
			// Metadata enrichment must not hide an otherwise valid installed mod.
			logging.Component("addons").Warn("failed to load CurseForge mod metadata", "err", err)
		}
	}

	modrinthIconCache := m.preloadModrinthIcons(ctx, modrinthCurrent)

	addons := make([]Addon, 0, len(cachedAddons)+len(itemsToRefresh))
	addons = append(addons, cachedAddons...)
	for _, item := range itemsToRefresh {
		_ = item.fullPath
		addon := Addon{
			ID:               item.fileName,
			Name:             trimJarSuffix(item.fileName),
			FileName:         item.fileName,
			Path:             item.relPath,
			Source:           AddonSourceManual,
			Type:             addonType,
			Status:           AddonStatusUnknownSource,
			HashSHA1:         item.sha1,
			HashSHA512:       item.sha512,
			CurseFingerprint: item.fingerprint,
			Size:             item.size,
			ModifiedAt:       item.modifiedAt.UTC().Format(time.RFC3339Nano),
			Disabled:         item.disabled,
		}

		provenanceEntry, hasProvenance := provenance.entryForItem(item)
		_, hasModrinthMatch := modrinthCurrent[item.sha1]
		_, hasCurseForgeMatch := curseMatches[item.fingerprint]
		useModrinth := hasModrinthMatch
		useCurseForge := !useModrinth && hasCurseForgeMatch
		if hasProvenance {
			useModrinth = provenanceEntry.Source == AddonSourceModrinth
			useCurseForge = provenanceEntry.Source == AddonSourceCurseForge
		}

		if useModrinth && hasModrinthMatch {
			current := modrinthCurrent[item.sha1]
			addon.Source = AddonSourceModrinth
			addon.Status = AddonStatusInstalled
			addon.ProjectID = current.ProjectID
			addon.ProjectName = current.ProjectTitle
			addon.ProjectSlug = current.ProjectSlug
			addon.ProjectURL = "https://modrinth.com/project/" + current.ProjectID
			if current.ProjectID != "" {
				addon.IconURL = modrinthIconCache[current.ProjectID]
			}
			addon.VersionID = current.VersionID
			addon.VersionName = current.VersionName
			addon.VersionLabel = current.VersionNumber
			addon.ReleaseType = ReleaseType(current.VersionType)

			if latest, hasLatest := modrinthLatest[item.sha1]; hasLatest && !item.disabled {
				if latest.VersionID != "" && latest.VersionID != current.VersionID {
					addon.Status = AddonStatusUpdateAvailable
					addon.Latest = &AddonVersion{
						VersionID:    latest.VersionID,
						VersionName:  latest.VersionName,
						VersionLabel: latest.VersionNumber,
						ReleaseType:  ReleaseType(latest.VersionType),
						PublishedAt:  latest.DatePublished,
						DownloadURL:  latest.PrimaryFileURL(),
						Filename:     latest.PrimaryFilename(),
						Source:       AddonSourceModrinth,
					}
				}
			}
		} else if useCurseForge && hasCurseForgeMatch {
			match := curseMatches[item.fingerprint]
			modID := match.File.ModID
			if modID == 0 {
				modID = match.Mod.ID
			}
			addon.Source = AddonSourceCurseForge
			addon.Status = AddonStatusInstalled
			addon.ProjectID = strconv.FormatInt(modID, 10)
			addon.ProjectName = match.Mod.Name
			addon.ProjectSlug = match.Mod.Slug
			addon.ProjectURL = match.Mod.Links.WebsiteURL
			addon.IconURL = match.Mod.iconURL()
			addon.VersionID = strconv.FormatInt(match.File.ID, 10)
			addon.VersionName = match.File.DisplayName
			addon.VersionLabel = match.File.FileName
			addon.ReleaseType = mapCurseReleaseType(match.File.ReleaseType)

			latest, deps := m.findLatestCurseFile(ctx, modID, srv.Version, srv.Loader)
			if latest != nil && latest.ID != match.File.ID && !item.disabled {
				addon.Status = AddonStatusUpdateAvailable
				addon.Latest = &AddonVersion{
					VersionID:    strconv.FormatInt(latest.ID, 10),
					VersionName:  latest.DisplayName,
					VersionLabel: latest.FileName,
					ReleaseType:  mapCurseReleaseType(latest.ReleaseType),
					PublishedAt:  latest.FileDate,
					DownloadURL:  latest.DownloadURL,
					Filename:     latest.FileName,
					Source:       AddonSourceCurseForge,
					FileID:       latest.ID,
				}
			}
			addon.MissingDependencies = deps
		} else if hasProvenance {
			// Keep the recorded source even when the corresponding catalog is
			// temporarily unavailable. Never silently switch to the other
			// catalog for an explicitly installed artifact.
			applyAddonProvenanceFallback(&addon, provenanceEntry)
		}

		addons = append(addons, addon)
	}

	sortAddons(addons)

	response := &ListResponse{AddonType: addonType, Items: addons}
	if persist {
		m.storeCachedAddonList(serverID, cacheKey, response)
		_ = writePersistentAddonCache(addonDir, srv, addonType, response)
	}
	return response, nil
}

func sortAddons(addons []Addon) {
	sort.Slice(addons, func(i, j int) bool {
		if addons[i].Status != addons[j].Status {
			return addons[i].Status < addons[j].Status
		}
		return strings.ToLower(addons[i].Name) < strings.ToLower(addons[j].Name)
	})
}

func (m *Manager) SearchAddons(
	ctx context.Context,
	serverID,
	query,
	source string,
	offset,
	limit int,
) (*SearchResponse, error) {
	return m.SearchAddonsWithOptions(ctx, serverID, SearchRequest{
		Query:  query,
		Source: source,
		Offset: offset,
		Limit:  limit,
	})
}

func (m *Manager) SearchAddonsWithOptions(
	ctx context.Context,
	serverID string,
	req SearchRequest,
) (*SearchResponse, error) {
	srv, _, _, _, loaders, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return nil, err
	}
	query := strings.TrimSpace(req.Query)
	source := strings.TrimSpace(req.Source)
	offset := req.Offset
	limit := req.Limit
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	targetVersion := strings.TrimSpace(req.GameVersion)
	if targetVersion == "" {
		targetVersion = srv.Version
	}
	categories := sanitizeCategories(req.Categories)
	releaseTypes := normalizeReleaseTypes(req.ReleaseTypes)

	results := make([]SearchResult, 0, limit)
	allowModrinth := source == "" || source == "all" || source == string(AddonSourceModrinth)
	allowCurse := source == "" || source == "all" || source == string(AddonSourceCurseForge)
	hasMore := false

	if allowModrinth {
		items, modrinthHasMore, err := m.searchModrinth(
			ctx,
			query,
			loaders,
			targetVersion,
			categories,
			releaseTypes,
			offset,
			limit,
		)
		if err == nil {
			results = append(results, items...)
			hasMore = hasMore || modrinthHasMore
		}
	}

	if allowCurse {
		items, curseHasMore, err := m.searchCurseForge(
			ctx,
			query,
			targetVersion,
			srv.Loader,
			categories,
			releaseTypes,
			offset,
			limit,
		)
		if err != nil {
			if errors.Is(err, errCurseForgeKeyMissing) && allowModrinth {
				// Keep Modrinth results working even when CurseForge is not configured.
			} else if errors.Is(err, errCurseForgeKeyMissing) {
				return nil, err
			} else if source == string(AddonSourceCurseForge) {
				return nil, err
			} else {
				// Mixed searches may still return results from Modrinth, but do not
				// hide CurseForge API/query failures from server logs.
				logging.Component("addons").Warn("CurseForge addon search failed", "query", query, "err", err)
			}
		} else {
			results = append(results, items...)
			hasMore = hasMore || curseHasMore
		}
	}

	nextOffset := offset + limit
	if !hasMore {
		nextOffset = offset + len(results)
	}

	return &SearchResponse{
		Items:      results,
		HasMore:    hasMore,
		NextOffset: nextOffset,
	}, nil
}

func (m *Manager) ListAddonCategories(
	ctx context.Context,
	serverID string,
	source string,
) (*CategoriesResponse, error) {
	srv, _, addonType, _, _, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return nil, err
	}

	resolvedSource := AddonSource(strings.ToLower(strings.TrimSpace(source)))
	if resolvedSource == "" {
		resolvedSource = AddonSourceModrinth
	}
	if resolvedSource != AddonSourceModrinth && resolvedSource != AddonSourceCurseForge {
		return nil, fmt.Errorf("unsupported source: %s", resolvedSource)
	}

	cacheKey := fmt.Sprintf("%s:%s:%s", resolvedSource, addonType, strings.ToLower(strings.TrimSpace(srv.Loader)))
	m.categoryCacheMu.Lock()
	if m.categoryCache != nil {
		if cached, ok := m.categoryCache[cacheKey]; ok && time.Now().Before(cached.expiresAt) {
			copied := append([]AddonCategory(nil), cached.categories...)
			m.categoryCacheMu.Unlock()
			return &CategoriesResponse{
				Source:     resolvedSource,
				Categories: copied,
			}, nil
		}
	}
	m.categoryCacheMu.Unlock()

	var categories []AddonCategory
	switch resolvedSource {
	case AddonSourceModrinth:
		categories, err = m.listModrinthCategories(ctx, addonType)
	case AddonSourceCurseForge:
		categories, err = m.listCurseForgeCategories(ctx, srv.Loader)
	}
	if err != nil {
		return nil, err
	}

	m.categoryCacheMu.Lock()
	if m.categoryCache == nil {
		m.categoryCache = make(map[string]categoryCacheEntry)
	}
	m.categoryCache[cacheKey] = categoryCacheEntry{
		expiresAt:  time.Now().Add(30 * time.Minute),
		categories: append([]AddonCategory(nil), categories...),
	}
	m.categoryCacheMu.Unlock()

	return &CategoriesResponse{
		Source:     resolvedSource,
		Categories: categories,
	}, nil
}

func (m *Manager) ListAddonVersions(
	ctx context.Context,
	serverID string,
	req VersionsRequest,
) (*VersionsResponse, error) {
	srv, _, _, _, loaders, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.ProjectID) == "" {
		return nil, fmt.Errorf("projectId is required")
	}

	targetVersion := strings.TrimSpace(req.GameVersion)
	if targetVersion == "" {
		targetVersion = srv.Version
	}
	releaseTypes := normalizeReleaseTypes(req.ReleaseTypes)

	switch req.Source {
	case AddonSourceModrinth:
		versions, err := m.listModrinthVersions(ctx, req.ProjectID, loaders, targetVersion)
		if err != nil {
			return nil, err
		}
		mapped := filterAddonVersionsByReleaseTypes(mapModrinthVersions(versions), releaseTypes)
		return &VersionsResponse{Versions: mapped}, nil
	case AddonSourceCurseForge:
		modID, err := strconv.ParseInt(req.ProjectID, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid curseforge project id")
		}
		files, err := m.listCurseFiles(ctx, modID, targetVersion, srv.Loader)
		if err != nil {
			return nil, err
		}
		mapped := filterAddonVersionsByReleaseTypes(
			mapCurseFiles(listCompatibleCurseFiles(files, targetVersion, srv.Loader)),
			releaseTypes,
		)
		return &VersionsResponse{Versions: mapped}, nil
	default:
		return nil, fmt.Errorf("unsupported source: %s", req.Source)
	}
}

func (m *Manager) InstallAddon(ctx context.Context, serverID string, req InstallRequest) error {
	srv, _, _, addonDir, loaders, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return err
	}
	if srv.Status != "STOPPED" {
		return fmt.Errorf("server must be stopped to modify addons")
	}
	if req.ProjectID == "" {
		return fmt.Errorf("projectId is required")
	}

	source := req.Source
	if source == "" {
		source = AddonSourceModrinth
	}
	defer m.invalidateAddonListCache(serverID)

	switch source {
	case AddonSourceModrinth:
		root, dependencies, err := m.resolveModrinthAddonGraph(
			ctx,
			req.ProjectID,
			req.VersionID,
			loaders,
			srv.Version,
			req.IncludeDependencies,
		)
		if err != nil {
			return err
		}
		if root.modrinth == nil {
			return fmt.Errorf("resolved Modrinth version is missing catalog data")
		}
		if err := m.downloadModrinthFile(ctx, addonDir, *root.modrinth, root.ProjectID); err != nil {
			return err
		}
		if req.IncludeDependencies {
			for _, dependency := range dependencies {
				if dependency.modrinth == nil {
					return fmt.Errorf("resolved Modrinth dependency %s is missing catalog data", dependency.ProjectID)
				}
				if err := m.downloadModrinthFile(ctx, addonDir, *dependency.modrinth, dependency.ProjectID); err != nil {
					return fmt.Errorf("failed to download Modrinth dependency %s: %w", dependency.ProjectID, err)
				}
			}
		}
		return nil
	case AddonSourceCurseForge:
		if strings.TrimSpace(m.resolveCurseForgeAPIKey()) == "" {
			return errCurseForgeKeyMissing
		}
		root, dependencies, err := m.resolveCurseForgeAddonGraph(
			ctx,
			req.ProjectID,
			req.FileID,
			srv.Version,
			srv.Loader,
			req.IncludeDependencies,
		)
		if err != nil {
			return err
		}
		if root.curseForge == nil {
			return fmt.Errorf("resolved CurseForge file is missing catalog data")
		}
		if err := m.downloadCurseForgeFile(ctx, addonDir, *root.curseForge); err != nil {
			return err
		}
		if req.IncludeDependencies {
			for _, dependency := range dependencies {
				if dependency.curseForge == nil {
					return fmt.Errorf("resolved CurseForge dependency %s is missing catalog data", dependency.ProjectID)
				}
				if err := m.downloadCurseForgeFile(ctx, addonDir, *dependency.curseForge); err != nil {
					return fmt.Errorf("failed to download CurseForge dependency %s: %w", dependency.ProjectID, err)
				}
			}
		}
		return nil
	default:
		return fmt.Errorf("unsupported source: %s", source)
	}
}

func (m *Manager) downloadModrinthFile(ctx context.Context, addonDir string, version modrinthVersion, fallbackProjectID string) error {
	fileURL := version.PrimaryFileURL()
	fileName := version.PrimaryFilename()
	if fileURL == "" || fileName == "" {
		return fmt.Errorf("Modrinth version does not provide a downloadable file")
	}
	if err := m.downloadToFile(ctx, fileURL, filepath.Join(addonDir, fileName), nil); err != nil {
		return err
	}
	projectID := strings.TrimSpace(version.ProjectID)
	if projectID == "" {
		projectID = strings.TrimSpace(fallbackProjectID)
	}
	if err := m.recordAddonProvenance(addonDir, fileName, addonProvenanceEntry{
		Source:    AddonSourceModrinth,
		ProjectID: projectID,
		VersionID: version.VersionID,
	}); err != nil {
		return fmt.Errorf("failed to record Modrinth provenance for %s: %w", fileName, err)
	}
	return nil
}

func (m *Manager) downloadCurseForgeFile(ctx context.Context, addonDir string, file curseFile) error {
	if strings.TrimSpace(file.FileName) == "" {
		return fmt.Errorf("CurseForge file has no filename")
	}
	downloadURL := file.DownloadURL
	if downloadURL == "" {
		var err error
		downloadURL, err = m.getCurseFileDownloadURL(ctx, file.ModID, file.ID)
		if err != nil {
			return err
		}
	}
	if strings.TrimSpace(downloadURL) == "" {
		return fmt.Errorf("CurseForge file has no download url")
	}
	if err := m.downloadToFile(ctx, downloadURL, filepath.Join(addonDir, file.FileName), map[string]string{"x-api-key": m.resolveCurseForgeAPIKey()}); err != nil {
		return err
	}
	if err := m.recordAddonProvenance(addonDir, file.FileName, addonProvenanceEntry{
		Source:    AddonSourceCurseForge,
		ProjectID: strconv.FormatInt(file.ModID, 10),
		VersionID: strconv.FormatInt(file.ID, 10),
		FileID:    file.ID,
	}); err != nil {
		return fmt.Errorf("failed to record CurseForge provenance for %s: %w", file.FileName, err)
	}
	return nil
}

func (m *Manager) DeleteAddon(serverID, addonID string) error {
	srv, _, _, addonDir, _, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return err
	}
	if srv.Status != "STOPPED" {
		return fmt.Errorf("server must be stopped to modify addons")
	}
	if strings.TrimSpace(addonID) == "" {
		return fmt.Errorf("addon id is required")
	}

	base := normalizeAddonFileName(addonID)
	target := filepath.Join(addonDir, base)
	if err := os.Remove(target); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("addon not found")
		}
		return err
	}
	if err := m.removeAddonProvenance(addonDir, base); err != nil {
		return err
	}
	m.invalidateAddonListCache(serverID)
	return nil
}

func (m *Manager) SetAddonDisabled(serverID, addonID string, disabled bool) error {
	srv, _, _, addonDir, _, err := m.resolveServerAddonContext(serverID)
	if err != nil {
		return err
	}
	if srv.Status != "STOPPED" {
		return fmt.Errorf("server must be stopped to modify addons")
	}
	if strings.TrimSpace(addonID) == "" {
		return fmt.Errorf("addon id is required")
	}

	base := normalizeAddonFileName(addonID)
	currentDisabled := isAddonDisabledFile(base)
	if currentDisabled == disabled {
		return nil
	}

	source := filepath.Join(addonDir, base)
	targetName := base + ".disabled"
	if !disabled {
		targetName = strings.TrimSuffix(base, ".disabled")
	}
	target := filepath.Join(addonDir, targetName)
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("target addon already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(source, target); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("addon not found")
		}
		return err
	}
	if err := m.renameAddonProvenance(addonDir, base, targetName); err != nil {
		return err
	}
	m.invalidateAddonListCache(serverID)
	return nil
}

func (m *Manager) UpdateAddon(ctx context.Context, serverID, addonID string, includeDependencies bool) error {
	list, err := m.ListAddons(ctx, serverID)
	if err != nil {
		return err
	}
	var addon *Addon
	for i := range list.Items {
		if list.Items[i].ID == addonID {
			addon = &list.Items[i]
			break
		}
	}
	if addon == nil {
		return fmt.Errorf("addon not found")
	}
	if addon.Status != AddonStatusUpdateAvailable || addon.Latest == nil {
		return fmt.Errorf("addon does not have an update available")
	}
	if addon.Source == AddonSourceModrinth {
		if err := m.InstallAddon(ctx, serverID, InstallRequest{
			Source:              AddonSourceModrinth,
			ProjectID:           addon.ProjectID,
			VersionID:           addon.Latest.VersionID,
			IncludeDependencies: includeDependencies,
		}); err != nil {
			return err
		}
		if addon.Latest.Filename != "" &&
			addon.FileName != "" &&
			addon.Latest.Filename != addon.FileName {
			_ = m.DeleteAddon(serverID, addon.FileName)
		}
		return nil
	}
	if addon.Source == AddonSourceCurseForge {
		if err := m.InstallAddon(ctx, serverID, InstallRequest{
			Source:              AddonSourceCurseForge,
			ProjectID:           addon.ProjectID,
			FileID:              addon.Latest.FileID,
			IncludeDependencies: includeDependencies,
		}); err != nil {
			return err
		}
		if addon.Latest.Filename != "" &&
			addon.FileName != "" &&
			addon.Latest.Filename != addon.FileName {
			_ = m.DeleteAddon(serverID, addon.FileName)
		}
		return nil
	}
	return fmt.Errorf("unsupported addon source for update")
}

func (m *Manager) UpdateAllAddons(ctx context.Context, serverID string, includeDependencies bool) (*UpdateAllResult, error) {
	list, err := m.ListAddons(ctx, serverID)
	if err != nil {
		return nil, err
	}
	result := &UpdateAllResult{Updated: []Addon{}}
	for _, addon := range list.Items {
		if addon.Status != AddonStatusUpdateAvailable {
			continue
		}
		if err := m.UpdateAddon(ctx, serverID, addon.ID, includeDependencies); err != nil {
			result.Failed = append(result.Failed, struct {
				ID    string `json:"id"`
				Error string `json:"error"`
			}{ID: addon.ID, Error: err.Error()})
			continue
		}
		result.Updated = append(result.Updated, addon)
	}
	return result, nil
}

func (m *Manager) resolveServerAddonContext(serverID string) (*domain.Server, string, AddonType, string, []string, error) {
	return m.resolveServerAddonContextWithOptions(serverID, true)
}

func (m *Manager) resolveServerAddonContextWithOptions(serverID string, createAddonDir bool) (*domain.Server, string, AddonType, string, []string, error) {
	var srv *domain.Server
	var root string
	if m.adapterServer != nil {
		if serverID != m.adapterServer.ID {
			return nil, "", "", "", nil, fmt.Errorf("server context mismatch")
		}
		srv = m.adapterServer
		root = m.adapterRoot
	} else {
		var err error
		srv, err = m.serverManager.GetServer(serverID)
		if err != nil {
			return nil, "", "", "", nil, err
		}
		if srv == nil {
			return nil, "", "", "", nil, fmt.Errorf("server not found")
		}
		folderName := srv.FolderName
		if strings.TrimSpace(folderName) == "" {
			folderName = srv.ID
		}
		root = filepath.Join(m.serverManager.ServersPath, folderName)
	}
	addonType, relativePath, loaders, ok := addonScopeForLoader(strings.ToLower(srv.Loader))
	if !ok {
		return nil, "", "", "", nil, fmt.Errorf("addon management is only supported for paper, fabric, forge and neoforge servers")
	}
	addonDir := filepath.Join(root, relativePath)
	if createAddonDir {
		if err := os.MkdirAll(addonDir, 0755); err != nil {
			return nil, "", "", "", nil, fmt.Errorf("failed to create addon directory: %w", err)
		}
	}
	return srv, root, addonType, addonDir, loaders, nil
}

func addonScopeForLoader(loader string) (AddonType, string, []string, bool) {
	switch loader {
	case "paper":
		return AddonTypePlugin, "plugins", []string{"paper", "spigot", "bukkit", "purpur", "minecraft"}, true
	case "fabric":
		return AddonTypeMod, "mods", []string{"fabric"}, true
	case "forge":
		return AddonTypeMod, "mods", []string{"forge"}, true
	case "neoforge":
		return AddonTypeMod, "mods", []string{"neoforge"}, true
	default:
		return "", "", nil, false
	}
}

func trimJarSuffix(name string) string {
	name = strings.TrimSuffix(name, ".disabled")
	if strings.HasSuffix(strings.ToLower(name), ".jar") {
		return name[:len(name)-4]
	}
	return name
}

func isAddonJarFile(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".jar") ||
		strings.HasSuffix(lower, ".jar.disabled")
}

func isAddonDisabledFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".jar.disabled")
}

func normalizeAddonFileName(addonID string) string {
	base := filepath.Base(addonID)
	lower := strings.ToLower(base)
	if strings.HasSuffix(lower, ".jar") || strings.HasSuffix(lower, ".jar.disabled") {
		return base
	}
	return base + ".jar"
}

func computeJarMetadata(path string) (sha1Hash string, sha512Hash string, fingerprint uint32, err error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", "", 0, err
	}
	// Modrinth requires SHA-1 content identifiers for version-file lookup and
	// update; this digest is not used for authentication, signatures, or trust.
	h1 := sha1.Sum(content)
	h512 := sha512.Sum512(content)
	return hex.EncodeToString(h1[:]), hex.EncodeToString(h512[:]), curseForgeFingerprint(content), nil
}
