package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"naviserver/internal/domain"
	"naviserver/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func backupPluginFixture(t *testing.T) (*Manager, *domain.Server) {
	t.Helper()
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	m := NewManager(filepath.Join(root, "servers"), filepath.Join(root, "backups"), store)
	s := &domain.Server{ID: "game", Name: "Game", FolderName: "game-folder", PluginID: "bedrock", TypeID: "bedrock", Configuration: json.RawMessage(`{"port":19132}`), Status: "STOPPED", CreatedAt: time.Now(), AutoBackupMaxBackups: 1}
	if err = store.SaveServer(s); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(m.ServersPath, s.FolderName), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(m.ServersPath, s.FolderName, "world.dat"), []byte("original-world"), 0600); err != nil {
		t.Fatal(err)
	}
	return m, s
}
func writeBackupArchive(t *testing.T, m *Manager, name string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(m.BackupsPath, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(m.BackupsPath, name))
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, data := range files {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = entry.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}
func assertOriginalWorld(t *testing.T, m *Manager, s *domain.Server) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(m.ServersPath, s.FolderName, "world.dat"))
	if err != nil || string(b) != "original-world" {
		t.Fatalf("original world lost: %q %v", b, err)
	}
}
func TestPluginBackupSelectionMetadataAndRestore(t *testing.T) {
	m, s := backupPluginFixture(t)
	gameDir := filepath.Join(m.ServersPath, s.FolderName)
	if err := os.WriteFile(filepath.Join(gameDir, "ignored.log"), []byte("ignore"), 0600); err != nil {
		t.Fatal(err)
	}
	m.Policy = func(context.Context, *domain.Server) (BackupSelection, error) {
		return BackupSelection{Includes: []string{"**"}, Excludes: []string{"*.log"}}, nil
	}
	backupPath, err := m.CreateBackup(context.Background(), s.ID, "", "user", nil)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range z.File {
		names[f.Name] = true
	}
	z.Close()
	if names["ignored.log"] || !names["world.dat"] || !names[backupMetadataName] {
		t.Fatalf("bad selection/metadata %v", names)
	}
	if err = os.WriteFile(filepath.Join(gameDir, "world.dat"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = m.RestoreBackup(filepath.Base(backupPath), s.ID, "", 0, "", ""); err != nil {
		t.Fatal(err)
	}
	assertOriginalWorld(t, m, s)
	if _, err = os.Stat(filepath.Join(gameDir, "server.properties")); !os.IsNotExist(err) {
		t.Fatal("generic restore wrote Java properties")
	}
	if _, err = os.Stat(filepath.Join(gameDir, backupMetadataName)); !os.IsNotExist(err) {
		t.Fatal("metadata leaked into game files")
	}
}

func TestContainerBackupStoresOnlyPortableRuntimePinAndRecreatesStoppedJournal(t *testing.T) {
	m, s := backupPluginFixture(t)
	imageDigest := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := m.Store.SaveContainerExecution(storage.ContainerExecutionRecord{ServerID: s.ID, ExecutionID: "execution-123", ContainerID: "0123456789abcdef0123456789abcdef", ImageDigest: imageDigest, State: "stopped"}); err != nil {
		t.Fatal(err)
	}
	backupPath, err := m.CreateBackup(context.Background(), s.ID, "portable", "user", nil)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.OpenReader(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	for _, entry := range archive.File {
		if entry.Name == backupMetadataName {
			reader, openErr := entry.Open()
			if openErr != nil {
				t.Fatal(openErr)
			}
			raw, err = io.ReadAll(reader)
			_ = reader.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	_ = archive.Close()
	var metadata RestoreMetadata
	if err := json.Unmarshal(raw, &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.ExecutionBackend != "podman-rootless" || metadata.ContainerImageDigest != imageDigest {
		t.Fatalf("portable runtime metadata = %#v", metadata)
	}
	if strings.Contains(string(raw), "execution-123") || strings.Contains(string(raw), "0123456789abcdef") || strings.Contains(string(raw), m.ServersPath) {
		t.Fatalf("backup leaked host-specific container identity or path: %s", raw)
	}
	if err := os.WriteFile(filepath.Join(m.ServersPath, s.FolderName, "world.dat"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	beforeReplace := 0
	m.ValidateRuntime = func(_ context.Context, _ *domain.Server, restored RestoreMetadata) error {
		if restored.ContainerImageDigest != imageDigest {
			return fmt.Errorf("unexpected image digest")
		}
		return nil
	}
	m.BeforeReplace = func(_ context.Context, _ *domain.Server, restored RestoreMetadata) error {
		beforeReplace++
		if restored.ExecutionBackend != "podman-rootless" {
			return fmt.Errorf("missing container backend")
		}
		return nil
	}
	if err := m.RestoreBackup(filepath.Base(backupPath), s.ID, "", 0, "", ""); err != nil {
		t.Fatal(err)
	}
	if beforeReplace != 1 {
		t.Fatalf("stopped runtime replacement callback count = %d", beforeReplace)
	}
	execution, err := m.Store.GetContainerExecution(s.ID)
	if err != nil || execution == nil || execution.ContainerID != "" || execution.State != "installed" || execution.ImageDigest != imageDigest {
		t.Fatalf("restored execution journal = %#v, err=%v", execution, err)
	}
	assertOriginalWorld(t, m, s)
}
func TestPluginRestoreFailureNeverErasesWorld(t *testing.T) {
	for _, kind := range []string{"traversal", "incompatible", "invalid-metadata", "legacy-java"} {
		t.Run(kind, func(t *testing.T) {
			m, s := backupPluginFixture(t)
			meta, _ := json.Marshal(archiveMetadata{SchemaVersion: 1, PluginID: s.PluginID, TypeID: s.TypeID})
			files := map[string]string{backupMetadataName: string(meta), "world.dat": "replacement"}
			switch kind {
			case "traversal":
				files["../escaped"] = "bad"
			case "incompatible":
				files[backupMetadataName] = `{"schemaVersion":1,"pluginId":"other","typeId":"other"}`
			case "invalid-metadata":
				files[backupMetadataName] = "{"
			case "legacy-java":
				delete(files, backupMetadataName)
			}
			writeBackupArchive(t, m, "failure.zip", files)
			if err := m.RestoreBackup("failure.zip", s.ID, "", 0, "", ""); err == nil {
				t.Fatal("invalid restore accepted")
			}
			assertOriginalWorld(t, m, s)
		})
	}
}
func TestPluginRestoreValidationFailurePreservesWorld(t *testing.T) {
	m, s := backupPluginFixture(t)
	meta, _ := json.Marshal(metadataFor(s))
	writeBackupArchive(t, m, "backup.zip", map[string]string{backupMetadataName: string(meta), "world.dat": "replacement"})
	m.ValidateRestore = func(context.Context, *domain.Server) error { return errors.New("plugin unavailable") }
	if err := m.RestoreBackup("backup.zip", s.ID, "", 0, "", ""); err == nil {
		t.Fatal("validation failure ignored")
	}
	assertOriginalWorld(t, m, s)
}

func TestPluginRestorePreparationFailurePreservesExistingAndRejectsNew(t *testing.T) {
	for _, target := range []string{"existing", "new"} {
		t.Run(target, func(t *testing.T) {
			m, s := backupPluginFixture(t)
			meta, err := json.Marshal(metadataFor(s))
			if err != nil {
				t.Fatal(err)
			}
			writeBackupArchive(t, m, "unavailable.zip", map[string]string{backupMetadataName: string(meta), "world.dat": "replacement"})
			m.PrepareRestore = func(context.Context, *domain.Server, string, RestoreMetadata) error {
				return errors.New("plugin adapter unavailable")
			}
			var restoreErr error
			if target == "existing" {
				restoreErr = m.RestoreBackup("unavailable.zip", s.ID, "", 0, "", "")
			} else {
				restoreErr = m.RestoreBackup("unavailable.zip", "", "Unavailable clone", 0, "", "")
			}
			if restoreErr == nil {
				t.Fatal("restore succeeded without the required plugin adapter")
			}
			if target == "existing" {
				assertOriginalWorld(t, m, s)
				return
			}
			servers, err := m.Store.ListServers()
			if err != nil || len(servers) != 1 || servers[0].ID != s.ID {
				t.Fatalf("unavailable adapter created a server record: %+v (%v)", servers, err)
			}
			if _, err := os.Stat(filepath.Join(m.ServersPath, "Unavailable_clone")); !os.IsNotExist(err) {
				t.Fatalf("unavailable adapter created destination files: %v", err)
			}
		})
	}
}

func TestPluginRestoreNewKeepsIdentityAndConfiguration(t *testing.T) {
	m, s := backupPluginFixture(t)
	archive, err := m.CreateBackup(context.Background(), s.ID, "", "user", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.RestoreBackup(filepath.Base(archive), "", "Restored", 0, "", ""); err != nil {
		t.Fatal(err)
	}
	servers, err := m.Store.ListServers()
	if err != nil || len(servers) != 2 {
		t.Fatalf("new record missing %v", err)
	}
	for _, srv := range servers {
		if srv.ID == s.ID {
			continue
		}
		if srv.PluginID != s.PluginID || srv.TypeID != s.TypeID || string(srv.Configuration) != string(s.Configuration) {
			t.Fatalf("generic association/config lost %+v", srv)
		}
	}
}
func TestPluginBackupHooksFailureBeforeRetentionAndCompensation(t *testing.T) {
	m, s := backupPluginFixture(t)
	original, err := m.CreateBackup(context.Background(), s.ID, "first", "user", nil)
	if err != nil {
		t.Fatal(err)
	}
	var after atomic.Int32
	m.Policy = func(context.Context, *domain.Server) (BackupSelection, error) {
		return BackupSelection{Before: func(context.Context) error { return errors.New("preparation failed") }, After: func(ctx context.Context) error {
			if ctx.Err() != nil {
				t.Fatal("cleanup used canceled context")
			}
			after.Add(1)
			return nil
		}}, nil
	}
	if _, err = m.CreateBackup(context.Background(), s.ID, "second", "user", nil); err == nil {
		t.Fatal("preparation failure ignored")
	}
	if after.Load() != 1 {
		t.Fatal("preparation compensation omitted")
	}
	if _, err = os.Stat(original); err != nil {
		t.Fatal("retention deleted old archive after failed hook")
	}
	m.Policy = func(context.Context, *domain.Server) (BackupSelection, error) {
		return BackupSelection{After: func(context.Context) error { return errors.New("resume failed") }}, nil
	}
	if _, err = m.CreateBackup(context.Background(), s.ID, "third", "user", nil); err == nil || !strings.Contains(err.Error(), "compensation") {
		t.Fatal("cleanup failure ignored")
	}
	archives, _ := m.Store.ListBackups(s.ID, "", "admin")
	if len(archives) != 1 {
		t.Fatalf("failed backup registered %d", len(archives))
	}
}

func TestCanceledBackupArchivePreservesPreviousBackupAndWorld(t *testing.T) {
	m, s := backupPluginFixture(t)
	previous, err := m.CreateBackup(context.Background(), s.ID, "previous", "user", nil)
	if err != nil {
		t.Fatal(err)
	}
	gameDir := filepath.Join(m.ServersPath, s.FolderName)
	for i := 0; i < 100; i++ {
		name := filepath.Join(gameDir, fmt.Sprintf("region-%03d.dat", i))
		if err := os.WriteFile(name, []byte(strings.Repeat("x", 4096)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	progress := make(chan domain.ProgressEvent)
	result := make(chan error, 1)
	progressDone := make(chan struct{})
	go func() {
		_, err := m.CreateBackup(ctx, s.ID, "canceled", "user", progress)
		close(progress)
		result <- err
	}()
	go func() {
		<-progress
		cancel()
		for range progress {
		}
		close(progressDone)
	}()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled archive result = %v", err)
	}
	<-progressDone
	if _, err := os.Stat(previous); err != nil {
		t.Fatalf("previous valid backup was removed: %v", err)
	}
	assertOriginalWorld(t, m, s)
	backups, err := m.Store.ListBackups(s.ID, "", "admin")
	if err != nil || len(backups) != 1 {
		t.Fatalf("canceled archive was registered: %d %v", len(backups), err)
	}
	entries, err := os.ReadDir(m.BackupsPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".temp") {
			t.Fatalf("partial archive remained after cancellation: %s", entry.Name())
		}
	}
}

func TestPluginScheduledActiveRunsOnlineAndStartingDefers(t *testing.T) {
	m, s := backupPluginFixture(t)
	m.OnlineBackupSettleDelay = 0
	old := time.Now().Add(-time.Hour)
	if err := m.Store.UpdateServerAutoBackupConfig(s.ID, true, 5, "minute", 1, &old); err != nil {
		t.Fatal(err)
	}
	// Transitional STARTING state should still defer auto-backup without advancing last-run.
	if err := m.Store.UpdateStatus(s.ID, "STARTING"); err != nil {
		t.Fatal(err)
	}
	m.runAutoBackupCycle(context.Background())
	time.Sleep(30 * time.Millisecond)
	record, err := m.Store.GetServerByID(s.ID)
	if err != nil || record.AutoBackupLastRunAt == nil || !record.AutoBackupLastRunAt.Equal(old) {
		t.Fatal("deferred scheduler advanced last-run while STARTING")
	}

	// RUNNING state now supports online manual backup.
	if err := m.Store.UpdateStatus(s.ID, "RUNNING"); err != nil {
		t.Fatal(err)
	}
	if _, err = m.CreateBackup(context.Background(), s.ID, "manual-online", "user", nil); err != nil {
		t.Fatalf("expected online backup to succeed while RUNNING, got: %v", err)
	}
}
func TestPluginStoppedLeaseAndSelectionValidation(t *testing.T) {
	m, s := backupPluginFixture(t)
	release, err := m.StoppedLease(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		unlock, e := m.StoppedLease(s.ID)
		if e == nil {
			unlock()
		}
		close(done)
	}()
	select {
	case <-done:
		release()
		t.Fatal("fallback lease failed to serialize")
	case <-time.After(30 * time.Millisecond):
	}
	release()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("fallback lease never released")
	}
	for _, p := range []string{"../world", "/absolute", "C:/file", "world\\secret", "["} {
		if ValidateSelection(BackupSelection{Includes: []string{p}}) == nil {
			t.Fatalf("unsafe selection accepted %s", p)
		}
	}
	if !(BackupSelection{Includes: []string{"world/**"}, Excludes: []string{"world/cache/**"}}).Contains("world/region/file") {
		t.Fatal("recursive selection broken")
	}
}
