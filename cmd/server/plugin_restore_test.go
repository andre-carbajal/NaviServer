package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/backup"
	"naviserver/internal/domain"
	bedrock "naviserver/internal/gameplugins/bedrock"
	java "naviserver/internal/gameplugins/java"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func restorePlatformFixture(t *testing.T) (*server.Manager, *backup.Manager, *storage.GormStore) {
	t.Helper()
	root, m, s, b, store := startupFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	pm, e := configurePlugins(ctx, root, m, s, b, store)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { closeStartupPlatform(pm) })
	for _, manifest := range []sdk.Manifest{java.Manifest(), bedrock.Manifest()} {
		if _, e = pm.Get(manifest.ID); e == nil {
			continue
		}
		dir := t.TempDir()
		build := exec.Command("go", "build", "-o", filepath.Join(dir, manifest.EntryPoint), "../plugins/"+manifest.ID)
		if output, e := build.CombinedOutput(); e != nil {
			t.Fatalf("build actual adapter %s: %v %s", manifest.ID, e, output)
		}
		writeBuiltinIconAssets(t, manifest.ID, dir)
		if e = pm.RegisterBuiltin(manifest, dir); e != nil {
			t.Fatal(e)
		}
	}
	return m, b, store
}
func writeRestoreFixture(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, rel)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(content), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func createRestoreRecord(t *testing.T, m *server.Manager, record *domain.Server, files map[string]string) {
	t.Helper()
	record.CreatedAt = time.Now()
	record.Status = "STOPPED"
	if e := m.Store.SaveServer(record); e != nil {
		t.Fatal(e)
	}
	writeRestoreFixture(t, filepath.Join(m.ServersPath, record.FolderName), files)
}
func archiveEntries(t *testing.T, path string) map[string]bool {
	t.Helper()
	z, e := zip.OpenReader(path)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	entries := map[string]bool{}
	for _, f := range z.File {
		entries[f.Name] = true
	}
	return entries
}
func assertRestoreFile(t *testing.T, path, want string) {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil || string(b) != want {
		t.Fatalf("%s: %s %v, want %s", path, b, e, want)
	}
}
func TestActualJavaAdapterCommonBackupAndRestoreExistingAndNew(t *testing.T) {
	m, b, store := restorePlatformFixture(t)
	source := &domain.Server{ID: "java-source", Name: "Java source", FolderName: "Java_source", PluginID: java.ID, TypeID: java.ID, Version: "1.21.1", Loader: "vanilla", JavaVersion: 21, RAM: 3072, Port: 25565, CustomArgs: "-Xfoo", Configuration: json.RawMessage(`{"loader":"vanilla","version":"1.21.1","ram":3072,"javaVersion":21,"port":25565,"customArgs":"-Xfoo","buildVersion":"archived"}`)}
	createRestoreRecord(t, m, source, map[string]string{"server.jar": "archived jar", "libraries/provider/runtime.bin": "archived library", "server.properties": "server-port=25565\nmotd=Archived\nunknown=keep\n", "world/level.dat": "archived world", "eula.txt": "eula=true\n"})
	path, e := b.CreateBackup(context.Background(), source.ID, "java-policy", "fixture", nil)
	if e != nil {
		t.Fatal(e)
	}
	entries := archiveEntries(t, path)
	for _, rel := range []string{"server.jar", "libraries/provider/runtime.bin", "world/level.dat"} {
		if !entries[rel] {
			t.Fatalf("actual Java policy omitted %s: %v", rel, entries)
		}
	}
	target := &domain.Server{ID: "java-target", Name: "Destination", FolderName: "Java_target", PluginID: java.ID, TypeID: java.ID, Version: "1.21.2", Loader: "vanilla", JavaVersion: 21, RAM: 8192, Port: 25570, CustomArgs: "-Xbar", Configuration: json.RawMessage(`{"loader":"vanilla","version":"1.21.2","ram":8192,"javaVersion":21,"port":25570}`)}
	createRestoreRecord(t, m, target, map[string]string{"server.jar": "current jar", "server.properties": "server-port=25570\n", "world/level.dat": "current world"})
	if e = b.RestoreBackup(filepath.Base(path), target.ID, "", 0, "", ""); e != nil {
		t.Fatal(e)
	}
	updated, e := store.GetServerByID(target.ID)
	if e != nil {
		t.Fatal(e)
	}
	var cfg map[string]any
	json.Unmarshal(updated.Configuration, &cfg)
	if updated.Version != "1.21.1" || updated.RAM != 3072 || updated.Port != 25570 || updated.CustomArgs != "-Xfoo" || cfg["port"] != float64(25570) || cfg["buildVersion"] != "archived" {
		t.Fatalf("%+v %v", updated, cfg)
	}
	dir := filepath.Join(m.ServersPath, target.FolderName)
	assertRestoreFile(t, filepath.Join(dir, "server.jar"), "archived jar")
	assertRestoreFile(t, filepath.Join(dir, "libraries/provider/runtime.bin"), "archived library")
	props, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(props), "server-port=25570") || !strings.Contains(string(props), "unknown=keep") {
		t.Fatal(string(props))
	}
	if e = b.RestoreBackup(filepath.Base(path), "", "Java clone", 0, "", ""); e != nil {
		t.Fatal(e)
	}
	records, _ := store.ListServers()
	var clone *domain.Server
	for i := range records {
		if records[i].Name == "Java clone" {
			clone = &records[i]
		}
	}
	if clone == nil || clone.Port == source.Port {
		t.Fatal("clone missing/new port not allocated")
	}
	json.Unmarshal(clone.Configuration, &cfg)
	if cfg["port"] != float64(clone.Port) {
		t.Fatalf("clone configuration stale %v vs%d", cfg, clone.Port)
	}
	assertRestoreFile(t, filepath.Join(m.ServersPath, clone.FolderName, "server.jar"), "archived jar")
}
func bedrockRestoreSource(t *testing.T, m *server.Manager) *domain.Server {
	t.Helper()
	record := &domain.Server{ID: "bedrock-source", Name: "Native source", FolderName: "Native_source", PluginID: bedrock.ID, TypeID: bedrock.ID, Version: "1.26.52.3", Port: 19142, Configuration: json.RawMessage(`{"transport":"nethernet","server-port":19142,"server-udp-ports":"19143","max-players":1,"level-name":"Fixture"}`)}
	createRestoreRecord(t, m, record, map[string]string{"bedrock_server": "unchanged native runtime fixture", "bedrock_server_how_to.html": "<b>nethernet</b> (default)", "server.properties": "transport=nethernet\nserver-port=19142\nserver-udp-ports=19143\nlevel-name=Fixture\nmax-players=1\nunknown=keep\n", "allowlist.json": "[]", "permissions.json": "[]", "behavior_packs/shared/manifest.json": "shared behavior pack", "resource_packs/shared/manifest.json": "shared resource pack", "worlds/Fixture/level.dat": "archived native world", "worlds/Fixture/behavior_packs/world/manifest.json": "world behavior pack", "ignored.log": "not game state"})
	return record
}
func TestActualBedrockAdapterDataOnlyRestoreExistingAndNewRuntimeReuse(t *testing.T) {
	m, b, store := restorePlatformFixture(t)
	source := bedrockRestoreSource(t, m)
	if e := store.UpdateStatus(source.ID, "RUNNING"); e != nil {
		t.Fatal(e)
	}
	if _, e := b.CreateBackup(context.Background(), source.ID, "native-active", "fixture", nil); e == nil || !strings.Contains(e.Error(), "STOPPED") {
		t.Fatalf("Bedrock backup accepted a running server: %v", e)
	}
	if e := store.UpdateStatus(source.ID, "STOPPED"); e != nil {
		t.Fatal(e)
	}
	path, e := b.CreateBackup(context.Background(), source.ID, "native-policy", "fixture", nil)
	if e != nil {
		t.Fatal(e)
	}
	entries := archiveEntries(t, path)
	for _, rel := range []string{"server.properties", "allowlist.json", "permissions.json", "behavior_packs/shared/manifest.json", "resource_packs/shared/manifest.json", "worlds/Fixture/level.dat", "worlds/Fixture/behavior_packs/world/manifest.json"} {
		if !entries[rel] {
			t.Fatalf("Bedrock policy omitted %s: %v", rel, entries)
		}
	}
	for _, rel := range []string{"bedrock_server", "bedrock_server_how_to.html", "ignored.log"} {
		if entries[rel] {
			t.Fatalf("Bedrock policy archived non-user data %s: %v", rel, entries)
		}
	}
	target := &domain.Server{ID: "bedrock-target", Name: "Native destination", FolderName: "Native_target", PluginID: bedrock.ID, TypeID: bedrock.ID, Version: "1.26.52.3", Port: 19152, Configuration: json.RawMessage(`{"transport":"nethernet","server-port":19152,"server-udp-ports":"19153","server-ip":"127.0.0.1","max-players":1,"level-name":"Other"}`)}
	createRestoreRecord(t, m, target, map[string]string{"bedrock_server": "target runtime preserved", "server.properties": "transport=nethernet\nserver-port=19152\nserver-udp-ports=19153\nlevel-name=Other\n", "worlds/Other/level.dat": "target current world"})
	if e = b.RestoreBackup(filepath.Base(path), target.ID, "", 0, "", ""); e != nil {
		t.Fatal(e)
	}
	updated, _ := store.GetServerByID(target.ID)
	var cfg map[string]any
	json.Unmarshal(updated.Configuration, &cfg)
	if cfg["server-port"] != float64(19152) || cfg["server-udp-ports"] != "19153" || cfg["level-name"] != "Fixture" || updated.Version != "1.26.52.3" {
		t.Fatal(cfg)
	}
	assertRestoreFile(t, filepath.Join(m.ServersPath, target.FolderName, "bedrock_server"), "target runtime preserved")
	assertRestoreFile(t, filepath.Join(m.ServersPath, target.FolderName, "worlds/Fixture/level.dat"), "archived native world")
	assertRestoreFile(t, filepath.Join(m.ServersPath, target.FolderName, "allowlist.json"), "[]")
	assertRestoreFile(t, filepath.Join(m.ServersPath, target.FolderName, "behavior_packs/shared/manifest.json"), "shared behavior pack")
	assertRestoreFile(t, filepath.Join(m.ServersPath, target.FolderName, "resource_packs/shared/manifest.json"), "shared resource pack")
	if e = b.RestoreBackup(filepath.Base(path), "", "Native clone", 0, "", ""); e != nil {
		t.Fatal(e)
	}
	records, _ := store.ListServers()
	var clone *domain.Server
	for i := range records {
		if records[i].Name == "Native clone" {
			clone = &records[i]
		}
	}
	if clone == nil {
		t.Fatal("native clone missing")
	}
	assertRestoreFile(t, filepath.Join(m.ServersPath, clone.FolderName, "worlds/Fixture/level.dat"), "archived native world")
	assertRestoreFile(t, filepath.Join(m.ServersPath, clone.FolderName, "permissions.json"), "[]")
	assertRestoreFile(t, filepath.Join(m.ServersPath, clone.FolderName, "worlds/Fixture/behavior_packs/world/manifest.json"), "world behavior pack")
	runtimeData, e := os.ReadFile(filepath.Join(m.ServersPath, clone.FolderName, "bedrock_server"))
	if e != nil || (string(runtimeData) != "unchanged native runtime fixture" && string(runtimeData) != "target runtime preserved") {
		t.Fatalf("runtime reuse failed: %s %v", runtimeData, e)
	}
	assertRestoreFile(t, filepath.Join(m.ServersPath, source.FolderName, "bedrock_server"), "unchanged native runtime fixture")
}
func TestPartialNativeArchiveWithoutCompatibleRuntimeFailsBeforePublish(t *testing.T) {
	m, b, store := restorePlatformFixture(t)
	source := bedrockRestoreSource(t, m)
	path, e := b.CreateBackup(context.Background(), source.ID, "native-no-runtime", "fixture", nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.UpdateServerVersion(source.ID, "1.26.53.0"); e != nil {
		t.Fatal(e)
	}
	before, _ := store.ListServers()
	e = b.RestoreBackup(filepath.Base(path), "", "Must not publish", 0, "", "")
	if e == nil || !strings.Contains(e.Error(), "compatible runtime") {
		t.Fatalf("unexpected result %v", e)
	}
	after, _ := store.ListServers()
	if len(before) != len(after) {
		t.Fatal("failed restore created record")
	}
	unchanged, err := store.GetServerByID(source.ID)
	if err != nil || unchanged.Version != "1.26.53.0" {
		t.Fatalf("source metadata changed: %+v %v", unchanged, err)
	}
	if _, e = os.Stat(filepath.Join(m.ServersPath, "Must_not_publish")); !os.IsNotExist(e) {
		t.Fatal("failed restore published directory")
	}
	assertRestoreFile(t, filepath.Join(m.ServersPath, source.FolderName, "bedrock_server"), "unchanged native runtime fixture")
	assertRestoreFile(t, filepath.Join(m.ServersPath, source.FolderName, "worlds/Fixture/level.dat"), "archived native world")
}

func TestLegacyJavaRestorePreservesTargetMetadataAndRequiresExplicitNewVersion(t *testing.T) {
	m, b, store := restorePlatformFixture(t)
	archive := filepath.Join(b.BackupsPath, "legacy.zip")
	if err := os.MkdirAll(b.BackupsPath, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, content := range map[string]string{"server.jar": "legacy jar", "server.properties": "server-port=25565\nunknown=retained\n", "world/level.dat": "legacy world"} {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(content)); e != nil {
			t.Fatal(e)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	target := &domain.Server{ID: "legacy-target", Name: "Legacy target", FolderName: "Legacy_target", PluginID: java.ID, TypeID: java.ID, Version: "1.21.1", Loader: "vanilla", RAM: 4096, JavaVersion: 21, Port: 25570, CustomArgs: "-Xkeep", Configuration: json.RawMessage(`{"loader":"vanilla","version":"1.21.1","ram":4096,"javaVersion":21,"port":25570,"customArgs":"-Xkeep","buildVersion":"retained"}`)}
	createRestoreRecord(t, m, target, map[string]string{"server.jar": "old jar"})
	if err = b.RestoreBackup("legacy.zip", target.ID, "", 0, "", ""); err != nil {
		t.Fatal(err)
	}
	restored, err := store.GetServerByID(target.ID)
	if err != nil || restored.Version != "1.21.1" || restored.Loader != "vanilla" || restored.RAM != 4096 || restored.JavaVersion != 21 || restored.CustomArgs != "-Xkeep" || restored.Port != 25570 {
		t.Fatalf("legacy metadata lost: %+v %v", restored, err)
	}
	var cfg map[string]any
	_ = json.Unmarshal(restored.Configuration, &cfg)
	if cfg["buildVersion"] != "retained" || cfg["version"] != "1.21.1" || cfg["port"] != float64(25570) {
		t.Fatalf("configuration lost: %v", cfg)
	}
	before, _ := store.ListServers()
	err = b.RestoreBackup("legacy.zip", "", "Missing provenance", 4096, "vanilla", "")
	if err == nil || !strings.Contains(err.Error(), "supply destination version") {
		t.Fatalf("missing version accepted: %v", err)
	}
	after, _ := store.ListServers()
	if len(before) != len(after) {
		t.Fatal("failed legacy restore published record")
	}
	if err = b.RestoreBackup("legacy.zip", "", "Explicit legacy clone", 2048, "vanilla", "1.21.1"); err != nil {
		t.Fatal(err)
	}
	records, _ := store.ListServers()
	for _, record := range records {
		if record.Name == "Explicit legacy clone" {
			if record.Version != "1.21.1" || record.RAM != 2048 || record.Loader != "vanilla" {
				t.Fatalf("explicit metadata lost: %+v", record)
			}
			return
		}
	}
	t.Fatal("explicit clone missing")
}
