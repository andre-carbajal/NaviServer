package backup

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"errors"
	"io"
	backupstorage "naviserver/internal/backup/storage"
	"naviserver/internal/domain"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOnlineBackupQuiesceAndGuaranteedResumeOnSuccessAndFailure(t *testing.T) {
	m, store, serversPath, _ := newTestBackupManager(t)
	m.OnlineBackupSettleDelay = 0

	srv := &domain.Server{
		ID:         "mc-online",
		Name:       "Survival",
		FolderName: "mc-online",
		PluginID:   "minecraft-java",
		TypeID:     "minecraft-java",
		Version:    "1.21.1",
		Port:       25565,
		Status:     "RUNNING",
		CreatedAt:  time.Now().UTC(),
	}
	if err := store.SaveServer(srv); err != nil {
		t.Fatal(err)
	}
	srvDir := filepath.Join(serversPath, srv.FolderName)
	if err := os.MkdirAll(srvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srvDir, "level.dat"), []byte("world-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srvDir, "session.lock"), []byte("locked"), 0o644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var cmds []string
	m.IsServerRunning = func(id string) bool { return id == srv.ID }
	m.PrepareOnlineBackup = func(_ context.Context, _ *domain.Server) error {
		mu.Lock()
		cmds = append(cmds, "prepare")
		mu.Unlock()
		return nil
	}
	m.FinalizeOnlineBackup = func(_ context.Context, _ *domain.Server) error {
		mu.Lock()
		cmds = append(cmds, "finalize")
		mu.Unlock()
		return nil
	}

	// 1. Successful online backup: prepare -> archive (skipping session.lock) -> finalize
	backupPath, err := m.CreateBackup(context.Background(), srv.ID, "hot-backup", "admin", nil)
	if err != nil {
		t.Fatalf("CreateBackup online failed: %v", err)
	}
	if !reflect.DeepEqual(cmds, []string{"prepare", "finalize"}) {
		t.Fatalf("unexpected quiesce hooks: %v", cmds)
	}

	z, err := zip.OpenReader(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	hasLevel := false
	hasLock := false
	for _, f := range z.File {
		if f.Name == "level.dat" {
			hasLevel = true
		}
		if f.Name == "session.lock" {
			hasLock = true
		}
	}
	_ = z.Close()
	if !hasLevel || hasLock {
		t.Fatalf("expected level.dat=true session.lock=false, got level=%v lock=%v", hasLevel, hasLock)
	}

	// 2. Failed/cancelled online backup MUST still run finalize via defer!
	cmds = nil
	ctx, cancel := context.WithCancel(context.Background())
	m.Policy = func(context.Context, *domain.Server) (BackupSelection, error) {
		cancel()
		return BackupSelection{}, errors.New("simulated policy failure")
	}
	if _, err := m.CreateBackup(ctx, srv.ID, "fail-backup", "admin", nil); err == nil {
		t.Fatal("expected error from failing policy")
	}
	if !reflect.DeepEqual(cmds, []string{"prepare", "finalize"}) {
		t.Fatalf("expected guaranteed finalize after failure, got hooks: %v", cmds)
	}
}

func TestS3BackupLifecycleAndRetentionPruning(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}

	mockS3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		trimmed := strings.TrimPrefix(r.URL.Path, "/")
		parts := strings.SplitN(trimmed, "/", 2)
		key := ""
		if len(parts) == 2 {
			key = parts[1]
		}
		switch r.Method {
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			objects[key] = b
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if r.URL.Query().Get("list-type") == "2" {
				type resp struct {
					XMLName xml.Name `xml:"ListBucketResult"`
				}
				_ = xml.NewEncoder(w).Encode(resp{})
				return
			}
			mu.Lock()
			b, ok := objects[key]
			mu.Unlock()
			if !ok {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		case http.MethodDelete:
			mu.Lock()
			delete(objects, key)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer mockS3.Close()

	m, store, serversPath, _ := newTestBackupManager(t)
	createTestServerForBackups(t, store, "srv-s3", 1, false, nil)
	srvDir := filepath.Join(serversPath, "server-srv-s3")
	if err := os.MkdirAll(srvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srvDir, "world.dat"), []byte("s3-world-v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := m.SetStorageConfig(backupstorage.Config{
		Provider:        backupstorage.ProviderS3,
		Endpoint:        mockS3.URL,
		Region:          "us-east-1",
		Bucket:          "backups",
		Prefix:          "navi",
		AccessKeyID:     "key",
		SecretAccessKey: "secret",
		UsePathStyle:    true,
	})
	if err != nil {
		t.Fatalf("SetStorageConfig: %v", err)
	}

	firstName, err := m.CreateBackup(context.Background(), "srv-s3", "first", "admin", nil)
	if err != nil {
		t.Fatalf("first S3 CreateBackup failed: %v", err)
	}

	rec, err := store.GetBackupByName(firstName)
	if err != nil || rec == nil || rec.StorageBackend != "s3" {
		t.Fatalf("expected DB record with storage_backend=s3, got %+v err=%v", rec, err)
	}

	// SyncBackups must NOT delete remote S3 records
	if err := m.SyncBackups(); err != nil {
		t.Fatalf("SyncBackups failed: %v", err)
	}
	if stillThere, _ := store.GetBackupByName(firstName); stillThere == nil {
		t.Fatal("SyncBackups wrongly deleted S3 backup record")
	}

	// OpenBackup downloads from S3
	rc, _, err := m.OpenBackup(context.Background(), firstName)
	if err != nil {
		t.Fatalf("OpenBackup from S3 failed: %v", err)
	}
	raw, _ := io.ReadAll(rc)
	_ = rc.Close()
	if len(raw) == 0 {
		t.Fatal("downloaded empty S3 backup")
	}

	// Modify world and restore from S3
	if err := os.WriteFile(filepath.Join(srvDir, "world.dat"), []byte("corrupted"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.RestoreBackup(firstName, "srv-s3", "", 0, "", ""); err != nil {
		t.Fatalf("RestoreBackup from S3 failed: %v", err)
	}
	restored, _ := os.ReadFile(filepath.Join(srvDir, "world.dat"))
	if string(restored) != "s3-world-v1" {
		t.Fatalf("expected restored world 's3-world-v1', got %q", string(restored))
	}

	// Creating a second backup with maxBackups=1 should prune the first from S3
	time.Sleep(10 * time.Millisecond)
	secondName, err := m.CreateBackup(context.Background(), "srv-s3", "second", "admin", nil)
	if err != nil {
		t.Fatalf("second S3 CreateBackup failed: %v", err)
	}
	mu.Lock()
	_, firstExists := objects["navi/"+firstName]
	_, secondExists := objects["navi/"+secondName]
	mu.Unlock()
	if firstExists || !secondExists {
		t.Fatalf("expected retention pruning on S3: firstExists=%v secondExists=%v", firstExists, secondExists)
	}
}

func TestAcquireBackupLeaseSerializesAcrossRunningToStoppedTransition(t *testing.T) {
	m, store, _, _ := newTestBackupManager(t)
	createTestServerForBackups(t, store, "srv-transition", 2, false, nil)
	if err := store.UpdateStatus("srv-transition", "RUNNING"); err != nil {
		t.Fatal(err)
	}
	m.AcquireStopped = func(id string) (func(), error) {
		return func() {}, nil
	}

	releaseOnline, err := m.AcquireBackupLease("srv-transition")
	if err != nil {
		t.Fatalf("online AcquireBackupLease failed: %v", err)
	}

	// Simulate server stopping while the online backup is still in flight.
	if err := store.UpdateStatus("srv-transition", "STOPPED"); err != nil {
		t.Fatal(err)
	}

	acquiredStopped := make(chan func(), 1)
	errCh := make(chan error, 1)
	go func() {
		rel, err := m.AcquireBackupLease("srv-transition")
		if err != nil {
			errCh <- err
			return
		}
		acquiredStopped <- rel
	}()

	select {
	case rel := <-acquiredStopped:
		rel()
		releaseOnline()
		t.Fatal("stopped backup lease overlapped with in-flight online backup lease")
	case err := <-errCh:
		releaseOnline()
		t.Fatalf("stopped AcquireBackupLease failed unexpectedly: %v", err)
	case <-time.After(80 * time.Millisecond):
	}

	releaseOnline()

	select {
	case rel := <-acquiredStopped:
		rel()
	case err := <-errCh:
		t.Fatalf("stopped AcquireBackupLease failed after release: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("stopped AcquireBackupLease did not acquire after online lease released")
	}
}
