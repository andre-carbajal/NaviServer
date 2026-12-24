package main

import (
	"context"
	"encoding/json"
	"errors"
	"naviserver/internal/backup"
	"naviserver/internal/domain"
	"naviserver/internal/gameplugins/bedrock"
	"naviserver/internal/gameplugins/iconassets"
	"naviserver/internal/gameplugins/java"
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

func writeBuiltinIconAssets(t *testing.T, id, directory string) {
	t.Helper()
	var err error
	switch id {
	case java.ID:
		err = iconassets.WriteJava(directory)
	case bedrock.ID:
		err = iconassets.WriteBedrock(directory)
	default:
		t.Fatalf("unknown built-in plugin %q", id)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestPluginStartupDefaultPackageHandshakeAndRemovalPersistence(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	builtins := []struct {
		manifestID, command string
	}{{java.ID, "../plugins/" + java.ID}, {bedrock.ID, "../plugins/" + bedrock.ID}}
	for _, builtin := range builtins {
		packageDir := filepath.Join(filepath.Dir(executable), "plugins", builtin.manifestID)
		if _, err = os.Stat(packageDir); !os.IsNotExist(err) {
			t.Skip("do not modify an existing executable-adjacent package")
		}
		if err = os.MkdirAll(packageDir, 0700); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(packageDir) })
		var entry string
		if builtin.manifestID == java.ID {
			entry = java.Manifest().EntryPoint
		} else {
			entry = bedrock.Manifest().EntryPoint
		}
		build := exec.Command("go", "build", "-o", filepath.Join(packageDir, entry), builtin.command)
		if output, buildErr := build.CombinedOutput(); buildErr != nil {
			t.Fatalf("build default %s adapter: %v %s", builtin.manifestID, buildErr, output)
		}
		writeBuiltinIconAssets(t, builtin.manifestID, packageDir)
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
	if len(records) != 2 || records[0].Manifest.ID != bedrock.ID || records[1].Manifest.ID != java.ID || platform.Snapshot == nil || manager.Plugins != platform || supervisor.Plugins != platform {
		t.Fatal("default package/core wiring missing")
	}
	for _, id := range []string{java.ID, bedrock.ID} {
		host, hostErr := platform.Get(id)
		if hostErr != nil {
			t.Fatal(hostErr)
		}
		var manifest any
		if hostErr = host.Call(context.Background(), "handshake", nil, &manifest); hostErr != nil {
			t.Fatalf("default %s adapter handshake failed: %v", id, hostErr)
		}
	}
	assertJavaAdapterLaunchUsesCoreSupervisor(t, root, supervisor, store)
	for _, status := range []string{"STOPPED", "RUNNING"} {
		id := "associated-" + status
		if err = store.SaveServer(&domain.Server{ID: id, Name: id, FolderName: id, PluginID: java.ID, TypeID: java.ID, Status: status, CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if err = platform.Remove(java.ID); err == nil {
		t.Fatal("removed Java package with associated server records")
	}
	for _, status := range []string{"STOPPED", "RUNNING"} {
		if err = store.DeleteServer("associated-" + status); err != nil {
			t.Fatal(err)
		}
	}
	if err = platform.Remove(java.ID); !errors.Is(err, plugins.ErrRequiredPlugin) {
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
	if len(records) != 2 || records[0].Manifest.ID != bedrock.ID || records[1].Manifest.ID != java.ID {
		t.Fatalf("ordinary startup lost a default plugin: %+v", records)
	}
	if !records[1].Required || records[0].Required {
		t.Fatal("only the default Java plugin should be reported as required")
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
	if err := store.SaveServer(&domain.Server{ID: id, Name: id, FolderName: id, PluginID: java.ID, TypeID: java.ID, Version: "1.21.1", Loader: "vanilla", JavaVersion: 21, RAM: 2048, Port: port, Configuration: configuration, Status: "STOPPED", CreatedAt: time.Now()}); err != nil {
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
	if err != nil || migrated.PluginID != java.ID || migrated.FolderName != record.FolderName {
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
	os.MkdirAll(filepath.Join(root, "cmd", "plugins", "minecraft-java"), 0700)
	os.WriteFile(filepath.Join(root, "cmd", "plugins", "minecraft-java", "main.go"), []byte("package main\n"), 0600)
	expected := filepath.Join(root, "dist", "dev", "plugins", "minecraft-java")
	if got := builtinJavaDirectory(executable, root, true); got != expected {
		t.Fatal(got)
	}
	os.MkdirAll(adjacent, 0700)
	os.WriteFile(filepath.Join(adjacent, java.Manifest().EntryPoint), []byte("fixture"), 0700)
	if got := builtinJavaDirectory(executable, root, true); got != adjacent {
		t.Fatal("adjacent package must win", got)
	}
}

func TestBuiltinBedrockDirectoryDevelopmentOnlyFallback(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "ide", "temporary-daemon")
	adjacent := filepath.Join(filepath.Dir(executable), "plugins", bedrock.ID)
	if got := builtinBedrockDirectory(executable, root, false); got != adjacent {
		t.Fatal(got)
	}
	if got := builtinBedrockDirectory(executable, root, true); got != adjacent {
		t.Fatal("non-checkout fallback", got)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module naviserver\n"), 0600); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "cmd", "plugins", bedrock.ID)
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "main.go"), []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	expected := filepath.Join(root, "dist", "dev", "plugins", bedrock.ID)
	if got := builtinBedrockDirectory(executable, root, true); got != expected {
		t.Fatal(got)
	}
	if err := os.MkdirAll(adjacent, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(adjacent, bedrock.Manifest().EntryPoint), []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if got := builtinBedrockDirectory(executable, root, true); got != adjacent {
		t.Fatal("adjacent package must win", got)
	}
}
