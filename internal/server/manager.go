package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	pluginsdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"github.com/google/uuid"
	"golang.org/x/image/draw"

	"naviserver/internal/domain"
	"naviserver/internal/operations"
	"naviserver/internal/plugins"
	"naviserver/internal/recipes"
	"naviserver/internal/storage"
)

type cachedServerCapabilities struct {
	capabilities *pluginsdk.Capabilities
}

type Manager struct {
	Jobs              *operations.Registry
	AcquireStopped    func(string) (func(), error)
	PluginContext     func(*domain.Server) pluginsdk.ServerContext
	Plugins           *plugins.Manager
	RuntimesPath      string
	ServersPath       string
	Store             *storage.GormStore
	RecipeFetcher     recipes.Fetcher
	capabilityCacheMu sync.Mutex
	capabilityCache   map[string]cachedServerCapabilities
}

var (
	invalidFolderNameChars = regexp.MustCompile(`[^a-zA-Z0-9_.-]`)
	validFolderName        = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)
)

type serverFolderRename struct {
	from       string
	to         string
	folderName string
}

func NewManager(serversPath string, store *storage.GormStore) *Manager {
	return &Manager{
		ServersPath: serversPath,
		Store:       store,
	}
}

func sanitizeFolderName(name string) string {
	name = strings.ReplaceAll(name, " ", "_")
	sanitized := invalidFolderNameChars.ReplaceAllString(name, "")
	if len(sanitized) > 50 {
		sanitized = sanitized[:50]
	}
	return sanitized
}

func folderNameForRename(name string) (string, error) {
	name = strings.TrimSpace(name)
	if len([]rune(name)) < 3 {
		return "", fmt.Errorf("server name must be at least 3 characters")
	}
	folderName := strings.ReplaceAll(name, " ", "_")
	if name == "" || !validFolderName.MatchString(folderName) || strings.Contains(folderName, "..") || folderName == "." {
		return "", fmt.Errorf("invalid server name: use letters, numbers, spaces, '.', '_' or '-'")
	}

	folderName = sanitizeFolderName(name)
	if folderName == "" || folderName == "." || folderName == ".." {
		return "", fmt.Errorf("invalid server name: use letters, numbers, spaces, '.', '_' or '-'")
	}
	return folderName, nil
}

func (m *Manager) serverDirectory(srv *domain.Server) (string, error) {
	candidates := []string{srv.FolderName, srv.ID, sanitizeFolderName(srv.Name)}
	seen := make(map[string]struct{}, len(candidates))
	for _, folderName := range candidates {
		if folderName == "" {
			continue
		}
		if folderName == "." || folderName == ".." || strings.ContainsAny(folderName, `/\\`) || filepath.IsAbs(folderName) {
			continue
		}
		if _, ok := seen[folderName]; ok {
			continue
		}
		seen[folderName] = struct{}{}

		path := filepath.Join(m.ServersPath, folderName)
		info, err := os.Stat(path)
		if err == nil {
			if info.IsDir() {
				return path, nil
			}
			continue
		}
		if !os.IsNotExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("server directory is missing")
}

func (m *Manager) prepareServerFolderRename(srv *domain.Server, name string) (*serverFolderRename, error) {
	folderName, err := folderNameForRename(name)
	if err != nil {
		return nil, err
	}
	if srv.Status != "STOPPED" {
		return nil, fmt.Errorf("server must be stopped to rename")
	}

	from, err := m.serverDirectory(srv)
	if err != nil {
		return nil, err
	}
	to := filepath.Join(m.ServersPath, folderName)

	servers, err := m.Store.ListServers()
	if err != nil {
		return nil, err
	}
	for _, other := range servers {
		if other.ID == srv.ID {
			continue
		}
		otherFolder := other.FolderName
		if otherFolder == "" {
			otherFolder = other.ID
		}
		if strings.EqualFold(folderName, otherFolder) {
			return nil, fmt.Errorf("server folder already exists")
		}
	}

	fromInfo, err := os.Lstat(from)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(m.ServersPath)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !strings.EqualFold(entry.Name(), folderName) {
			continue
		}
		entryInfo, err := os.Lstat(filepath.Join(m.ServersPath, entry.Name()))
		if err != nil {
			return nil, err
		}
		if !os.SameFile(fromInfo, entryInfo) {
			return nil, fmt.Errorf("server folder already exists")
		}
	}

	return &serverFolderRename{from: from, to: to, folderName: folderName}, nil
}

func applyServerFolderRename(rename *serverFolderRename) (func() error, error) {
	if filepath.Clean(rename.from) == filepath.Clean(rename.to) {
		return func() error { return nil }, nil
	}

	fromInfo, err := os.Lstat(rename.from)
	if err != nil {
		return nil, err
	}
	toInfo, toErr := os.Lstat(rename.to)
	caseOnlyRename := toErr == nil && os.SameFile(fromInfo, toInfo)
	if toErr != nil && !os.IsNotExist(toErr) {
		return nil, toErr
	}
	if toErr == nil && !caseOnlyRename {
		return nil, fmt.Errorf("server folder already exists")
	}

	if caseOnlyRename {
		temporaryPath := filepath.Join(filepath.Dir(rename.from), ".rename-"+uuid.NewString())
		if err := os.Rename(rename.from, temporaryPath); err != nil {
			return nil, err
		}
		if err := os.Rename(temporaryPath, rename.to); err != nil {
			if rollbackErr := os.Rename(temporaryPath, rename.from); rollbackErr != nil {
				return nil, fmt.Errorf("%w (failed to restore server folder: %v)", err, rollbackErr)
			}
			return nil, err
		}
	} else if err := os.Rename(rename.from, rename.to); err != nil {
		return nil, err
	}

	return func() error { return os.Rename(rename.to, rename.from) }, nil
}

func (m *Manager) GetServer(id string) (*domain.Server, error) {
	record, err := m.Store.GetServerByID(id)
	if record != nil {
		m.decorate(record)
	}
	return record, err
}

func (m *Manager) ListServers() ([]domain.Server, error) {
	records, err := m.Store.ListServers()
	for i := range records {
		m.decorate(&records[i])
	}
	return records, err
}

func (m *Manager) UpdateServer(id string, name *string) error {
	if name == nil {
		return m.Store.UpdateServer(id, nil, nil)
	}

	srv, err := m.GetServer(id)
	if err != nil {
		return err
	}
	if srv == nil {
		return fmt.Errorf("server not found")
	}

	normalizedName := strings.TrimSpace(*name)
	if normalizedName == "" {
		return fmt.Errorf("name is required")
	}
	name = &normalizedName
	if normalizedName == srv.Name {
		return m.Store.UpdateServer(id, name, nil)
	}

	rename, err := m.prepareServerFolderRename(srv, normalizedName)
	if err != nil {
		return err
	}
	rollback, err := applyServerFolderRename(rename)
	if err != nil {
		return fmt.Errorf("failed to rename server folder: %w", err)
	}
	if err := m.Store.UpdateServer(id, name, &rename.folderName); err != nil {
		if rollbackErr := rollback(); rollbackErr != nil {
			return fmt.Errorf("%w (failed to restore server folder: %v)", err, rollbackErr)
		}
		return err
	}
	return nil
}

func (m *Manager) DeleteServer(id string) error {
	if m.AcquireStopped != nil {
		release, err := m.AcquireStopped(id)
		if err != nil {
			return err
		}
		defer release()
	}
	srv, err := m.Store.GetServerByID(id)
	if err != nil || srv == nil {
		return fmt.Errorf("server not found in DB")
	}

	folderName := srv.FolderName
	if folderName == "" {
		folderName = id
		if _, err := os.Stat(filepath.Join(m.ServersPath, folderName)); os.IsNotExist(err) {
			candidate := sanitizeFolderName(srv.Name)
			if candidate != "" && candidate != "." && candidate != ".." && !strings.ContainsAny(candidate, `/\`) {
				folderName = candidate
			}
		}
	}
	if folderName == "" || folderName == "." || folderName == ".." || strings.ContainsAny(folderName, `/\`) || filepath.IsAbs(folderName) {
		return fmt.Errorf("unsafe server folder name %q", folderName)
	}

	absServersPath, err := filepath.Abs(m.ServersPath)
	if err != nil {
		return fmt.Errorf("error resolving servers path: %w", err)
	}
	serverDir, err := filepath.Abs(filepath.Join(absServersPath, folderName))
	if err != nil || serverDir == absServersPath || !strings.HasPrefix(serverDir, absServersPath+string(filepath.Separator)) {
		return fmt.Errorf("unsafe server directory path")
	}

	if err := os.RemoveAll(serverDir); err != nil {
		return fmt.Errorf("error deleting server files: %w", err)
	}

	if err := m.Store.DeleteServer(id); err != nil {
		return fmt.Errorf("error deleting server from database: %w", err)
	}

	return nil
}

// AcceptServerConsent records consent receipts for all consent requirements declared
// by the server's plugin and persists them on the server record.
func (m *Manager) AcceptServerConsent(ctx context.Context, id, userID string) ([]pluginsdk.ConsentReceipt, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, fmt.Errorf("server not found")
	}
	if m.Plugins == nil || srv.PluginID == "" {
		return nil, fmt.Errorf("server plugin is not configured")
	}
	host, err := m.Plugins.Get(srv.PluginID)
	if err != nil {
		return nil, err
	}
	var requirements []pluginsdk.ConsentRequirement
	if err := host.Call(ctx, "consent.requirements", map[string]string{"typeId": srv.TypeID}, &requirements); err != nil {
		return nil, err
	}
	var existing []pluginsdk.ConsentReceipt
	if len(srv.Consent) > 0 {
		_ = json.Unmarshal(srv.Consent, &existing)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if strings.TrimSpace(userID) == "" {
		userID = "admin"
	}
	byKey := make(map[string]pluginsdk.ConsentReceipt, len(existing)+len(requirements))
	for _, r := range existing {
		byKey[r.ID+"\x00"+r.Version] = r
	}
	for _, req := range requirements {
		byKey[req.ID+"\x00"+req.Version] = pluginsdk.ConsentReceipt{
			ID:         req.ID,
			Version:    req.Version,
			AcceptedAt: now,
			UserID:     userID,
		}
	}
	merged := make([]pluginsdk.ConsentReceipt, 0, len(byKey))
	for _, r := range byKey {
		merged = append(merged, r)
	}
	raw, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	if err := m.Store.UpdateServerConsent(id, raw); err != nil {
		return nil, err
	}
	return merged, nil
}

var ErrUnsupportedServerIcon = errors.New("custom server icon is not supported for this server type")

func (m *Manager) customIconRelPath(srv *domain.Server) (string, bool) {
	if m == nil || srv == nil {
		return "", false
	}
	if m.Plugins == nil || strings.TrimSpace(srv.PluginID) == "" {
		return filepath.Join(".naviserver", "icon.png"), true
	}
	candidates := []string{strings.TrimSpace(srv.PluginID)}
	if pid := strings.TrimSpace(srv.ProviderID); pid != "" && pid != candidates[0] {
		candidates = append(candidates, pid)
	}
	for _, pluginID := range candidates {
		host, err := m.Plugins.Get(pluginID)
		if err != nil || host == nil {
			continue
		}
		for _, st := range host.Manifest.Types {
			if st.ID == srv.TypeID {
				raw := strings.TrimSpace(st.IconFile)
				if raw == "" {
					return "", false
				}
				clean := filepath.Clean(filepath.FromSlash(raw))
				if filepath.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
					return "", false
				}
				return clean, true
			}
		}
	}
	return "", false
}

func (m *Manager) SupportsCustomIcon(id string) (bool, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return false, err
	}
	if srv == nil {
		return false, fmt.Errorf("server not found")
	}
	_, ok := m.customIconRelPath(srv)
	return ok, nil
}

func (m *Manager) SaveServerIcon(id string, img image.Image) error {
	srv, err := m.GetServer(id)
	if err != nil {
		return err
	}
	if srv == nil {
		return fmt.Errorf("server not found")
	}
	relPath, ok := m.customIconRelPath(srv)
	if !ok {
		return ErrUnsupportedServerIcon
	}

	folderName := srv.FolderName
	if folderName == "" {
		folderName = id
	}
	serverDir := filepath.Join(m.ServersPath, folderName)

	if _, err := os.Stat(serverDir); os.IsNotExist(err) {
		return fmt.Errorf("server directory not found")
	}

	dst := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)

	iconPath := filepath.Join(serverDir, relPath)
	if err := os.MkdirAll(filepath.Dir(iconPath), 0o755); err != nil {
		return fmt.Errorf("failed to create icon directory: %w", err)
	}

	outFile, err := os.Create(iconPath)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer outFile.Close()

	if err := png.Encode(outFile, dst); err != nil {
		return fmt.Errorf("failed to save image: %w", err)
	}
	return nil
}

func (m *Manager) pluginDefaultIconPath(srv *domain.Server) string {
	if m == nil || m.Plugins == nil || srv == nil {
		return ""
	}
	candidates := make([]string, 0, 2)
	if id := strings.TrimSpace(srv.PluginID); id != "" {
		candidates = append(candidates, id)
	}
	if pid := strings.TrimSpace(srv.ProviderID); pid != "" && pid != strings.TrimSpace(srv.PluginID) {
		candidates = append(candidates, pid)
	}
	for _, pluginID := range candidates {
		host, err := m.Plugins.Get(pluginID)
		if err != nil || host == nil || strings.TrimSpace(host.Directory) == "" {
			continue
		}
		relIcon := ""
		for _, st := range host.Manifest.Types {
			if st.ID == srv.TypeID && strings.TrimSpace(st.Icon) != "" {
				relIcon = strings.TrimSpace(st.Icon)
				break
			}
		}
		if relIcon == "" {
			relIcon = strings.TrimSpace(host.Manifest.Icon)
		}
		if relIcon == "" || path.IsAbs(relIcon) || strings.ContainsAny(relIcon, "\\:") {
			continue
		}
		clean := path.Clean(relIcon)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
			continue
		}
		root, err := filepath.EvalSymlinks(host.Directory)
		if err != nil {
			continue
		}
		target, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(clean)))
		if err != nil || !strings.HasPrefix(target, root+string(os.PathSeparator)) {
			continue
		}
		info, err := os.Stat(target)
		if err != nil || info.IsDir() {
			continue
		}
		return target
	}
	return ""
}

func (m *Manager) GetServerIconPath(id string) (string, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return "", err
	}
	if srv == nil {
		return "", fmt.Errorf("server not found")
	}

	relPath, supportsCustom := m.customIconRelPath(srv)
	if !supportsCustom {
		if fallback := m.pluginDefaultIconPath(srv); fallback != "" {
			return fallback, nil
		}
		return "", fmt.Errorf("icon not found")
	}

	folderName := srv.FolderName
	if folderName == "" {
		folderName = id
	}

	iconPath := filepath.Join(m.ServersPath, folderName, relPath)
	if info, err := os.Stat(iconPath); err == nil && !info.IsDir() {
		return iconPath, nil
	} else if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return "", fmt.Errorf("icon not found")
}

func (m *Manager) DeleteServerIcon(id string) error {
	srv, err := m.GetServer(id)
	if err != nil {
		return err
	}
	if srv == nil {
		return fmt.Errorf("server not found")
	}
	relPath, ok := m.customIconRelPath(srv)
	if !ok {
		return ErrUnsupportedServerIcon
	}

	folderName := srv.FolderName
	if folderName == "" {
		folderName = id
	}

	iconPath := filepath.Join(m.ServersPath, folderName, relPath)
	if err := os.Remove(iconPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove server icon: %w", err)
	}
	return nil
}
