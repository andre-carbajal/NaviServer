package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	java "naviserver/internal/gameplugins/java"
	"naviserver/internal/plugins"
	"naviserver/internal/runner"
	serverapi "naviserver/internal/server"
	"naviserver/internal/storage"
)

const (
	javaAcceptanceOptIn = "owner-approved-temporary-java"
	java263ServerSHA1   = "33680f5f2ac32864d6d7cf5e56a705fdb3e05f4c"
)

// TestJavaRuntimeAcceptance exercises the actual Java adapter and core against
// an owner-approved official server jar, isolated under t.TempDir and bound to
// loopback only. It deliberately downloads nothing and skips by default.
func TestJavaRuntimeAcceptance(t *testing.T) {
	if os.Getenv("NAVI_JAVA_RUNTIME_ACCEPTANCE") != javaAcceptanceOptIn {
		t.Skip("set NAVI_JAVA_RUNTIME_ACCEPTANCE only for an explicitly authorized temporary Java runtime acceptance run")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Fatalf("Java runtime acceptance harness is bounded to Linux/amd64, got %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	jarPath := requiredJavaAcceptanceEnv(t, "NAVI_JAVA_SERVER_JAR")
	javaBin := requiredJavaAcceptanceEnv(t, "NAVI_JAVA_BIN")
	if err := verifyJava263Jar(jarPath); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(javaBin, "-version").CombinedOutput(); err != nil || !strings.Contains(string(output), `version "25.`) {
		t.Fatalf("NAVI_JAVA_BIN must identify the accepted Java 25 runtime: err=%v output=%q", err, output)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	builtin := filepath.Join(filepath.Dir(executable), "plugins", java.ID)
	if _, err = os.Stat(builtin); !os.IsNotExist(err) {
		t.Skip("do not modify an existing executable-adjacent Java package")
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
	const folderName = "java-263-acceptance"
	serverDir := filepath.Join(supervisor.ServersPath, folderName)
	if err = os.MkdirAll(serverDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = copyJavaAcceptanceJar(jarPath, filepath.Join(serverDir, "server.jar")); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(serverDir, "eula.txt"), []byte("eula=true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	properties := fmt.Sprintf("server-ip=127.0.0.1\nserver-port=%d\nlevel-name=world\nmax-players=1\nonline-mode=false\nwhite-list=false\nenable-query=false\nenable-rcon=false\ndifficulty=peaceful\n", port)
	if err = os.WriteFile(filepath.Join(serverDir, "server.properties"), []byte(properties), 0600); err != nil {
		t.Fatal(err)
	}
	provisionCtx, provisionCancel := context.WithTimeout(context.Background(), 30*time.Second)
	imported, err := manager.Provision(provisionCtx, serverapi.ProvisionRequest{
		Name:     "Java 26.3 temporary acceptance",
		PluginID: java.ID,
		TypeID:   java.ID,
		Version:  "26.3",
		Configuration: map[string]any{
			"loader": "vanilla", "version": "26.3", "port": port, "ram": 2048, "javaVersion": 25,
		},
		Consent:            []sdk.ConsentReceipt{{ID: "minecraft-eula", Version: "current", UserID: "runtime-acceptance", AcceptedAt: time.Now().UTC().Format(time.RFC3339)}},
		InternalImportPath: serverDir,
	})
	provisionCancel()
	if err != nil {
		t.Fatalf("import official Java 26.3 installation through the production plugin path: %v", err)
	}
	serverID = imported.ID
	if imported.FolderName != folderName || imported.PluginID != java.ID || imported.Version != "26.3" {
		t.Fatalf("unexpected imported Java server association: %+v", imported)
	}
	if err = supervisor.StartServer(serverID); err != nil {
		t.Fatal(err)
	}
	javaAcceptanceWaitReady(t, store, supervisor, serverID, port, 4*time.Minute)
	assertJavaAcceptanceMetrics(t, platform, supervisor, store, serverID)
	assertJavaAcceptanceMetrics(t, platform, supervisor, store, serverID)
	assertJavaAcceptanceMetrics(t, platform, supervisor, store, serverID)
	gamePIDs := javaAcceptanceProcessIDs(t, javaBin, serverDir, "server.jar")
	pluginExecutable := filepath.Join(builtin, java.Manifest().EntryPoint)
	pluginPIDs := javaAcceptanceProcessIDs(t, pluginExecutable, builtin, "")
	if len(gamePIDs) != 1 || len(pluginPIDs) != 1 {
		t.Fatalf("expected one real Java game and adapter process before crash test; game pids=%v plugin pids=%v", gamePIDs, pluginPIDs)
	}
	host, err := platform.Get(java.ID)
	if err != nil {
		t.Fatal(err)
	}
	pluginProcess, err := os.FindProcess(pluginPIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	if err = pluginProcess.Kill(); err != nil {
		t.Fatalf("kill only the temporary Java adapter process: %v", err)
	}
	if !javaAcceptanceWaitHostAvailability(host, false, 15*time.Second) {
		t.Fatal("Java adapter host did not report the killed plugin process as unavailable")
	}
	if !javaAcceptanceWaitHostAvailability(host, true, 30*time.Second) {
		t.Fatal("Java adapter host did not reconnect after its process was killed")
	}
	if !supervisor.IsRunning(serverID) {
		t.Fatal("Java game stopped when only the adapter process was killed")
	}
	if recoveredPIDs := javaAcceptanceProcessIDs(t, javaBin, serverDir, "server.jar"); len(recoveredPIDs) != 1 || recoveredPIDs[0] != gamePIDs[0] {
		t.Fatalf("game process identity changed or duplicated across adapter recovery: before=%v after=%v", gamePIDs, recoveredPIDs)
	}
	recoveredPluginPIDs := javaAcceptanceProcessIDs(t, pluginExecutable, builtin, "")
	if len(recoveredPluginPIDs) != 1 {
		t.Fatalf("expected one reconnected Java adapter process, got pids=%v", recoveredPluginPIDs)
	}
	t.Logf("Java adapter crash recovery passed: plugin PID %d -> %d; one Java game PID %d remained unchanged and console control recovered", pluginPIDs[0], recoveredPluginPIDs[0], gamePIDs[0])
	assertJavaAcceptanceMetrics(t, platform, supervisor, store, serverID)
	if err = supervisor.SendCommand(serverID, "say NAVISERVER_JAVA_AFTER_PLUGIN_RECOVERY"); err != nil {
		t.Fatalf("send core-owned console command after plugin recovery: %v", err)
	}
	javaAcceptanceWaitLog(t, serverDir, "NAVISERVER_JAVA_AFTER_PLUGIN_RECOVERY", 15*time.Second)

	if err = supervisor.SendCommand(serverID, "say NAVISERVER_JAVA_ACCEPTANCE_CONSOLE"); err != nil {
		t.Fatal(err)
	}
	javaAcceptanceWaitLog(t, serverDir, "NAVISERVER_JAVA_ACCEPTANCE_CONSOLE", 15*time.Second)
	if err = supervisor.SendCommand(serverID, "save-all flush"); err != nil {
		t.Fatal(err)
	}
	javaAcceptanceWaitLog(t, serverDir, "Saved the game", 15*time.Second)
	settings, err := manager.GetServerSettings(serverID)
	if err != nil || settings.Difficulty != "peaceful" || settings.MaxPlayers != 1 || settings.OnlineMode {
		t.Fatalf("read live Java properties through the plugin path: settings=%+v err=%v", settings, err)
	}
	settings.MOTD = "NaviServer Java acceptance settings"
	if err = manager.UpdateServerSettings(serverID, *settings); err == nil {
		t.Fatal("Java settings update succeeded while the server was running")
	}
	if err = os.WriteFile(filepath.Join(serverDir, "acceptance-marker.txt"), []byte("from-backup\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = platform.Remove(java.ID); err == nil {
		t.Fatal("Java package removal succeeded while a real server was associated")
	}
	if !supervisor.IsRunning(serverID) {
		t.Fatal("rejected removal changed the running Java server")
	}
	if err = supervisor.StopServer(serverID); err != nil {
		t.Fatal(err)
	}
	if !javaAcceptanceWaitStopped(supervisor, serverID, 45*time.Second) {
		t.Fatal("graceful Java stop did not reap the process")
	}
	if _, err = os.Stat(filepath.Join(serverDir, "world", "level.dat")); err != nil {
		t.Fatalf("real Vanilla world was not saved before backup: %v", err)
	}
	if err = manager.UpdateServerSettings(serverID, *settings); err != nil {
		t.Fatalf("apply Java settings through the plugin path while stopped: %v", err)
	}
	settings, err = manager.GetServerSettings(serverID)
	if err != nil || settings.MOTD != "NaviServer Java acceptance settings" || settings.Difficulty != "peaceful" {
		t.Fatalf("read back applied Java settings: settings=%+v err=%v", settings, err)
	}

	backupPath, err := backups.CreateBackup(context.Background(), serverID, "java-26.3-acceptance", "acceptance", nil)
	if err != nil {
		t.Fatalf("create stopped Java backup: %v", err)
	}
	markerPath := filepath.Join(serverDir, "acceptance-marker.txt")
	if err = os.WriteFile(markerPath, []byte("mutated-after-backup\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = backups.RestoreBackup(filepath.Base(backupPath), serverID, "", 0, "", ""); err != nil {
		t.Fatalf("restore stopped Java backup into its original server: %v", err)
	}
	marker, err := os.ReadFile(markerPath)
	if err != nil || string(marker) != "from-backup\n" {
		t.Fatalf("restore did not recover the backed-up server data: %q %v", marker, err)
	}
	if _, err = os.Stat(filepath.Join(serverDir, "server.jar")); err != nil {
		t.Fatalf("restored Java server artifact is missing: %v", err)
	}
	settings, err = manager.GetServerSettings(serverID)
	if err != nil || settings.MOTD != "NaviServer Java acceptance settings" {
		t.Fatalf("backup restore did not preserve applied Java settings: settings=%+v err=%v", settings, err)
	}
	if err = supervisor.StartServer(serverID); err != nil {
		t.Fatalf("start after actual backup restore: %v", err)
	}
	javaAcceptanceWaitReady(t, store, supervisor, serverID, port, 4*time.Minute)
	assertJavaAcceptanceMetrics(t, platform, supervisor, store, serverID)
	if err = supervisor.StopServer(serverID); err != nil {
		t.Fatal(err)
	}
	if !javaAcceptanceWaitStopped(supervisor, serverID, 45*time.Second) {
		t.Fatal("post-restore Java stop did not reap the process")
	}
	t.Logf("Java runtime acceptance passed: Java 25, Minecraft 26.3 SHA-1 %s, loopback TCP %d, actual adapter start/metrics/console/stop, settings read/write guard, removal guard, stopped backup/restore, and post-restore restart", java263ServerSHA1, port)
}

func requiredJavaAcceptanceEnv(t *testing.T, key string) string {
	t.Helper()
	value := os.Getenv(key)
	if value == "" {
		t.Fatalf("%s is required for the explicitly enabled Java acceptance run", key)
	}
	return value
}

func javaAcceptanceProcessIDs(t *testing.T, executable, workingDir, commandMarker string) []int {
	t.Helper()
	expectedExecutable, err := filepath.EvalSymlinks(executable)
	if err != nil {
		t.Fatalf("resolve acceptance process executable %q: %v", executable, err)
	}
	expectedDirectory, err := filepath.EvalSymlinks(workingDir)
	if err != nil {
		t.Fatalf("resolve acceptance process directory %q: %v", workingDir, err)
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatalf("inspect Linux process table for isolated acceptance: %v", err)
	}
	pids := make([]int, 0, 1)
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		processDir := filepath.Join("/proc", entry.Name())
		actualExecutable, err := os.Readlink(filepath.Join(processDir, "exe"))
		if err != nil || filepath.Clean(actualExecutable) != filepath.Clean(expectedExecutable) {
			continue
		}
		actualDirectory, err := os.Readlink(filepath.Join(processDir, "cwd"))
		if err != nil || filepath.Clean(actualDirectory) != filepath.Clean(expectedDirectory) {
			continue
		}
		if commandMarker != "" {
			commandLine, readErr := os.ReadFile(filepath.Join(processDir, "cmdline"))
			if readErr != nil || !strings.Contains(string(commandLine), commandMarker) {
				continue
			}
		}
		pids = append(pids, pid)
	}
	sort.Ints(pids)
	return pids
}

func javaAcceptanceWaitHostAvailability(host *plugins.Host, available bool, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if host.Available() == available {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return host.Available() == available
}

func verifyJava263Jar(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha1.New()
	if _, err = io.Copy(hash, file); err != nil {
		return err
	}
	if actual := hex.EncodeToString(hash.Sum(nil)); actual != java263ServerSHA1 {
		return fmt.Errorf("official Minecraft 26.3 server.jar SHA-1 mismatch: got %s want %s", actual, java263ServerSHA1)
	}
	return nil
}

func copyJavaAcceptanceJar(source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func javaAcceptancePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func javaAcceptanceWaitReady(t *testing.T, store *storage.GormStore, supervisor *runner.Supervisor, serverID string, port int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		record, err := store.GetServerByID(serverID)
		if err != nil {
			t.Fatal(err)
		}
		if record != nil && record.Status == "RUNNING" && supervisor.IsRunning(serverID) {
			conn, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
			if dialErr == nil {
				_ = conn.Close()
				return
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("Java 26.3 did not become RUNNING and listen on loopback port %d within %s", port, timeout)
}

func assertJavaAcceptanceMetrics(t *testing.T, platform *plugins.Manager, supervisor *runner.Supervisor, store *storage.GormStore, serverID string) {
	t.Helper()
	server, err := store.GetServerByID(serverID)
	if err != nil || server == nil {
		t.Fatalf("load Java runtime server context: %v", err)
	}
	host, err := platform.Get(java.ID)
	if err != nil {
		t.Fatal(err)
	}
	query := func() (sdk.Metrics, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var metrics sdk.Metrics
		err := host.Call(ctx, "metrics", supervisor.Context(server), &metrics)
		return metrics, err
	}
	metrics, attempts, queryErr := retryJavaAcceptanceMetrics(query, 30*time.Second, time.Second)
	if queryErr == nil {
		if attempts > 1 {
			t.Logf("Java status responder settled after %d attempts", attempts)
		}
		return
	}
	logPath := filepath.Join(supervisor.ServersPath, server.FolderName, "logs", "latest.log")
	contents, _ := os.ReadFile(logPath)
	t.Fatalf("query stable actual Java player metrics after %d attempts: %v; last response: %+v; log: %s", attempts, queryErr, metrics.Players, contents)
}

func retryJavaAcceptanceMetrics(query func() (sdk.Metrics, error), timeout, interval time.Duration) (sdk.Metrics, int, error) {
	if timeout <= 0 {
		timeout = time.Nanosecond
	}
	if interval <= 0 {
		interval = time.Second
	}
	deadline := time.Now().Add(timeout)
	var metrics sdk.Metrics
	var lastErr error
	attempts := 0
	for {
		attempts++
		metrics, lastErr = query()
		if lastErr == nil && metrics.Players != nil && metrics.Players.Online == 0 && metrics.Players.Max == 1 {
			return metrics, attempts, nil
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("unexpected player metrics: %+v", metrics.Players)
		}
		if time.Now().Add(interval).After(deadline) {
			return metrics, attempts, lastErr
		}
		time.Sleep(interval)
	}
}

func TestJavaAcceptanceMetricsRetriesTransientFailure(t *testing.T) {
	attempts := 0
	metrics, gotAttempts, err := retryJavaAcceptanceMetrics(func() (sdk.Metrics, error) {
		attempts++
		if attempts == 1 {
			return sdk.Metrics{}, io.EOF
		}
		return sdk.Metrics{Players: &sdk.PlayerStats{Online: 0, Max: 1}}, nil
	}, time.Second, time.Millisecond)
	if err != nil || gotAttempts != 2 || attempts != 2 || metrics.Players == nil || metrics.Players.Max != 1 {
		t.Fatalf("metrics retry result = %+v attempts=%d/%d err=%v", metrics, gotAttempts, attempts, err)
	}
}

func javaAcceptanceWaitLog(t *testing.T, serverDir, text string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	logPath := filepath.Join(serverDir, "logs", "latest.log")
	for time.Now().Before(deadline) {
		contents, err := os.ReadFile(logPath)
		if err == nil && strings.Contains(string(contents), text) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	contents, _ := os.ReadFile(logPath)
	t.Fatalf("Java server log did not contain %q: %s", text, contents)
}

func javaAcceptanceWaitStopped(supervisor *runner.Supervisor, serverID string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !supervisor.IsRunning(serverID) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return !supervisor.IsRunning(serverID)
}
