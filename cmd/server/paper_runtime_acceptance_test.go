package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	java "naviserver/internal/gameplugins/java"
	serverapi "naviserver/internal/server"
)

const (
	paperAcceptanceOptIn   = "owner-approved-loopback-paper"
	paper263Build224SHA256 = "9351bfee31cb7abed138f48698a26d0f31c88bc66f25a7b9b151531f2a5ba852"
)

// TestPaperRuntimeAcceptance exercises the actual Paper provider, Java adapter,
// and core lifecycle against an owner-approved temporary server on loopback.
// It is opt-in because it downloads and executes the official Paper artifact.
func TestPaperRuntimeAcceptance(t *testing.T) {
	if os.Getenv("NAVI_PAPER_RUNTIME_ACCEPTANCE") != paperAcceptanceOptIn {
		t.Skip("set NAVI_PAPER_RUNTIME_ACCEPTANCE only for the explicitly authorized temporary Paper run")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Fatalf("Paper runtime acceptance is bounded to Linux/amd64, got %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	javaBin := requiredJavaAcceptanceEnv(t, "NAVI_JAVA_BIN")
	if output, err := exec.Command(javaBin, "-version").CombinedOutput(); err != nil || !strings.Contains(string(output), `version "25.`) {
		t.Fatalf("NAVI_JAVA_BIN must identify the accepted Java 25 runtime: err=%v output=%q", err, output)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	builtin := filepath.Join(filepath.Dir(executable), "plugins", java.ID)
	if _, err = os.Stat(builtin); err == nil {
		t.Skip("do not modify an existing executable-adjacent Java package")
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err = os.MkdirAll(builtin, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(builtin) })
	build := exec.Command("go", "build", "-o", filepath.Join(builtin, java.Manifest().EntryPoint), "../plugins/minecraft-java")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build default Java adapter: %v %s", err, output)
	}
	writeBuiltinIconAssets(t, java.ID, builtin)

	root, manager, supervisor, backups, store := startupFixture(t)
	runtimes := filepath.Join(root, "runtimes")
	javaPath := filepath.Join(runtimes, "java-25", "bin", "java")
	if err = os.MkdirAll(filepath.Dir(javaPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(javaBin, javaPath); err != nil {
		t.Fatalf("link only the supplied Java runtime into temporary runtime storage: %v", err)
	}
	supervisor.RuntimesPath = runtimes
	manager.RuntimesPath = runtimes

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	platform, err := configurePlugins(ctx, root, manager, supervisor, backups, store)
	if err != nil {
		t.Fatal(err)
	}
	serverID := ""
	t.Cleanup(func() {
		if serverID != "" && supervisor.IsRunning(serverID) {
			_ = supervisor.StopServer(serverID)
			if !javaAcceptanceWaitStopped(supervisor, serverID, 45*time.Second) {
				_ = supervisor.KillServer(serverID)
			}
		}
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		_ = supervisor.Shutdown(shutdownCtx)
		closeStartupPlatform(platform)
	})

	port := javaAcceptancePort(t)
	consent := sdk.ConsentReceipt{ID: "minecraft-eula", Version: "current", UserID: "owner-approved-paper-acceptance", AcceptedAt: time.Now().UTC().Format(time.RFC3339)}
	provisionCtx, provisionCancel := context.WithTimeout(context.Background(), 10*time.Minute)
	installed, err := manager.Provision(provisionCtx, serverapi.ProvisionRequest{
		Name:     "Paper 26.3 temporary acceptance",
		PluginID: java.ID,
		TypeID:   java.ID,
		Version:  "26.3",
		Configuration: map[string]any{
			"loader": "paper", "version": "26.3", "buildVersion": "224", "port": port, "ram": 2048, "javaVersion": 25,
		},
		Consent: []sdk.ConsentReceipt{consent},
	})
	provisionCancel()
	if err != nil {
		t.Fatalf("install official Paper 26.3 build 224 through the production plugin/core path: %v", err)
	}
	serverID = installed.ID
	if installed.PluginID != java.ID || installed.Loader != "paper" || installed.Version != "26.3" || installed.Port != port {
		t.Fatalf("unexpected installed Paper server association: %+v", installed)
	}
	serverDir := filepath.Join(supervisor.ServersPath, installed.FolderName)
	if err = verifyPaper263Build224(filepath.Join(serverDir, "server.jar")); err != nil {
		t.Fatalf("verify official Paper 26.3 build 224 artifact independently of provider metadata: %v", err)
	}
	javaHost, err := platform.Get(java.ID)
	if err != nil {
		t.Fatal(err)
	}
	exerciseJavaAddonFileLifecycle(t, javaHost, sdk.ServerContext{Status: "STOPPED", ServerID: installed.ID, TypeID: java.ID, Directory: serverDir, RuntimesPath: runtimes, Version: "26.3", Loader: "paper", JavaVersion: 25, RAM: 2048, Port: port, Configuration: map[string]any{"loader": "paper", "version": "26.3", "port": port, "ram": 2048, "javaVersion": 25}}, "naviserver-acceptance-marker.jar", true)
	if err = manager.AcceptJavaEULA(serverID, consent.UserID); err != nil {
		t.Fatalf("record the already-approved Minecraft EULA for this disposable server: %v", err)
	}
	properties := fmt.Sprintf("server-ip=127.0.0.1\nserver-port=%d\nlevel-name=world\nmax-players=1\nonline-mode=false\nwhite-list=false\ndifficulty=peaceful\n", port)
	if err = os.WriteFile(filepath.Join(serverDir, "server.properties"), []byte(properties), 0600); err != nil {
		t.Fatal(err)
	}
	if err = supervisor.StartServer(serverID); err != nil {
		t.Fatal(err)
	}
	javaAcceptanceWaitReady(t, store, supervisor, serverID, port, 5*time.Minute)
	javaAcceptanceWaitLog(t, serverDir, "Done (", 5*time.Minute)
	assertPaperLoopbackListener(t, port)
	assertJavaAcceptanceMetrics(t, platform, supervisor, store, serverID)
	settings, err := manager.GetServerSettings(serverID)
	if err != nil || settings.Difficulty != "peaceful" || settings.MaxPlayers != 1 || settings.OnlineMode {
		t.Fatalf("read live Paper properties through the adapter: settings=%+v err=%v", settings, err)
	}
	settings.MOTD = "NaviServer Paper acceptance settings"
	if err = manager.UpdateServerSettings(serverID, *settings); err == nil {
		t.Fatal("Paper settings update succeeded while the server was running")
	}
	if err = platform.Remove(java.ID); err == nil {
		t.Fatal("Java package removal succeeded while a real Paper server was associated")
	}
	if !supervisor.IsRunning(serverID) {
		t.Fatal("rejected removal changed the running Paper server")
	}
	if data, readErr := os.ReadFile(filepath.Join(serverDir, "server.properties")); readErr != nil || !strings.Contains(string(data), "server-ip=127.0.0.1") {
		t.Fatalf("Paper did not retain the loopback-only bind setting: err=%v properties=%q", readErr, data)
	}
	if err = supervisor.SendCommand(serverID, "say NAVISERVER_PAPER_ACCEPTANCE_CONSOLE"); err != nil {
		t.Fatalf("send Paper console command: %v", err)
	}
	javaAcceptanceWaitLog(t, serverDir, "NAVISERVER_PAPER_ACCEPTANCE_CONSOLE", 15*time.Second)
	if err = supervisor.StopServer(serverID); err != nil {
		t.Fatal(err)
	}
	if !javaAcceptanceWaitStopped(supervisor, serverID, 45*time.Second) {
		t.Fatal("graceful Paper stop did not reap the process")
	}
	if _, err = os.Stat(filepath.Join(serverDir, "world", "level.dat")); err != nil {
		t.Fatalf("Paper did not save its world on stop: %v", err)
	}
	if err = manager.UpdateServerSettings(serverID, *settings); err != nil {
		t.Fatalf("apply Paper settings through the plugin path while stopped: %v", err)
	}
	settings, err = manager.GetServerSettings(serverID)
	if err != nil || settings.MOTD != "NaviServer Paper acceptance settings" || settings.Difficulty != "peaceful" {
		t.Fatalf("read back applied Paper settings: settings=%+v err=%v", settings, err)
	}

	markerPath := filepath.Join(serverDir, "paper-acceptance-marker.txt")
	if err = os.WriteFile(markerPath, []byte("before-backup\n"), 0600); err != nil {
		t.Fatal(err)
	}
	backupPath, err := backups.CreateBackup(context.Background(), serverID, "paper-26.3-acceptance", "acceptance", nil)
	if err != nil {
		t.Fatalf("create stopped Paper backup: %v", err)
	}
	if err = os.WriteFile(markerPath, []byte("after-backup\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = backups.RestoreBackup(filepath.Base(backupPath), serverID, "", 0, "", ""); err != nil {
		t.Fatalf("restore stopped Paper backup: %v", err)
	}
	marker, err := os.ReadFile(markerPath)
	if err != nil || string(marker) != "before-backup\n" {
		t.Fatalf("Paper backup restore did not recover temporary marker: %q %v", marker, err)
	}
	settings, err = manager.GetServerSettings(serverID)
	if err != nil || settings.MOTD != "NaviServer Paper acceptance settings" {
		t.Fatalf("Paper backup restore did not preserve applied settings: settings=%+v err=%v", settings, err)
	}
	if err = supervisor.StartServer(serverID); err != nil {
		t.Fatalf("restart restored Paper world: %v", err)
	}
	javaAcceptanceWaitReady(t, store, supervisor, serverID, port, 5*time.Minute)
	if err = supervisor.StopServer(serverID); err != nil {
		t.Fatal(err)
	}
	if !javaAcceptanceWaitStopped(supervisor, serverID, 45*time.Second) {
		t.Fatal("post-restore Paper stop did not reap the process")
	}
	assertPaperListenerClosed(t, port)
	pluginsDir := filepath.Join(serverDir, "plugins")
	if entries, readErr := os.ReadDir(pluginsDir); readErr == nil {
		for _, entry := range entries {
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".jar") {
				t.Fatalf("acceptance unexpectedly installed a third-party Paper plugin: %s", entry.Name())
			}
		}
	} else if !os.IsNotExist(readErr) {
		t.Fatalf("inspect temporary Paper plugins directory: %v", readErr)
	}
	t.Logf("Paper runtime acceptance passed: official Paper 26.3 build 224, Java 25, loopback TCP %d, production install/start/status/console/settings/stop, removal guard, saved world, stopped backup/restore and post-restore restart; no third-party plugins installed", port)
}

func assertPaperLoopbackListener(t *testing.T, port int) {
	t.Helper()
	listeners := paperAcceptanceListeners(t, port)
	if len(listeners) != 1 {
		t.Fatalf("expected exactly one IPv4-loopback TCP listener on port %d, found %d: %v", port, len(listeners), listeners)
	}
	table, address, _ := strings.Cut(listeners[0], " ")
	ipv4Loopback := table == "tcp" && strings.EqualFold(address, "0100007F")
	mappedLoopback := table == "tcp6" && strings.EqualFold(address, "0000000000000000FFFF00000100007F")
	if !ipv4Loopback && !mappedLoopback {
		t.Fatalf("Paper TCP port %d is listening outside IPv4 loopback: %s %s", port, table, address)
	}
}

func assertPaperListenerClosed(t *testing.T, port int) {
	t.Helper()
	if listeners := paperAcceptanceListeners(t, port); len(listeners) != 0 {
		t.Fatalf("Paper TCP port %d is still listening after stop: %v", port, listeners)
	}
}

func paperAcceptanceListeners(t *testing.T, port int) []string {
	t.Helper()
	wantedPort := strconv.FormatInt(int64(port), 16)
	listeners := make([]string, 0, 1)
	for _, table := range []string{"tcp", "tcp6"} {
		data, err := os.ReadFile(filepath.Join("/proc/net", table))
		if err != nil {
			t.Fatalf("inspect loopback-only Paper listener via /proc/net/%s: %v", table, err)
		}
		for _, line := range strings.Split(string(data), "\n")[1:] {
			fields := strings.Fields(line)
			if len(fields) < 4 || fields[3] != "0A" {
				continue
			}
			address, actualPort, ok := strings.Cut(fields[1], ":")
			if !ok || !strings.EqualFold(actualPort, wantedPort) {
				continue
			}
			listeners = append(listeners, table+" "+address)
		}
	}
	return listeners
}

func verifyPaper263Build224(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return err
	}
	if actual := hex.EncodeToString(hash.Sum(nil)); actual != paper263Build224SHA256 {
		return fmt.Errorf("official Paper SHA-256 mismatch: got %s want %s", actual, paper263Build224SHA256)
	}
	return nil
}
