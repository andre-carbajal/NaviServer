package main

import (
	"context"
	"encoding/json"
	"errors"
	"naviserver/internal/backup"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/runner"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"naviserver/internal/ws"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

func startupFixture(t *testing.T) (string, *server.Manager, *runner.Supervisor, *backup.Manager, *storage.GormStore) {
	t.Helper()
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	manager := server.NewManager(filepath.Join(root, "servers"), store, nil)
	supervisor := runner.NewSupervisor(store, nil, ws.NewHubManager(10), manager.ServersPath)
	backups := backup.NewManager(manager.ServersPath, filepath.Join(root, "backups"), store)
	return root, manager, supervisor, backups, store
}
func closeStartupPlatform(platform *plugins.Manager) {
	for _, record := range platform.List() {
		host, err := platform.Get(record.Manifest.ID)
		if err == nil {
			_ = host.Close()
		}
	}
}

const (
	testJavaPluginID    = "minecraft-java"
	testBedrockPluginID = "minecraft-bedrock"
)

var testStubIconPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
	0x42, 0x60, 0x82,
}

func testPluginEntryPoint(id string) string {
	if runtime.GOOS == "windows" {
		return id + ".exe"
	}
	return id
}

func testJavaManifest() sdk.Manifest {
	return sdk.Manifest{
		SchemaVersion:   sdk.SchemaVersion,
		ProtocolMajor:   sdk.ProtocolMajor,
		ID:              testJavaPluginID,
		Name:            "Minecraft Java",
		Version:         "1.0.0-test",
		NaviServerRange: ">=0.0.0",
		EntryPoint:      testPluginEntryPoint(testJavaPluginID),
		Icon:            "assets/icon.png",
		Platforms:       []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		Types: []sdk.ServerType{{
			ID:           testJavaPluginID,
			Name:         "Minecraft Java",
			Capabilities: sdk.Capabilities{Console: true, Files: true, Backups: true},
			Configuration: sdk.Schema{
				Type: "object",
				Properties: map[string]sdk.Schema{
					"loader":       {Type: "string"},
					"version":      {Type: "string"},
					"ram":          {Type: "integer"},
					"javaVersion":  {Type: "integer"},
					"port":         {Type: "integer"},
					"customArgs":   {Type: "string"},
					"buildVersion": {Type: "string"},
				},
			},
		}},
	}
}

func testBedrockManifest() sdk.Manifest {
	return sdk.Manifest{
		SchemaVersion:   sdk.SchemaVersion,
		ProtocolMajor:   sdk.ProtocolMajor,
		ID:              testBedrockPluginID,
		Name:            "Minecraft Bedrock",
		Version:         "1.0.0-test",
		NaviServerRange: ">=0.0.0",
		EntryPoint:      testPluginEntryPoint(testBedrockPluginID),
		Icon:            "assets/icon.png",
		Platforms:       []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		Types: []sdk.ServerType{{
			ID:           testBedrockPluginID,
			Name:         "Minecraft Bedrock",
			Capabilities: sdk.Capabilities{Console: true, Files: true, Backups: true},
			Configuration: sdk.Schema{
				Type: "object",
				Properties: map[string]sdk.Schema{
					"transport":        {Type: "string"},
					"server-port":      {Type: "integer"},
					"server-udp-ports": {Type: "string"},
					"server-ip":        {Type: "string"},
					"max-players":      {Type: "integer"},
					"level-name":       {Type: "string"},
				},
			},
		}},
	}
}

func writeStubPluginPackage(t *testing.T, manifest sdk.Manifest, directory string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(directory, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "assets", "icon.png"), testStubIconPNG, 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "manifest.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(directory, manifest.EntryPoint), "./testdata/stub-plugin")
	if output, buildErr := build.CombinedOutput(); buildErr != nil {
		t.Fatalf("build stub %s adapter: %v %s", manifest.ID, buildErr, output)
	}
}

func TestPluginStartupDefaultPackageHandshakeAndRemovalPersistence(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	builtins := []sdk.Manifest{testJavaManifest(), testBedrockManifest()}
	for _, manifest := range builtins {
		packageDir := filepath.Join(filepath.Dir(executable), "plugins", manifest.ID)
		if _, err = os.Stat(packageDir); !os.IsNotExist(err) {
			t.Skip("do not modify an existing executable-adjacent package")
		}
		if err = os.MkdirAll(packageDir, 0700); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(packageDir) })
		writeStubPluginPackage(t, manifest, packageDir)
	}
	root, manager, supervisor, backups, store := startupFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	platform, err := configurePlugins(ctx, root, manager, supervisor, backups, store)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		_ = supervisor.Shutdown(shutdownCtx)
		closeStartupPlatform(platform)
	}()
	records := platform.List()
	if len(records) != 1 || records[0].Manifest.ID != testJavaPluginID || platform.Snapshot == nil || manager.Plugins != platform || supervisor.Plugins != platform {
		t.Fatalf("expected only seeded Java plugin to be installed by default, got %+v", records)
	}
	host, hostErr := platform.Get(testJavaPluginID)
	if hostErr != nil {
		t.Fatal(hostErr)
	}
	if sdk.SupportsPlatform(host.Manifest, runtime.GOOS, runtime.GOARCH) {
		var manifest any
		if hostErr = host.Call(context.Background(), "handshake", nil, &manifest); hostErr != nil {
			t.Fatalf("default %s adapter handshake failed: %v", testJavaPluginID, hostErr)
		}
	}
	foundBedrockInCatalog := false
	for _, entry := range platform.OfficialCatalog() {
		if entry.ID == testBedrockPluginID {
			foundBedrockInCatalog = true
			if entry.Installed {
				t.Fatalf("expected %s to remain uninstalled by default in official catalog", testBedrockPluginID)
			}
		}
	}
	if !foundBedrockInCatalog {
		t.Fatalf("expected %s to appear in official catalog", testBedrockPluginID)
	}
	assertJavaAdapterLaunchUsesCoreSupervisor(t, root, supervisor, store)
	for _, status := range []string{"STOPPED", "RUNNING"} {
		id := "associated-" + status
		if err = store.SaveServer(&domain.Server{ID: id, Name: id, FolderName: id, PluginID: testJavaPluginID, TypeID: testJavaPluginID, Status: status, CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if err = platform.Remove(testJavaPluginID); err == nil {
		t.Fatal("removed Java package with associated server records")
	}
	for _, status := range []string{"STOPPED", "RUNNING"} {
		if err = store.DeleteServer("associated-" + status); err != nil {
			t.Fatal(err)
		}
	}
	if err = platform.Remove(testJavaPluginID); !errors.Is(err, plugins.ErrRequiredPlugin) {
		t.Fatalf("default Java plugin removal must be rejected as required, got %v", err)
	}
	cancel()
	nextCtx := t.Context()
	restarted, err := configurePlugins(nextCtx, root, manager, supervisor, backups, store)
	if err != nil {
		t.Fatal(err)
	}
	defer closeStartupPlatform(restarted)
	records = restarted.List()
	if len(records) != 1 || records[0].Manifest.ID != testJavaPluginID {
		t.Fatalf("ordinary startup lost the default plugin: %+v", records)
	}
	if !records[0].Required {
		t.Fatal("the default Java plugin should be reported as required")
	}
	if records[0].Source != "https://github.com/andre-carbajal/plugin-minecraft-java" {
		t.Fatalf("expected seeded plugin to record official repository source, got %+v", records)
	}
	payload, err := store.LoadPluginInventory()
	if err != nil || len(payload) == 0 {
		t.Fatal("production inventory not bound to SQLite")
	}
}

func assertJavaAdapterLaunchUsesCoreSupervisor(t *testing.T, root string, supervisor *runner.Supervisor, store *storage.GormStore) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell-based fake Java runtime")
	}
	runtimes := filepath.Join(root, "runtimes")
	javaPath := filepath.Join(runtimes, "java-21", "bin", "java")
	if err := os.MkdirAll(filepath.Dir(javaPath), 0700); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
if [ "$1" = "-version" ]; then printf 'openjdk version "21.0.1"\n' >&2; exit 0; fi
printf 'game\n' >> java-launches
printf 'Done (fixture)\n'
while IFS= read -r line; do [ "$line" = "stop" ] && exit 0; done
`
	if err := os.WriteFile(javaPath, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	supervisor.RuntimesPath = runtimes

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	const id = "java-adapter-launch"
	directory := filepath.Join(supervisor.ServersPath, id)
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "server.jar"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "eula.txt"), []byte("eula=true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	configuration, err := json.Marshal(map[string]any{"loader": "vanilla", "version": "1.21.1", "port": port, "ram": 2048, "javaVersion": 21})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveServer(&domain.Server{ID: id, Name: id, FolderName: id, PluginID: testJavaPluginID, TypeID: testJavaPluginID, Version: "1.21.1", Loader: "vanilla", JavaVersion: 21, RAM: 2048, Port: port, Configuration: configuration, Status: "STOPPED", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := supervisor.StartServer(id); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		record, err := store.GetServerByID(id)
		if err != nil {
			t.Fatal(err)
		}
		if record.Status == "RUNNING" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	ready, err := store.GetServerByID(id)
	if err != nil || ready.Status != "RUNNING" {
		t.Fatalf("Java adapter plan did not become ready: %+v (%v)", ready, err)
	}
	if err := supervisor.StartServer(id); err == nil {
		t.Fatal("second launch was accepted for the same server")
	}
	launches, err := os.ReadFile(filepath.Join(directory, "java-launches"))
	if err != nil || strings.TrimSpace(string(launches)) != "game" {
		t.Fatalf("expected one adapter-provided Java launch, got %q (%v)", launches, err)
	}
	if err := supervisor.StopServer(id); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && supervisor.IsRunning(id) {
		time.Sleep(10 * time.Millisecond)
	}
	if supervisor.IsRunning(id) {
		t.Fatal("core supervisor did not reap Java process")
	}
	if err := store.DeleteServer(id); err != nil {
		t.Fatal(err)
	}
}

func TestPluginStartupMissingPackageBlocksMigratedStartWithoutJavaFallback(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	builtin := filepath.Join(filepath.Dir(executable), "plugins", "minecraft-java")
	if _, err = os.Stat(builtin); !os.IsNotExist(err) {
		t.Skip("missing-package fixture requires absent adjacent package")
	}
	root, manager, supervisor, backups, store := startupFixture(t)
	record := &domain.Server{ID: "legacy", Name: "Legacy", FolderName: "unchanged", Loader: "vanilla", Version: "1.21.1", Port: 25565, RAM: 2048, JavaVersion: 21, Status: "STOPPED", CreatedAt: time.Now()}
	if err = store.SaveServer(record); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(manager.ServersPath, record.FolderName), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(manager.ServersPath, record.FolderName, "world.dat"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	platform, err := configurePlugins(ctx, root, manager, supervisor, backups, store)
	if err != nil {
		t.Fatal(err)
	}
	defer closeStartupPlatform(platform)
	migrated, err := store.GetServerByID(record.ID)
	if err != nil || migrated.PluginID != testJavaPluginID || migrated.FolderName != record.FolderName {
		t.Fatal("startup migration changed identity/folder")
	}
	if err = supervisor.StartServer(record.ID); err == nil {
		t.Fatal("missing package silently used legacy Java fallback")
	}
	if supervisor.IsRunning(record.ID) {
		t.Fatal("unavailable adapter started a game")
	}
	world, err := os.ReadFile(filepath.Join(manager.ServersPath, record.FolderName, "world.dat"))
	if err != nil || string(world) != "keep" {
		t.Fatal("missing package modified game files")
	}
}

func TestBuiltinJavaDirectoryDevelopmentOnlyFallback(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "ide", "temporary-daemon")
	adjacent := filepath.Join(filepath.Dir(executable), "plugins", "minecraft-java")
	if got := builtinJavaDirectory(executable, root, false); got != adjacent {
		t.Fatal(got)
	}
	if got := builtinJavaDirectory(executable, root, true); got != adjacent {
		t.Fatal("non-checkout fallback", got)
	}
	os.WriteFile(filepath.Join(root, "go.mod"), []byte("module naviserver\n"), 0600)
	os.MkdirAll(filepath.Join(root, "cmd", "server"), 0700)
	os.WriteFile(filepath.Join(root, "cmd", "server", "main.go"), []byte("package main\n"), 0600)
	expected := filepath.Join(root, "dist", "dev", "plugins", "minecraft-java")
	if got := builtinJavaDirectory(executable, root, true); got != expected {
		t.Fatal(got)
	}
	os.MkdirAll(adjacent, 0700)
	os.WriteFile(filepath.Join(adjacent, testJavaManifest().EntryPoint), []byte("fixture"), 0700)
	if got := builtinJavaDirectory(executable, root, true); got != adjacent {
		t.Fatal("adjacent package must win", got)
	}
}

func TestBuiltinBedrockDirectoryDevelopmentOnlyFallback(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "ide", "temporary-daemon")
	adjacent := filepath.Join(filepath.Dir(executable), "plugins", testBedrockPluginID)
	if got := builtinBedrockDirectory(executable, root, false); got != adjacent {
		t.Fatal(got)
	}
	if got := builtinBedrockDirectory(executable, root, true); got != adjacent {
		t.Fatal("non-checkout fallback", got)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module naviserver\n"), 0600); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "cmd", "server")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	expected := filepath.Join(root, "dist", "dev", "plugins", testBedrockPluginID)
	if got := builtinBedrockDirectory(executable, root, true); got != expected {
		t.Fatal(got)
	}
	if err := os.MkdirAll(adjacent, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(adjacent, testBedrockManifest().EntryPoint), []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if got := builtinBedrockDirectory(executable, root, true); got != adjacent {
		t.Fatal("adjacent package must win", got)
	}
}
