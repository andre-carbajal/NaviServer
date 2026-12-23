package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	backupstorage "naviserver/internal/backup/storage"
	"naviserver/internal/domain"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gen2brain/go-unarr"
	"github.com/google/uuid"
)

type Manager struct {
	AcquirePlugin           func(string) func()
	PrepareNewRuntime       func(context.Context, *domain.Server, string, RestoreMetadata) error
	PrepareRestore          func(context.Context, *domain.Server, string, RestoreMetadata) error
	ValidateRuntime         func(context.Context, *domain.Server, RestoreMetadata) error
	BeforeReplace           func(context.Context, *domain.Server, RestoreMetadata) error
	AcquireStopped          func(string) (func(), error)
	Policy                  func(context.Context, *domain.Server) (BackupSelection, error)
	ValidateRestore         func(context.Context, *domain.Server) error
	PrepareOnlineBackup     func(context.Context, *domain.Server) error
	FinalizeOnlineBackup    func(context.Context, *domain.Server) error
	IsServerRunning         func(string) bool
	SendCommand             func(string, string) error
	OnlineBackupSettleDelay time.Duration
	OnEvent                 func(event, serverID string, data map[string]any)
	StorageAdapterOverride  backupstorage.BackupStorageAdapter
	instanceLocks           sync.Map
	ServersPath             string
	BackupsPath             string
	Store                   *storage.GormStore

	activeBackups   map[string]context.CancelFunc
	activeBackupsMu sync.Mutex

	activeAutoBackups   map[string]struct{}
	activeAutoBackupsMu sync.Mutex
}

func NewManager(serversPath, backupsPath string, store *storage.GormStore) *Manager {
	return &Manager{
		ServersPath:             serversPath,
		BackupsPath:             backupsPath,
		Store:                   store,
		OnlineBackupSettleDelay: 500 * time.Millisecond,
		activeBackups:           make(map[string]context.CancelFunc),
		activeAutoBackups:       make(map[string]struct{}),
	}
}

const backupStorageSettingKey = "backup_storage_config"

func (m *Manager) GetStorageConfig() (backupstorage.Config, error) {
	cfg := backupstorage.Config{Provider: backupstorage.ProviderLocal}
	if m == nil || m.Store == nil {
		return cfg, nil
	}
	raw, err := m.Store.GetSetting(backupStorageSettingKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return backupstorage.Config{Provider: backupstorage.ProviderLocal}, err
	}
	if cfg.Provider == "" {
		cfg.Provider = backupstorage.ProviderLocal
	}
	return cfg, nil
}

func (m *Manager) SetStorageConfig(cfg backupstorage.Config) error {
	if m == nil || m.Store == nil {
		return errors.New("store is unavailable")
	}
	if cfg.Provider == "" {
		cfg.Provider = backupstorage.ProviderLocal
	}
	if cfg.Provider != backupstorage.ProviderLocal && cfg.Provider != backupstorage.ProviderS3 {
		return fmt.Errorf("unsupported backup storage provider %q", cfg.Provider)
	}
	existing, _ := m.GetStorageConfig()
	if strings.TrimSpace(cfg.SecretAccessKey) == "" {
		cfg.SecretAccessKey = existing.SecretAccessKey
	}
	if cfg.Provider == backupstorage.ProviderS3 {
		if _, err := backupstorage.NewS3Adapter(cfg); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return m.Store.SetSetting(backupStorageSettingKey, string(raw))
}

func (m *Manager) ActiveStorageAdapter() (backupstorage.BackupStorageAdapter, error) {
	if m.StorageAdapterOverride != nil {
		return m.StorageAdapterOverride, nil
	}
	cfg, err := m.GetStorageConfig()
	if err != nil {
		return backupstorage.NewLocalAdapter(m.BackupsPath), nil
	}
	if cfg.Provider == backupstorage.ProviderS3 {
		return backupstorage.NewS3Adapter(cfg)
	}
	return backupstorage.NewLocalAdapter(m.BackupsPath), nil
}

func (m *Manager) AdapterForBackend(backend string) (backupstorage.BackupStorageAdapter, error) {
	if m.StorageAdapterOverride != nil && (backend == "" || backend == m.StorageAdapterOverride.Provider()) {
		return m.StorageAdapterOverride, nil
	}
	if backend == backupstorage.ProviderS3 {
		cfg, err := m.GetStorageConfig()
		if err != nil {
			return nil, err
		}
		return backupstorage.NewS3Adapter(cfg)
	}
	return backupstorage.NewLocalAdapter(m.BackupsPath), nil
}

func (m *Manager) TestStorageConnectivity(ctx context.Context) error {
	adapter, err := m.ActiveStorageAdapter()
	if err != nil {
		return err
	}
	return adapter.TestConnectivity(ctx)
}

func (m *Manager) TestStorageConfig(ctx context.Context, cfg backupstorage.Config) error {
	if strings.TrimSpace(cfg.Provider) == "" {
		return m.TestStorageConnectivity(ctx)
	}
	switch cfg.Provider {
	case backupstorage.ProviderLocal:
		return backupstorage.NewLocalAdapter(m.BackupsPath).TestConnectivity(ctx)
	case backupstorage.ProviderS3:
		if strings.TrimSpace(cfg.SecretAccessKey) == "" {
			if existing, err := m.GetStorageConfig(); err == nil {
				cfg.SecretAccessKey = existing.SecretAccessKey
			}
		}
		adapter, err := backupstorage.NewS3Adapter(cfg)
		if err != nil {
			return err
		}
		return adapter.TestConnectivity(ctx)
	default:
		return fmt.Errorf("unsupported backup storage provider %q", cfg.Provider)
	}
}

func (m *Manager) OpenBackup(ctx context.Context, name string) (io.ReadCloser, int64, error) {
	if strings.Contains(name, "..") {
		return nil, 0, fmt.Errorf("invalid backup name")
	}
	backend := backupstorage.ProviderLocal
	if m.Store != nil {
		if b, err := m.Store.GetBackupByName(name); err == nil && b != nil && b.StorageBackend != "" {
			backend = b.StorageBackend
		}
	}
	adapter, err := m.AdapterForBackend(backend)
	if err != nil {
		return nil, 0, err
	}
	return adapter.Download(ctx, name)
}

const (
	MinAutoBackupIntervalMinutes = 5
	MaxAutoBackupIntervalMinutes = 30 * 24 * 60
)

type Info struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

func ParseAutoBackupInterval(intervalValue int, intervalUnit string) (time.Duration, error) {
	if intervalValue <= 0 {
		return 0, fmt.Errorf("interval value must be greater than 0")
	}

	var multiplier time.Duration
	switch intervalUnit {
	case "minute":
		multiplier = time.Minute
	case "hour":
		multiplier = time.Hour
	case "day":
		multiplier = 24 * time.Hour
	default:
		return 0, fmt.Errorf("invalid interval unit: %s", intervalUnit)
	}

	duration := time.Duration(intervalValue) * multiplier
	minDuration := time.Duration(MinAutoBackupIntervalMinutes) * time.Minute
	maxDuration := time.Duration(MaxAutoBackupIntervalMinutes) * time.Minute

	if duration < minDuration {
		return 0, fmt.Errorf("interval must be at least %d minutes", MinAutoBackupIntervalMinutes)
	}
	if duration > maxDuration {
		return 0, fmt.Errorf("interval cannot exceed 30 days")
	}

	return duration, nil
}

func (m *Manager) UpdateAutoBackupConfig(serverID string, enabled bool, intervalValue int, intervalUnit string, maxBackups int) error {
	if maxBackups <= 0 {
		return fmt.Errorf("max backups must be greater than 0")
	}

	if _, err := ParseAutoBackupInterval(intervalValue, intervalUnit); err != nil {
		return err
	}

	srv, err := m.Store.GetServerByID(serverID)
	if err != nil {
		return err
	}
	if srv == nil {
		return fmt.Errorf("server not found")
	}

	lastRunAt := srv.AutoBackupLastRunAt
	if enabled {
		now := time.Now().UTC()
		lastRunAt = &now
	}

	return m.Store.UpdateServerAutoBackupConfig(serverID, enabled, intervalValue, intervalUnit, maxBackups, lastRunAt)
}

func (m *Manager) StartAutoBackupScheduler(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)

	go func() {
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.runAutoBackupCycle(ctx)
			}
		}
	}()
}

func (m *Manager) runAutoBackupCycle(ctx context.Context) {
	servers, err := m.Store.ListServers()
	if err != nil {
		log.Printf("Auto backup cycle: list servers failed: %v", err)
		return
	}

	now := time.Now().UTC()
	for _, srv := range servers {
		if !srv.AutoBackupEnabled || (srv.Status != "STOPPED" && srv.Status != "RUNNING") {
			continue
		}

		interval, err := ParseAutoBackupInterval(
			srv.AutoBackupIntervalValue,
			srv.AutoBackupIntervalUnit,
		)
		if err != nil {
			log.Printf("Auto backup cycle: invalid config for server %s: %v", srv.ID, err)
			continue
		}

		if srv.AutoBackupLastRunAt != nil && now.Before(srv.AutoBackupLastRunAt.Add(interval)) {
			continue
		}

		if !m.acquireAutoBackupLock(srv.ID) {
			continue
		}

		go func(serverID string) {
			defer m.releaseAutoBackupLock(serverID)

			_, err := m.CreateBackup(ctx, serverID, "", "auto", nil)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				log.Printf("Auto backup failed for server %s: %v", serverID, err)
				return
			}

			if err := m.Store.UpdateServerAutoBackupLastRun(serverID, time.Now().UTC()); err != nil {
				log.Printf("Auto backup last_run update failed for server %s: %v", serverID, err)
			}
		}(srv.ID)
	}
}

func (m *Manager) acquireAutoBackupLock(serverID string) bool {
	m.activeAutoBackupsMu.Lock()
	defer m.activeAutoBackupsMu.Unlock()

	if _, exists := m.activeAutoBackups[serverID]; exists {
		return false
	}
	m.activeAutoBackups[serverID] = struct{}{}
	return true
}

func (m *Manager) releaseAutoBackupLock(serverID string) {
	m.activeAutoBackupsMu.Lock()
	defer m.activeAutoBackupsMu.Unlock()
	delete(m.activeAutoBackups, serverID)
}

func (m *Manager) UploadBackup(file multipart.File, filename string, serverID string, userID string) error {
	if !strings.HasSuffix(filename, ".zip") && !strings.HasSuffix(filename, ".rar") {
		return fmt.Errorf("invalid file type, only .zip and .rar are supported")
	}

	if err := os.MkdirAll(m.BackupsPath, 0755); err != nil {
		return fmt.Errorf("could not create backups directory: %w", err)
	}

	tempDir, err := os.MkdirTemp("", "backup-upload-")
	if err != nil {
		return fmt.Errorf("could not create temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)

	tempFile, err := os.CreateTemp(tempDir, "backup-*.tmp")
	if err != nil {
		return fmt.Errorf("could not create temp file: %w", err)
	}

	_, err = io.Copy(tempFile, file)
	if err != nil {
		tempFile.Close()
		return fmt.Errorf("could not save uploaded file: %w", err)
	}
	tempFilePath := tempFile.Name()
	tempFile.Close()

	backupFileName := sanitizeFileName(filename)
	ext := filepath.Ext(backupFileName)
	if ext == "" {
		if strings.HasSuffix(filename, ".rar") {
			backupFileName += ".rar"
		} else {
			backupFileName += ".zip"
		}
	}
	backupFilePath := filepath.Join(m.BackupsPath, backupFileName)

	if strings.HasSuffix(strings.ToLower(filename), ".zip") {
		if err := m.processZipUpload(tempFilePath, backupFilePath); err != nil {
			return err
		}
	} else {
		if err := m.processArchiveUploadGeneric(tempFilePath, backupFilePath); err != nil {
			return err
		}
	}

	info, err := os.Stat(backupFilePath)
	if err != nil {
		return err
	}

	backup := &domain.Backup{
		ID:        uuid.New().String(),
		Name:      backupFileName,
		FileName:  backupFileName,
		ServerID:  serverID,
		Size:      info.Size(),
		CreatedAt: time.Now(),
		CreatedBy: userID,
	}

	if err := m.Store.SaveBackup(backup); err != nil {
		return err
	}

	if serverID != "" {
		if err := m.applyBackupLimit(serverID); err != nil {
			log.Printf("Backup limit enforcement failed for server %s: %v", serverID, err)
		}
	}

	return nil
}

func (m *Manager) processZipUpload(tempFilePath, targetPath string) error {
	r, err := zip.OpenReader(tempFilePath)
	if err != nil {
		return fmt.Errorf("failed to open zip file: %w", err)
	}
	defer r.Close()

	var root string
	files := r.File
	if len(files) == 0 {
		return fmt.Errorf("empty zip file")
	}

	var validFiles []*zip.File
	for _, f := range files {
		if strings.HasPrefix(f.Name, "__MACOSX") || strings.HasSuffix(f.Name, ".DS_Store") {
			continue
		}
		validFiles = append(validFiles, f)
	}

	if len(validFiles) > 0 {
		first := validFiles[0].Name
		parts := strings.Split(filepath.ToSlash(first), "/")
		if len(parts) > 1 {
			candidateRoot := parts[0] + "/"
			isRoot := true
			for _, f := range validFiles {
				if !strings.HasPrefix(filepath.ToSlash(f.Name), candidateRoot) {
					isRoot = false
					break
				}
			}
			if isRoot {
				root = candidateRoot
			}
		}
	}

	if root == "" {
		src, err := os.Open(tempFilePath)
		if err != nil {
			return err
		}
		defer src.Close()

		dst, err := os.Create(targetPath)
		if err != nil {
			return err
		}
		defer dst.Close()

		_, err = io.Copy(dst, src)
		return err
	}

	outFile, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("failed to create target file: %w", err)
	}
	defer outFile.Close()

	w := zip.NewWriter(outFile)
	defer w.Close()

	for _, f := range validFiles {
		rc, err := f.Open()
		if err != nil {
			return err
		}

		newName := strings.TrimPrefix(filepath.ToSlash(f.Name), root)
		if newName == "" || newName == "/" {
			rc.Close()
			continue
		}

		header := f.FileHeader
		header.Name = newName

		if f.FileInfo().IsDir() {
			if !strings.HasSuffix(header.Name, "/") {
				header.Name += "/"
			}
		} else {
			header.Method = zip.Deflate
		}

		target, err := w.CreateHeader(&header)
		if err != nil {
			rc.Close()
			return err
		}

		_, err = io.Copy(target, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}

	return nil
}

func (m *Manager) processArchiveUploadGeneric(tempFilePath, targetPath string) error {
	archive, err := unarr.NewArchive(tempFilePath)
	if err != nil {
		return fmt.Errorf("could not open archive: %w", err)
	}
	defer archive.Close()

	extractDir := filepath.Dir(tempFilePath)
	extractPath := filepath.Join(extractDir, "extracted")
	os.MkdirAll(extractPath, 0755)

	files, err := archive.List()
	if err != nil {
		return fmt.Errorf("could not list archive contents: %w", err)
	}

	var rootDir string
	isSingleDir := true
	if len(files) > 0 {
		for _, f := range files {
			parts := strings.Split(filepath.ToSlash(f), "/")
			if len(parts) > 0 {
				if rootDir == "" {
					if len(parts) > 1 {
						rootDir = parts[0]
					} else {
						isSingleDir = false
						break
					}
				}
				if !strings.HasPrefix(filepath.ToSlash(f), rootDir) {
					isSingleDir = false
					break
				}
			}
		}
	} else {
		isSingleDir = false
	}

	finalExtractPath := extractPath
	for _, f := range files {
		cleanName := filepath.Clean(f)
		if strings.Contains(cleanName, "..") || filepath.IsAbs(cleanName) {
			return fmt.Errorf("malicious archive entry: %s", f)
		}
	}

	if _, err := archive.Extract(extractPath); err != nil {
		return fmt.Errorf("could not extract archive: %w", err)
	}

	sourceDir := finalExtractPath
	if isSingleDir && rootDir != "" {
		sourceDir = filepath.Join(finalExtractPath, rootDir)
	}

	if !strings.HasSuffix(targetPath, ".zip") {
		targetPath = strings.TrimSuffix(targetPath, filepath.Ext(targetPath)) + ".zip"
	}

	newZipFile, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("could not create new zip file: %w", err)
	}
	defer newZipFile.Close()

	zipWriter := zip.NewWriter(newZipFile)
	defer zipWriter.Close()

	return filepath.Walk(sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == sourceDir {
			return nil
		}
		relPath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relPath)

		if info.IsDir() {
			header.Name += "/"
		} else {
			header.Method = zip.Deflate
		}

		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}

		if !info.IsDir() {
			fileToZip, err := os.Open(path)
			if err != nil {
				return err
			}
			defer fileToZip.Close()
			_, err = io.Copy(writer, fileToZip)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func (m *Manager) DeleteBackup(name string) error {
	if strings.Contains(name, "..") {
		return fmt.Errorf("invalid backup name")
	}
	backend := backupstorage.ProviderLocal
	if m.Store != nil {
		if b, err := m.Store.GetBackupByName(name); err == nil && b != nil && b.StorageBackend != "" {
			backend = b.StorageBackend
		}
	}
	if backend == backupstorage.ProviderS3 {
		adapter, err := m.AdapterForBackend(backend)
		if err != nil {
			return err
		}
		if err := adapter.Delete(context.Background(), name); err != nil {
			return err
		}
		return m.Store.DeleteBackup(name)
	}

	backupPath := filepath.Join(m.BackupsPath, name)
	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		_ = m.Store.DeleteBackup(name)
		return fmt.Errorf("backup file not found")
	}

	if err := os.Remove(backupPath); err != nil {
		return err
	}

	return m.Store.DeleteBackup(name)
}

func (m *Manager) GetBackupFilePath(name string) (string, error) {
	if strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid backup name")
	}
	backupPath := filepath.Join(m.BackupsPath, name)
	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		return "", fmt.Errorf("backup not found")
	}
	return backupPath, nil
}

func (m *Manager) ListAllBackups(userID, role string) ([]domain.Backup, error) {
	return m.Store.ListBackups("", userID, role)
}

func (m *Manager) ListBackups(serverID, userID, role string) ([]domain.Backup, error) {
	return m.Store.ListBackups(serverID, userID, role)
}

func (m *Manager) SyncBackups() error {
	if err := os.MkdirAll(m.BackupsPath, 0755); err != nil {
		return err
	}

	files, err := os.ReadDir(m.BackupsPath)
	if err != nil {
		return err
	}

	dbBackups, err := m.Store.ListAllBackups()
	if err != nil {
		return err
	}

	fileMap := make(map[string]bool)
	for _, file := range files {
		if !file.IsDir() && !strings.HasSuffix(file.Name(), ".temp") {
			fileMap[file.Name()] = true
		}
	}

	dbMap := make(map[string]bool)
	for _, b := range dbBackups {
		dbMap[b.FileName] = true

		// Do not prune remote S3 backups during local disk sync.
		if b.StorageBackend == backupstorage.ProviderS3 {
			continue
		}

		// Cleanup logic: If DB record exists but file is gone, delete from DB
		if !fileMap[b.FileName] {
			if err := m.Store.DeleteBackup(b.Name); err != nil {
				log.Printf("Failed to remove ghost backup record %s: %v", b.Name, err)
			}
		}
	}

	servers, err := m.Store.ListServers()
	if err != nil {
		return err
	}

	for fileName := range fileMap {
		if dbMap[fileName] {
			continue
		}

		// Discovery logic for new files
		fInfo, err := os.Stat(filepath.Join(m.BackupsPath, fileName))
		if err != nil {
			continue
		}

		var serverID string
		for _, srv := range servers {
			safeName := sanitizeFileName(srv.Name)
			if strings.HasPrefix(fileName, safeName) {
				serverID = srv.ID
				break
			}
		}

		backup := &domain.Backup{
			ID:        uuid.New().String(),
			Name:      fileName,
			FileName:  fileName,
			ServerID:  serverID,
			Size:      fInfo.Size(),
			CreatedAt: fInfo.ModTime(),
			CreatedBy: "system",
		}

		if err := m.Store.SaveBackup(backup); err != nil {
			log.Printf("Failed to sync backup %s: %v", fileName, err)
		}
	}

	return nil
}

func (m *Manager) StartBackupJob(serverID, backupName, requestID, userID string, progressChan chan<- domain.ProgressEvent) {
	m.StartBackupJobWith(serverID, requestID, progressChan, func(ctx context.Context, progress chan<- domain.ProgressEvent) error {
		_, err := m.CreateBackup(ctx, serverID, backupName, userID, progress)
		return err
	})
}

func (m *Manager) StartBackupJobWith(serverID, requestID string, progressChan chan<- domain.ProgressEvent, create func(context.Context, chan<- domain.ProgressEvent) error) {
	if create == nil {
		if progressChan != nil {
			close(progressChan)
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())

	m.activeBackupsMu.Lock()
	m.activeBackups[requestID] = cancel
	m.activeBackupsMu.Unlock()

	go func() {
		defer close(progressChan)
		defer func() {
			m.activeBackupsMu.Lock()
			delete(m.activeBackups, requestID)
			m.activeBackupsMu.Unlock()
		}()

		if err := create(ctx, progressChan); err != nil {
			event := domain.ProgressEvent{
				ServerID: serverID,
				Message:  fmt.Sprintf("Error: %v", err),
				Progress: -1,
			}
			progressChan <- event
			return
		}

		event := domain.ProgressEvent{
			ServerID: serverID,
			Message:  "Backup created successfully",
			Progress: 100,
		}
		progressChan <- event
	}()
}

func (m *Manager) CancelBackup(requestID string) {
	m.activeBackupsMu.Lock()
	cancel, ok := m.activeBackups[requestID]
	if ok {
		delete(m.activeBackups, requestID)
	}
	m.activeBackupsMu.Unlock()

	if ok {
		cancel()
	}
}

func (m *Manager) isOnlineServer(srv *domain.Server) bool {
	if srv == nil {
		return false
	}
	if m.IsServerRunning != nil && m.IsServerRunning(srv.ID) {
		return true
	}
	return srv.Status == "RUNNING"
}

func (m *Manager) prepareOnlineBackup(ctx context.Context, srv *domain.Server) error {
	if m.PrepareOnlineBackup != nil {
		return m.PrepareOnlineBackup(ctx, srv)
	}
	// Fallback console command quiesce for Minecraft Java when running
	if (srv.PluginID == "" || srv.PluginID == "minecraft-java") && m.SendCommand != nil {
		if err := m.SendCommand(srv.ID, "save-off"); err != nil {
			return fmt.Errorf("send save-off: %w", err)
		}
		if err := m.SendCommand(srv.ID, "save-all flush"); err != nil {
			// Ensure save-on is attempted if save-all flush fails
			_ = m.SendCommand(srv.ID, "save-on")
			return fmt.Errorf("send save-all flush: %w", err)
		}
		if m.OnlineBackupSettleDelay > 0 {
			timer := time.NewTimer(m.OnlineBackupSettleDelay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				_ = m.SendCommand(srv.ID, "save-on")
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return nil
}

func (m *Manager) finalizeOnlineBackup(ctx context.Context, srv *domain.Server) error {
	if m.FinalizeOnlineBackup != nil {
		return m.FinalizeOnlineBackup(ctx, srv)
	}
	if (srv.PluginID == "" || srv.PluginID == "minecraft-java") && m.SendCommand != nil {
		if err := m.SendCommand(srv.ID, "save-on"); err != nil {
			return fmt.Errorf("send save-on: %w", err)
		}
	}
	return nil
}

func (m *Manager) CreateBackup(ctx context.Context, serverID string, backupName string, userID string, progressChan chan<- domain.ProgressEvent) (backupPath string, resultErr error) {
	var createdBackupName string
	var createdSize int64
	var storageBackend string
	defer func() {
		if m.OnEvent == nil {
			return
		}
		if resultErr != nil {
			m.OnEvent(domain.WebhookEventBackupFailed, serverID, map[string]any{
				"backup_name": backupName,
				"error":       resultErr.Error(),
			})
		} else {
			m.OnEvent(domain.WebhookEventBackupCompleted, serverID, map[string]any{
				"backup_name":     createdBackupName,
				"size":            createdSize,
				"storage_backend": storageBackend,
			})
		}
	}()

	release, err := m.AcquireBackupLease(serverID)
	if err != nil {
		return "", err
	}
	defer release()
	srv, err := m.Store.GetServerByID(serverID)
	if err != nil {
		return "", fmt.Errorf("could not get server info: %w", err)
	}
	if srv == nil {
		return "", fmt.Errorf("server with ID '%s' not found in database", serverID)
	}

	isOnline := m.isOnlineServer(srv)
	if isOnline {
		if err := m.prepareOnlineBackup(ctx, srv); err != nil {
			return "", fmt.Errorf("prepare online backup: %w", err)
		}
		defer func() {
			finalizeCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if finErr := m.finalizeOnlineBackup(finalizeCtx, srv); finErr != nil {
				resultErr = errors.Join(resultErr, fmt.Errorf("finalize online backup: %w", finErr))
			}
		}()
	}

	selection := BackupSelection{}
	if m.Policy != nil {
		selection, err = m.Policy(ctx, srv)
		if err != nil {
			return "", err
		}
	}
	if err = ValidateSelection(selection); err != nil {
		return "", err
	}
	after := selection.After
	cleanup := func() error {
		if after == nil {
			return nil
		}
		f := after
		after = nil
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return f(cleanupCtx)
	}
	defer func() {
		if err := cleanup(); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("backup compensation: %w", err))
		}
	}()
	if selection.Before != nil {
		if err = selection.Before(ctx); err != nil {
			return "", err
		}
	}

	folderName := srv.FolderName
	if folderName == "" {
		folderName = srv.ID
	}
	serverDir := filepath.Join(m.ServersPath, folderName)

	if _, err := os.Stat(serverDir); os.IsNotExist(err) {
		return "", fmt.Errorf("server directory for ID '%s' does not exist", serverID)
	}

	if backupName == "" {
		backupName = srv.Name
	}

	safeName := sanitizeFileName(backupName)
	timestamp := time.Now().Format("20060102-150405.000000000")
	backupFileName := fmt.Sprintf("%s-%s.zip", safeName, timestamp)
	backupFilePath := filepath.Join(m.BackupsPath, backupFileName)
	tempBackupFilePath := backupFilePath + ".temp"

	if err := os.MkdirAll(m.BackupsPath, 0755); err != nil {
		return "", fmt.Errorf("could not create backups directory: %w", err)
	}

	var totalSize int64
	filepath.Walk(serverDir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			totalSize += info.Size()
		}
		return nil
	})
	metadata := metadataFor(srv)
	metadata.Includes = selection.Includes
	metadata.Excludes = selection.Excludes
	containerExecution, err := m.Store.GetContainerExecution(srv.ID)
	if err != nil {
		return "", fmt.Errorf("read portable container metadata: %w", err)
	}
	if containerExecution != nil {
		if !validImageDigest(containerExecution.ImageDigest) {
			return "", fmt.Errorf("container execution journal has an invalid portable image digest")
		}
		metadata.ExecutionBackend = "podman-rootless"
		metadata.ContainerImageDigest = containerExecution.ImageDigest
	}

	backupFile, err := os.Create(tempBackupFilePath)
	if err != nil {
		return "", fmt.Errorf("could not create backup file: %w", err)
	}

	zipWriter := zip.NewWriter(backupFile)
	metadataBytes, err := json.Marshal(metadata)
	if err == nil {
		var metadataWriter io.Writer
		metadataWriter, err = zipWriter.Create(backupMetadataName)
		if err == nil {
			_, err = metadataWriter.Write(metadataBytes)
		}
	}
	if err != nil {
		_ = zipWriter.Close()
		_ = backupFile.Close()
		_ = os.Remove(tempBackupFilePath)
		return "", err
	}

	var processedSize int64
	var lastProgress int

	err = filepath.Walk(serverDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if isOnline && os.IsNotExist(err) {
				return nil
			}
			return err
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		relPath, err := filepath.Rel(serverDir, path)
		if err != nil {
			return err
		}

		if relPath == "." || filepath.ToSlash(relPath) == backupMetadataName {
			return nil
		}

		if isOnline && filepath.Base(relPath) == "session.lock" {
			return nil
		}

		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		if !info.IsDir() && !selection.Contains(filepath.ToSlash(relPath)) {
			return nil
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relPath)

		if info.IsDir() {
			header.Name += "/"
		} else {
			header.Method = zip.Deflate
		}

		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}

		if !info.IsDir() {
			file, err := os.Open(path)
			if err != nil {
				if isOnline && os.IsNotExist(err) {
					return nil
				}
				return err
			}
			_, err = io.Copy(writer, file)
			_ = file.Close()
			if err != nil {
				return err
			}

			processedSize += info.Size()
			if totalSize > 0 && progressChan != nil {
				percentage := (float64(processedSize) / float64(totalSize)) * 100
				progressInt := int(percentage)

				if progressInt > lastProgress {
					lastProgress = progressInt
					progressChan <- domain.ProgressEvent{
						Message:      fmt.Sprintf("Backing up... %d%%", progressInt),
						Progress:     percentage,
						CurrentBytes: processedSize,
						TotalBytes:   totalSize,
					}
				}
			}
		}
		return err
	})

	zipErr := zipWriter.Close()
	fileErr := backupFile.Close()

	if err != nil || zipErr != nil || fileErr != nil {
		os.Remove(tempBackupFilePath)
		if err != nil {
			return "", fmt.Errorf("error creating backup: %w", err)
		}
		return "", fmt.Errorf("error closing files: %v, %v", zipErr, fileErr)
	}

	if err = cleanup(); err != nil {
		_ = os.Remove(tempBackupFilePath)
		return "", fmt.Errorf("backup compensation: %w", err)
	}
	if err = ctx.Err(); err != nil {
		_ = os.Remove(tempBackupFilePath)
		return "", err
	}

	adapter, err := m.ActiveStorageAdapter()
	if err != nil {
		_ = os.Remove(tempBackupFilePath)
		return "", fmt.Errorf("backup storage adapter: %w", err)
	}

	info, err := os.Stat(tempBackupFilePath)
	if err != nil {
		_ = os.Remove(tempBackupFilePath)
		return "", err
	}
	createdSize = info.Size()
	createdBackupName = backupFileName
	storageBackend = adapter.Provider()

	if adapter.Provider() == backupstorage.ProviderS3 {
		f, openErr := os.Open(tempBackupFilePath)
		if openErr != nil {
			_ = os.Remove(tempBackupFilePath)
			return "", fmt.Errorf("open temp backup for s3 upload: %w", openErr)
		}
		uploadErr := adapter.Upload(ctx, backupFileName, f, info.Size())
		_ = f.Close()
		_ = os.Remove(tempBackupFilePath)
		if uploadErr != nil {
			return "", fmt.Errorf("upload backup to s3: %w", uploadErr)
		}
		backupFilePath = backupFileName
	} else {
		if err := os.Rename(tempBackupFilePath, backupFilePath); err != nil {
			return "", fmt.Errorf("error renaming temp file: %w", err)
		}
	}

	backup := &domain.Backup{
		ID:             uuid.New().String(),
		Name:           backupFileName,
		FileName:       backupFileName,
		ServerID:       serverID,
		Size:           createdSize,
		StorageBackend: storageBackend,
		CreatedAt:      time.Now(),
		CreatedBy:      userID,
	}
	if err := m.Store.SaveBackup(backup); err != nil {
		if storageBackend == backupstorage.ProviderS3 {
			_ = adapter.Delete(context.Background(), backupFileName)
		} else {
			_ = os.Remove(backupFilePath)
		}
		return "", err
	}
	if err := m.applyBackupLimit(serverID); err != nil {
		log.Printf("Backup limit enforcement failed for server %s: %v", serverID, err)
	}

	return backupFilePath, nil
}

func (m *Manager) RestoreBackup(backupName string, targetServerID string, newServerName string, newServerRAM int, newServerLoader, newServerVersion string) error {
	if backupName == "" || filepath.Base(backupName) != backupName || strings.ContainsAny(backupName, "\\:") {
		return fmt.Errorf("invalid backup name")
	}
	if targetServerID != "" {
		release, err := m.StoppedLease(targetServerID)
		if err != nil {
			return err
		}
		defer release()
	}
	if err := os.MkdirAll(m.ServersPath, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(m.ServersPath, ".restore-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	archivePath := filepath.Join(m.BackupsPath, backupName)
	if m.Store != nil {
		if b, bErr := m.Store.GetBackupByName(backupName); bErr == nil && b != nil && b.StorageBackend == backupstorage.ProviderS3 {
			adapter, aErr := m.AdapterForBackend(backupstorage.ProviderS3)
			if aErr != nil {
				return fmt.Errorf("s3 adapter for restore: %w", aErr)
			}
			rc, _, dErr := adapter.Download(context.Background(), backupName)
			if dErr != nil {
				return fmt.Errorf("download s3 backup for restore: %w", dErr)
			}
			tmpArchive, tErr := os.CreateTemp(m.ServersPath, ".restore-s3-*.zip")
			if tErr != nil {
				_ = rc.Close()
				return tErr
			}
			tmpPath := tmpArchive.Name()
			defer os.Remove(tmpPath)
			_, cErr := io.Copy(tmpArchive, rc)
			_ = rc.Close()
			closeErr := tmpArchive.Close()
			if cErr != nil || closeErr != nil {
				return errors.Join(cErr, closeErr)
			}
			archivePath = tmpPath
		}
	}
	if err = unarchive(archivePath, stage); err != nil {
		return fmt.Errorf("failed to validate/extract backup: %w", err)
	}
	meta, err := readArchiveMetadata(stage)
	if err != nil {
		return err
	}
	if targetServerID == "" && m.AcquirePlugin != nil {
		release := m.AcquirePlugin(meta.PluginID)
		defer release()
	}
	var target *domain.Server
	var originalTarget *domain.Server
	if targetServerID != "" {
		target, err = m.Store.GetServerByID(targetServerID)
		if err != nil {
			return err
		}
		if target == nil {
			return fmt.Errorf("server not found")
		}
		original := *target
		originalTarget = &original
		identity := metadataFor(target)
		if identity.PluginID != meta.PluginID || identity.TypeID != meta.TypeID {
			return fmt.Errorf("backup plugin/type is incompatible with target")
		}
	} else {
		if newServerName == "" {
			return fmt.Errorf("server name is required for new server")
		}
		id := uuid.New().String()
		folder := sanitizeFileName(newServerName)
		if _, err = os.Stat(filepath.Join(m.ServersPath, folder)); !os.IsNotExist(err) {
			folder += "-" + id[:8]
		}
		target = &domain.Server{ID: id, Name: newServerName, FolderName: folder, PluginID: meta.PluginID, TypeID: meta.TypeID, Configuration: meta.Configuration, Version: meta.Version, Loader: meta.Loader, JavaVersion: meta.JavaVersion, RAM: meta.RAM, Port: meta.Port, CustomArgs: meta.CustomArgs, Status: "STOPPED", CreatedAt: time.Now()}
		if meta.PluginID == "minecraft-java" {
			port, e := server.AllocatePort(m.Store)
			if e != nil {
				return e
			}
			target.Port = port
			if newServerRAM > 0 {
				target.RAM = newServerRAM
			}
			if newServerLoader != "" {
				target.Loader = newServerLoader
			}
			if newServerVersion != "" {
				target.Version = newServerVersion
			}
		}
	}
	folder := target.FolderName
	if folder == "" {
		folder = target.ID
	}
	targetDir := filepath.Join(m.ServersPath, folder)
	rootAbs, _ := filepath.Abs(m.ServersPath)
	targetAbs, e := filepath.Abs(targetDir)
	if e != nil || !strings.HasPrefix(targetAbs, rootAbs+string(os.PathSeparator)) {
		return fmt.Errorf("target directory outside server root")
	}
	if targetServerID != "" {
		if err = preserveUnselected(targetDir, stage, BackupSelection{Includes: meta.Includes, Excludes: meta.Excludes}); err != nil {
			return err
		}
	}
	if targetServerID == "" && m.PrepareNewRuntime != nil {
		if err = m.PrepareNewRuntime(context.Background(), target, stage, meta); err != nil {
			return err
		}
	}
	if m.PrepareRestore != nil {
		if err = m.PrepareRestore(context.Background(), target, stage, meta); err != nil {
			return fmt.Errorf("restore preparation: %w", err)
		}
	}
	validationTarget := *target
	if m.ValidateRestore != nil {
		if err = m.ValidateRestore(context.Background(), &validationTarget); err != nil {
			return fmt.Errorf("restored server validation: %w", err)
		}
	}
	if meta.ExecutionBackend != "" {
		if m.ValidateRuntime == nil {
			return fmt.Errorf("container backup compatibility cannot be verified")
		}
		if err = m.ValidateRuntime(context.Background(), &validationTarget, meta); err != nil {
			return fmt.Errorf("restored container runtime compatibility: %w", err)
		}
	}
	if meta.PluginID == "minecraft-java" {
		if err = server.UpdateServerProperties(stage, target.Port); err != nil {
			return fmt.Errorf("failed to prepare Java properties: %w", err)
		}
	}
	// Publish only after full extraction, compatibility and configuration validation.
	oldDir := ""
	if m.BeforeReplace != nil {
		if err = m.BeforeReplace(context.Background(), target, meta); err != nil {
			return fmt.Errorf("prepare owned runtime for data replacement: %w", err)
		}
	}
	if targetServerID != "" {
		oldDir, err = os.MkdirTemp(m.ServersPath, ".restore-old-")
		if err != nil {
			return err
		}
		if err = os.Remove(oldDir); err != nil {
			return err
		}
		if err = os.Rename(targetDir, oldDir); err != nil {
			return err
		}
	}
	rollback := func() error {
		removeErr := os.RemoveAll(targetDir)
		if oldDir != "" {
			if restoreErr := os.Rename(oldDir, targetDir); restoreErr != nil {
				return errors.Join(removeErr, fmt.Errorf("original world retained at %s; rollback failed: %w", oldDir, restoreErr))
			}
		}
		return removeErr
	}
	if err = os.Rename(stage, targetDir); err != nil {
		if oldDir != "" {
			if restoreErr := os.Rename(oldDir, targetDir); restoreErr != nil {
				return errors.Join(err, fmt.Errorf("original world retained at %s; rollback failed: %w", oldDir, restoreErr))
			}
		}
		return err
	}
	if targetServerID == "" {
		if err = m.Store.SaveServer(target); err != nil {
			return errors.Join(err, rollback())
		}
	} else if m.PrepareRestore != nil {
		if err = m.Store.RestorePluginSnapshots(target.PluginID, []domain.Server{*target}); err != nil {
			return errors.Join(err, rollback())
		}
	}
	if meta.ExecutionBackend == "podman-rootless" {
		execution, loadErr := m.Store.GetContainerExecution(target.ID)
		if loadErr != nil {
			err = loadErr
		} else {
			if execution == nil {
				execution = &storage.ContainerExecutionRecord{ServerID: target.ID, ExecutionID: uuid.NewString()}
			}
			execution.ContainerID = ""
			execution.ImageDigest = meta.ContainerImageDigest
			execution.State = "installed"
			execution.InstallStage = ""
			execution.InstallDigest = ""
			err = m.Store.SaveContainerExecution(*execution)
		}
		if err != nil {
			var cleanupErr error
			if targetServerID == "" {
				cleanupErr = m.Store.DeleteServer(target.ID)
			} else if originalTarget != nil {
				cleanupErr = m.Store.RestorePluginSnapshots(originalTarget.PluginID, []domain.Server{*originalTarget})
			}
			return errors.Join(fmt.Errorf("could not record portable container runtime: %w", err), cleanupErr, rollback())
		}
	}

	if oldDir != "" {
		if err = os.RemoveAll(oldDir); err != nil {
			return fmt.Errorf("restore published but old directory cleanup failed: %w", err)
		}
	}
	return nil
}

func unarchive(src, dest string) error {
	if strings.HasSuffix(strings.ToLower(src), ".zip") {
		return unarchiveZip(src, dest)
	}

	archive, err := unarr.NewArchive(src)
	if err != nil {
		return err
	}
	defer archive.Close()

	destClean := filepath.Clean(dest)
	if err := os.MkdirAll(destClean, 0755); err != nil {
		return err
	}

	for {
		err := archive.Entry()
		if err != nil {
			if err == io.EOF {
				break
			}
			return err
		}

		name := archive.Name()
		target := filepath.Join(destClean, name)

		if !strings.HasPrefix(target, destClean+string(os.PathSeparator)) && target != destClean {
			return fmt.Errorf("illegal archive entry: %s", name)
		}

		if strings.HasSuffix(name, "/") {
			os.MkdirAll(target, 0755)
			continue
		}

		os.MkdirAll(filepath.Dir(target), 0755)
		f, err := os.Create(target)
		if err != nil {
			return err
		}

		_, err = io.Copy(f, archive)
		f.Close()
		if err != nil {
			return err
		}
	}

	return nil
}

func unarchiveZip(src, dest string) error {
	return unarchiveZipContext(context.Background(), src, dest)
}

func unarchiveZipContext(ctx context.Context, src, dest string) error {
	return unarchiveZipContextWithLimit(ctx, src, dest, 0)
}

func unarchiveZipContextWithLimit(ctx context.Context, src, dest string, maxExpanded uint64) error {
	if ctx == nil {
		return errors.New("archive extraction context is unavailable")
	}
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	destClean := filepath.Clean(dest)
	if err := os.MkdirAll(destClean, 0755); err != nil {
		return err
	}

	var expanded uint64
	for _, entry := range r.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.FileInfo().IsDir() {
			if maxExpanded > 0 && (entry.UncompressedSize64 > maxExpanded-expanded) {
				return errors.New("backup archive exceeds the expanded size limit")
			}
			expanded += entry.UncompressedSize64
		}
		name := filepath.Clean(entry.Name)
		if strings.ContainsAny(entry.Name, "\\:") || entry.Mode()&os.ModeSymlink != 0 || (!entry.FileInfo().IsDir() && !entry.Mode().IsRegular()) {
			return fmt.Errorf("illegal archive entry: %s", entry.Name)
		}
		if name == "." || strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			return fmt.Errorf("illegal archive entry: %s", entry.Name)
		}

		target := filepath.Join(destClean, name)
		if !strings.HasPrefix(target, destClean+string(os.PathSeparator)) && target != destClean {
			return fmt.Errorf("illegal archive entry: %s", entry.Name)
		}

		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, entry.Mode()); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}

		rc, err := entry.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, entry.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		reader := io.Reader(backupContextReader{ctx: ctx, reader: rc})
		if entry.UncompressedSize64 < uint64(^uint64(0)>>1) {
			reader = io.LimitReader(reader, int64(entry.UncompressedSize64)+1)
		}
		copied, copyErr := io.Copy(out, reader)
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if uint64(copied) != entry.UncompressedSize64 {
			return errors.New("backup archive entry size does not match its header")
		}
	}

	return nil
}

type backupContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r backupContextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}

func (m *Manager) UpdateBackup(name, serverID string) error {
	if err := m.Store.UpdateBackup(name, serverID); err != nil {
		return err
	}

	if serverID != "" {
		if err := m.applyBackupLimit(serverID); err != nil {
			log.Printf("Backup limit enforcement failed for server %s: %v", serverID, err)
		}
	}

	return nil
}

func (m *Manager) applyBackupLimit(serverID string) error {
	srv, err := m.Store.GetServerByID(serverID)
	if err != nil {
		return err
	}
	if srv == nil || srv.AutoBackupMaxBackups <= 0 {
		return nil
	}

	backups, err := m.Store.ListBackupsByServerID(serverID)
	if err != nil {
		return err
	}

	excess := len(backups) - srv.AutoBackupMaxBackups
	if excess <= 0 {
		return nil
	}

	for i := 0; i < excess; i++ {
		if err := m.deleteBackupFileAndRecord(backups[i].Name); err != nil {
			log.Printf("Failed deleting old backup %s while enforcing limit: %v", backups[i].Name, err)
		}
	}

	return nil
}

func (m *Manager) deleteBackupFileAndRecord(name string) error {
	if name == "" {
		return fmt.Errorf("invalid backup name")
	}

	backend := backupstorage.ProviderLocal
	if m.Store != nil {
		if b, err := m.Store.GetBackupByName(name); err == nil && b != nil && b.StorageBackend != "" {
			backend = b.StorageBackend
		}
	}

	if backend == backupstorage.ProviderS3 {
		adapter, err := m.AdapterForBackend(backend)
		if err != nil {
			return err
		}
		if err := adapter.Delete(context.Background(), name); err != nil {
			return err
		}
		return m.Store.DeleteBackup(name)
	}

	backupPath := filepath.Join(m.BackupsPath, name)
	if err := os.Remove(backupPath); err != nil && !os.IsNotExist(err) {
		return err
	}

	return m.Store.DeleteBackup(name)
}

func sanitizeFileName(name string) string {
	name = strings.ReplaceAll(name, " ", "_")
	// Allow most Unicode characters but remove path-illegal and potentially dangerous ones.
	// Illegal in Windows/Unix: / \ : * ? " < > |
	reg := regexp.MustCompile(`[\\/:*?"<>|]`)
	sanitized := reg.ReplaceAllString(name, "")

	// Truncate but avoid cutting in the middle of a multi-byte character
	if len(sanitized) > 100 {
		runes := []rune(sanitized)
		if len(runes) > 50 {
			sanitized = string(runes[:50])
		}
	}
	return sanitized
}
