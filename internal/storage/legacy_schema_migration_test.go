package storage

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type legacyServerSchema struct {
	ID                      string `gorm:"primaryKey"`
	Name                    string
	FolderName              string
	Version                 string
	Loader                  string
	Port                    int
	RAM                     int
	Status                  string
	CustomArgs              string
	JavaVersion             int `gorm:"not null;default:0"`
	CreatedAt               time.Time
	AutoBackupEnabled       bool   `gorm:"not null;default:false"`
	AutoBackupIntervalValue int    `gorm:"not null;default:24"`
	AutoBackupIntervalUnit  string `gorm:"not null;default:hour"`
	AutoBackupMaxBackups    int    `gorm:"not null;default:10"`
	AutoBackupLastRunAt     *time.Time
}

func (legacyServerSchema) TableName() string { return "servers" }

func hashMigrationFixtureDirectory(t *testing.T, path string) [32]byte {
	t.Helper()
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.New()
	for _, entry := range entries {
		if entry.IsDir() {
			t.Fatal("unexpected nested directory in migration fixture")
		}
		data, err := os.ReadFile(filepath.Join(path, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = hash.Write([]byte(entry.Name() + "\x00"))
		_, _ = hash.Write(data)
	}
	var result [32]byte
	copy(result[:], hash.Sum(nil))
	return result
}

func TestLegacyDatabaseMigrationTwicePreservesWorldAndAssociations(t *testing.T) {
	root := t.TempDir()
	database := filepath.Join(root, "legacy.sqlite")
	world := filepath.Join(root, "legacy-world")
	if err := os.MkdirAll(world, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(world, "level.dat"), []byte("unchanged legacy world bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	worldHash := hashMigrationFixtureDirectory(t, world)
	now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
	legacyDB, err := gorm.Open(sqlite.Open(database), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := legacyDB.AutoMigrate(&legacyServerSchema{}, &User{}, &Permission{}, &PublicLink{}, &Backup{}); err != nil {
		t.Fatal(err)
	}
	server := legacyServerSchema{ID: "legacy-id", Name: "Legacy World", FolderName: "legacy-world", Version: "1.21.1", Loader: "paper", Port: 25565, RAM: 4096, Status: "STOPPED", CustomArgs: "-Xmx4G", JavaVersion: 21, CreatedAt: now, AutoBackupEnabled: true, AutoBackupIntervalValue: 6, AutoBackupIntervalUnit: "hour", AutoBackupMaxBackups: 8}
	for _, value := range []any{&server, &User{ID: "user-1", Username: "owner", Password: "hash", Role: "user"}, &Permission{UserID: "user-1", ServerID: server.ID, CanViewConsole: true, CanControlPower: true}, &PublicLink{Token: "public-token", ServerID: server.ID, Action: "start"}, &Backup{ID: "backup-1", Name: "legacy.zip", FileName: "legacy.zip", ServerID: server.ID, Size: 123, CreatedBy: "user-1", CreatedAt: now}} {
		if err := legacyDB.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	connection, err := legacyDB.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}

	for pass := range 2 {
		store, err := NewGormStore(database)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.MigrateJavaAssociations(); err != nil {
			t.Fatal(err)
		}
		loaded, err := store.GetServerByID(server.ID)
		if err != nil || loaded == nil || loaded.PluginID != "minecraft-java" || loaded.TypeID != "minecraft-java" || loaded.ID != server.ID || loaded.FolderName != server.FolderName || loaded.Port != server.Port || loaded.AutoBackupMaxBackups != server.AutoBackupMaxBackups {
			_ = store.Close()
			t.Fatalf("legacy server fields changed during migration pass %d: %#v %v", pass+1, loaded, err)
		}
		var configuration map[string]any
		if err := json.Unmarshal(loaded.Configuration, &configuration); err != nil || configuration["loader"] != "paper" || configuration["port"] != float64(25565) || configuration["ram"] != float64(4096) || configuration["javaVersion"] != float64(21) || configuration["customArgs"] != "-Xmx4G" {
			_ = store.Close()
			t.Fatalf("legacy configuration not mapped on pass %d: %s %v", pass+1, loaded.Configuration, err)
		}
		permissions, err := store.GetPermissions("user-1")
		link, linkErr := store.GetPublicLink("public-token")
		backup, backupErr := store.GetBackupByName("legacy.zip")
		if err != nil || len(permissions) != 1 || !permissions[0].CanControlPower || linkErr != nil || link == nil || link.ServerID != server.ID || backupErr != nil || backup == nil || backup.ServerID != server.ID {
			_ = store.Close()
			t.Fatalf("server references changed on migration pass %d: permissions=%#v link=%#v backup=%#v errors=%v/%v/%v", pass+1, permissions, link, backup, err, linkErr, backupErr)
		}
		servers, listErr := store.ListServers()
		if listErr != nil || len(servers) != 1 {
			_ = store.Close()
			t.Fatalf("migration duplicated legacy server: %#v %v", servers, listErr)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if worldAfter := hashMigrationFixtureDirectory(t, world); worldAfter != worldHash {
		t.Fatalf("legacy world folder hash changed during database migrations: %x != %x", worldAfter, worldHash)
	}
}
