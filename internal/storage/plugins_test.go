package storage

import (
	"encoding/json"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestJavaMigrationRepeatedPreservesDataAndAssociations(t *testing.T) {
	dir := t.TempDir()
	store, err := NewGormStore(filepath.Join(dir, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	world := filepath.Join(dir, "unchanged-folder")
	if err = os.MkdirAll(world, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(world, "world.dat"), []byte("existing-world"), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	original := &domain.Server{ID: "legacy", Name: "Display spaces", FolderName: "unchanged-folder", Version: "1.21.1", Loader: "fabric", JavaVersion: 21, RAM: 2048, Port: 25577, CustomArgs: "-Dexample=original", Status: "STOPPED", CreatedAt: now, AutoBackupEnabled: true, AutoBackupIntervalValue: 2, AutoBackupIntervalUnit: "hour", AutoBackupMaxBackups: 7, AutoBackupLastRunAt: &now}
	if err = store.SaveServer(original); err != nil {
		t.Fatal(err)
	}
	assigned := &domain.Server{ID: "assigned", Name: "Other", FolderName: "other-folder", PluginID: "third-party", TypeID: "other-game", Configuration: json.RawMessage(`{"secret":"preserved"}`), Status: "STOPPED", CreatedAt: now}
	if err = store.SaveServer(assigned); err != nil {
		t.Fatal(err)
	}
	if err = store.CreatePublicLink(&domain.PublicLink{Token: "unchanged-token", ServerID: original.ID, Action: "start"}); err != nil {
		t.Fatal(err)
	}
	if err = store.CreateUser(&domain.User{ID: "user", Username: "user", Password: "hash", Role: "user"}); err != nil {
		t.Fatal(err)
	}
	if err = store.SetPermissions([]domain.Permission{{UserID: "user", ServerID: original.ID, CanViewConsole: true, CanControlPower: true}}); err != nil {
		t.Fatal(err)
	}
	if err = store.SaveBackup(&domain.Backup{ID: "backup", Name: "backup.zip", FileName: "backup.zip", ServerID: original.ID, CreatedBy: "user", CreatedAt: now, Size: 42}); err != nil {
		t.Fatal(err)
	}
	if err = store.MigrateJavaAssociations(); err != nil {
		t.Fatal(err)
	}
	migrated, err := store.GetServerByID(original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if migrated.PluginID != "minecraft-java" || migrated.TypeID != "minecraft-java" {
		t.Fatal("missing Java association")
	}
	var config map[string]any
	if err = json.Unmarshal(migrated.Configuration, &config); err != nil {
		t.Fatal(err)
	}
	if config["loader"] != "fabric" || config["javaVersion"] != float64(21) || config["customArgs"] != original.CustomArgs || config["port"] != float64(original.Port) {
		t.Fatalf("migration lost settings: %v", config)
	}
	for i := 0; i < 3; i++ {
		if err = store.MigrateJavaAssociations(); err != nil {
			t.Fatal(err)
		}
	}
	again, err := store.GetServerByID(original.ID)
	if err != nil || !reflect.DeepEqual(migrated, again) {
		t.Fatalf("non-idempotent migration: %v", err)
	}
	if migrated.FolderName != original.FolderName || migrated.Name != original.Name || migrated.RAM != original.RAM || !migrated.CreatedAt.Equal(original.CreatedAt) || migrated.AutoBackupMaxBackups != 7 || !migrated.AutoBackupEnabled || migrated.AutoBackupIntervalValue != 2 || migrated.AutoBackupIntervalUnit != "hour" || migrated.AutoBackupLastRunAt == nil || !migrated.AutoBackupLastRunAt.Equal(now) {
		t.Fatalf("generic metadata changed: %+v", migrated)
	}
	other, _ := store.GetServerByID(assigned.ID)
	if other.PluginID != assigned.PluginID || string(other.Configuration) != string(assigned.Configuration) {
		t.Fatal("overwrote established association")
	}
	link, _ := store.GetPublicLink("unchanged-token")
	perms, _ := store.GetPermissions("user")
	backup, _ := store.GetBackupByName("backup.zip")
	if link == nil || link.ServerID != original.ID || len(perms) != 1 || !perms[0].CanControlPower || backup == nil || backup.ID != "backup" || backup.ServerID != original.ID {
		t.Fatal("references not preserved")
	}
	b, err := os.ReadFile(filepath.Join(world, "world.dat"))
	if err != nil || string(b) != "existing-world" {
		t.Fatal("game files changed")
	}
	servers, err := store.ListServers()
	if err != nil || len(servers) != 2 {
		t.Fatalf("records duplicated: %v", err)
	}
}
func TestJavaAssociationMigrationRollsBackInterruptedBatchAndCanResume(t *testing.T) {
	store, err := NewGormStore(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, id := range []string{"legacy-a", "legacy-b"} {
		if err = store.SaveServer(&domain.Server{ID: id, Name: id, FolderName: id, Loader: "paper", Version: "1.21.1", Port: 25565, RAM: 2048, JavaVersion: 21, Status: "STOPPED"}); err != nil {
			t.Fatal(err)
		}
	}
	const trigger = "fail_java_association_migration"
	if err = store.db.Exec(`CREATE TRIGGER fail_java_association_migration BEFORE UPDATE OF plugin_id ON servers WHEN NEW.id = 'legacy-b' AND NEW.plugin_id = 'minecraft-java' BEGIN SELECT RAISE(ABORT, 'injected migration interruption'); END`).Error; err != nil {
		t.Fatal(err)
	}
	if err = store.MigrateJavaAssociations(); err == nil {
		t.Fatal("injected mid-batch failure did not interrupt migration")
	}
	for _, id := range []string{"legacy-a", "legacy-b"} {
		migrated, loadErr := store.GetServerByID(id)
		if loadErr != nil || migrated == nil || migrated.PluginID != "" || migrated.TypeID != "" || len(migrated.Configuration) != 0 {
			t.Fatalf("failed batch left a partial migration for %s: %#v %v", id, migrated, loadErr)
		}
	}
	if err = store.db.Exec("DROP TRIGGER " + trigger).Error; err != nil {
		t.Fatal(err)
	}
	for pass := 0; pass < 2; pass++ {
		if err = store.MigrateJavaAssociations(); err != nil {
			t.Fatalf("resume/repeat migration pass %d: %v", pass+1, err)
		}
	}
	for _, id := range []string{"legacy-a", "legacy-b"} {
		migrated, loadErr := store.GetServerByID(id)
		if loadErr != nil || migrated == nil || migrated.PluginID != "minecraft-java" || migrated.TypeID != "minecraft-java" {
			t.Fatalf("resumed migration did not assign Java identity for %s: %#v %v", id, migrated, loadErr)
		}
	}
}
func TestPluginConfigurationPersistsAndInvalidJSONRejected(t *testing.T) {
	s, err := NewGormStore(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.SaveServer(&domain.Server{ID: "s", Name: "S", PluginID: "external", TypeID: "game", Status: "STOPPED", Configuration: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if err = s.UpdatePluginConfiguration("s", json.RawMessage(`{"port":19132}`)); err != nil {
		t.Fatal(err)
	}
	if err = s.UpdatePluginConfiguration("s", json.RawMessage(`{`)); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	v, err := s.GetServerByID("s")
	if err != nil || string(v.Configuration) != `{"port":19132}` {
		t.Fatalf("configuration lost: %+v %v", v, err)
	}
	records, err := s.ServersForPlugin("external")
	if err != nil || len(records) != 1 || records[0].ID != "s" {
		t.Fatal("plugin query failed")
	}
}

func TestPluginServerConfigurationAndProtocolEndpointsPersist(t *testing.T) {
	s, err := NewGormStore(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	wantEndpoints := []sdk.Endpoint{
		{Name: "signaling", Protocol: "tcp", Host: "192.0.2.10", Port: 19132},
		{Name: "gameplay", Protocol: "udp", Host: "192.0.2.10", Port: 19143, PortEnd: 19152},
	}
	wantConfiguration := json.RawMessage(`{"transport":"nethernet","server-udp-ports":"19143-19152"}`)
	if err = s.SaveServer(&domain.Server{
		ID: "bedrock", Name: "Bedrock", PluginID: "minecraft-bedrock", TypeID: "minecraft-bedrock",
		Configuration: wantConfiguration, Endpoints: wantEndpoints, Status: "STOPPED",
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetServerByID("bedrock")
	if err != nil || got == nil {
		t.Fatalf("load plugin server: %#v %v", got, err)
	}
	if got.PluginID != "minecraft-bedrock" || got.TypeID != "minecraft-bedrock" || string(got.Configuration) != string(wantConfiguration) || !reflect.DeepEqual(got.Endpoints, wantEndpoints) {
		t.Fatalf("plugin contract did not round-trip: %#v", got)
	}
}

func TestServerEndpointRefreshPreservesPrimaryScalarAndBackfillsLegacyRows(t *testing.T) {
	s, err := NewGormStore(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	assigned := []sdk.Endpoint{
		{Name: "gameplay", Protocol: "udp", Port: 19143},
		{Name: "signaling", Protocol: "tcp", Port: 19132},
	}
	if err = s.SaveServer(&domain.Server{ID: "allocated", Name: "Allocated", Port: 19132, Endpoints: assigned, Status: "STOPPED"}); err != nil {
		t.Fatal(err)
	}
	if err = s.UpdateServerEndpoints("allocated", assigned); err != nil {
		t.Fatal(err)
	}
	allocated, err := s.GetServerByID("allocated")
	if err != nil || allocated == nil || allocated.Port != 19132 {
		t.Fatalf("primary scalar was replaced by the first endpoint: %+v %v", allocated, err)
	}
	if err = s.SaveServer(&domain.Server{ID: "legacy", Name: "Legacy", Status: "STOPPED"}); err != nil {
		t.Fatal(err)
	}
	if err = s.UpdateServerEndpoints("legacy", []sdk.Endpoint{{Name: "game", Protocol: "tcp", Port: 19150}}); err != nil {
		t.Fatal(err)
	}
	legacy, err := s.GetServerByID("legacy")
	if err != nil || legacy == nil || legacy.Port != 19150 {
		t.Fatalf("legacy scalar was not backfilled from its first endpoint: %+v %v", legacy, err)
	}
}
