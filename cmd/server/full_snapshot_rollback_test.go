package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/storage"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type rollbackLegacyServer struct {
	ID          string `gorm:"primaryKey"`
	Name        string
	FolderName  string
	Version     string
	Loader      string
	Port        int
	RAM         int
	Status      string
	CustomArgs  string
	JavaVersion int
	CreatedAt   time.Time
}

func (rollbackLegacyServer) TableName() string { return "servers" }

func TestFullApplicationSnapshotRestoresPreMigrationDatabaseAndDataRoots(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "application")
	snapshot := filepath.Join(parent, "snapshot")
	database := filepath.Join(root, "naviserver.db")
	servers := filepath.Join(root, "servers")
	paths := map[string]string{
		"config/config.json":             `{"database_path":"` + database + `","servers_path":"` + servers + `"}`,
		"config/.naviserver_secret":      "jwt-secret-fixture",
		"config/.naviserver_cli_token":   "cli-token-fixture",
		"plugins/inventory.fixture":      "plugin inventory fixture",
		"plugins/minecraft-java/plugin":  "packaged plugin fixture",
		"recipes/fixture.json":           `{"id":"fixture","version":1}`,
		"servers/legacy/world/level.dat": "legacy world bytes",
		"servers/legacy/server.jar":      "runtime jar fixture",
		"backups/legacy.zip":             "required backup fixture",
		"runtimes/java-21/bin/java":      "runtime cache fixture",
	}
	for rel, value := range paths {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}

	legacyDB, err := gorm.Open(sqlite.Open(database), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := legacyDB.AutoMigrate(&rollbackLegacyServer{}); err != nil {
		t.Fatal(err)
	}
	if err := legacyDB.Create(&rollbackLegacyServer{ID: "legacy", Name: "Original", FolderName: "legacy", Version: "1.21.1", Loader: "paper", Port: 25565, RAM: 2048, Status: "STOPPED", JavaVersion: 21, CreatedAt: time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	legacyConn, err := legacyDB.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := legacyConn.Close(); err != nil {
		t.Fatal(err)
	}

	before := rollbackFixtureDigest(t, root)
	if err := os.CopyFS(snapshot, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewGormStore(database)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MigrateJavaAssociations(); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveServer(&domain.Server{ID: "post-upgrade", Name: "New row", FolderName: "new", Status: "STOPPED"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	for rel := range paths {
		path := filepath.Join(root, rel)
		if err := os.WriteFile(path, []byte("upgraded: "+rel), 0600); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(root, os.DirFS(snapshot)); err != nil {
		t.Fatal(err)
	}
	if got := rollbackFixtureDigest(t, root); got != before {
		t.Fatalf("full snapshot restore digest mismatch: got %x, want %x", got, before)
	}

	priorDB, err := gorm.Open(sqlite.Open(database), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	priorConn, err := priorDB.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = priorConn.Close() })
	var restored rollbackLegacyServer
	if err := priorDB.First(&restored, "id = ?", "legacy").Error; err != nil {
		t.Fatal(err)
	}
	if restored.Name != "Original" || restored.FolderName != "legacy" || restored.Version != "1.21.1" {
		t.Fatalf("prior-schema record changed after full restore: %+v", restored)
	}
}

func rollbackFixtureDigest(t *testing.T, root string) [32]byte {
	t.Helper()
	hash := sha256.New()
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(hash, "%s\x00", rel)
		_, _ = hash.Write(data)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	return digest
}
