package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	backupstorage "naviserver/internal/backup/storage"
	"naviserver/internal/domain"
	"naviserver/internal/logging"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Manager struct {
	AcquirePlugin           func(string) func()
	PrepareNewRuntime       func(context.Context, *domain.Server, string, RestoreMetadata) error
	PrepareRestore          func(context.Context, *domain.Server, string, RestoreMetadata) error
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

type Info struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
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
				logging.Component("backup").Warn("failed to remove ghost backup record", "backup", b.Name, "err", err)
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
			logging.Component("backup").Warn("failed to sync backup", "file", fileName, "err", err)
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
		logging.Component("backup").Warn("backup limit enforcement failed", "server_id", serverID, "err", err)
	}

	logging.Component("backup").Info("backup created",
		"server_id", serverID,
		"backup", backupFileName,
		"backend", storageBackend,
		"size", createdSize,
	)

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
	if targetServerID != "" {
		target, err = m.Store.GetServerByID(targetServerID)
		if err != nil {
			return err
		}
		if target == nil {
			return fmt.Errorf("server not found")
		}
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
	if meta.PluginID == "minecraft-java" {
		if err = server.UpdateServerProperties(stage, target.Port); err != nil {
			return fmt.Errorf("failed to prepare Java properties: %w", err)
		}
	}
	// Publish only after full extraction, compatibility and configuration validation.
	oldDir := ""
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

	if oldDir != "" {
		if err = os.RemoveAll(oldDir); err != nil {
			return fmt.Errorf("restore published but old directory cleanup failed: %w", err)
		}
	}
	logging.Component("backup").Info("backup restored",
		"backup", backupName,
		"server_id", target.ID,
		"new_server", targetServerID == "",
	)
	return nil
}

func (m *Manager) UpdateBackup(name, serverID string) error {
	if err := m.Store.UpdateBackup(name, serverID); err != nil {
		return err
	}

	if serverID != "" {
		if err := m.applyBackupLimit(serverID); err != nil {
			logging.Component("backup").Warn("backup limit enforcement failed", "server_id", serverID, "err", err)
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

	for i := range excess {
		if err := m.deleteBackupFileAndRecord(backups[i].Name); err != nil {
			logging.Component("backup").Warn("failed deleting old backup while enforcing limit", "backup", backups[i].Name, "server_id", serverID, "err", err)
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
