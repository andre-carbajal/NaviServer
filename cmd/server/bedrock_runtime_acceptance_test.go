package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	bedrock "naviserver/internal/gameplugins/bedrock"
	"naviserver/internal/runner"
	serverapi "naviserver/internal/server"
)

const bedrockRuntimeAcceptanceOptIn = "owner-approved-temporary-bedrock"

// TestBedrockPackageRuntimeAcceptance is opt-in and runs only inside a
// disposable, no-Java Ubuntu 22.04+ environment with no host ports published.
func TestBedrockPackageRuntimeAcceptance(t *testing.T) {
	if os.Getenv("NAVI_BEDROCK_RUNTIME_ACCEPTANCE") != bedrockRuntimeAcceptanceOptIn {
		t.Skip("set NAVI_BEDROCK_RUNTIME_ACCEPTANCE only for the explicitly approved temporary BDS acceptance")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Fatalf("Bedrock acceptance is limited to Linux/amd64, got %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	release, err := os.ReadFile("/etc/os-release")
	if err != nil || !strings.Contains(string(release), `ID=ubuntu`) || !strings.Contains(string(release), `VERSION_ID="22.04"`) {
		t.Fatalf("run only on the pinned Ubuntu 22.04 acceptance image: %v %s", err, release)
	}
	if java, err := exec.LookPath("java"); err == nil {
		t.Fatalf("acceptance image must not include Java; found %s", java)
	}
	packagePath := os.Getenv("NAVI_BEDROCK_PACKAGE_PATH")
	if packagePath == "" {
		t.Fatal("NAVI_BEDROCK_PACKAGE_PATH is required")
	}
	packageBytes, err := os.ReadFile(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(packageBytes)
	checksum, err := os.ReadFile(packagePath + ".sha256")
	if err != nil || len(strings.Fields(string(checksum))) == 0 || !strings.EqualFold(strings.Fields(string(checksum))[0], hex.EncodeToString(digest[:])) {
		t.Fatalf("local Bedrock package checksum mismatch: %v", err)
	}
	archive, err := zip.NewReader(bytes.NewReader(packageBytes), int64(len(packageBytes)))
	if err != nil {
		t.Fatal(err)
	}
	var manifest sdk.Manifest
	for _, file := range archive.File {
		if file.Name == "bedrock_server" || strings.HasSuffix(file.Name, "/bedrock_server") {
			t.Fatal("Bedrock adapter package must not bundle the provider game binary")
		}
		if file.Name == "manifest.json" {
			reader, openErr := file.Open()
			if openErr != nil {
				t.Fatal(openErr)
			}
			decodeErr := json.NewDecoder(reader).Decode(&manifest)
			closeErr := reader.Close()
			if decodeErr != nil || closeErr != nil {
				t.Fatalf("read package manifest: %v %v", decodeErr, closeErr)
			}
		}
	}
	if manifest.ID != bedrock.ID || manifest.Version == "" || len(manifest.Platforms) != 1 || manifest.Platforms[0].OS != "linux" || manifest.Platforms[0].Arch != "amd64" || manifest.Platforms[0].Distribution != "ubuntu" || manifest.Platforms[0].MinVersion != "22.04" {
		t.Fatalf("unexpected Bedrock acceptance package manifest: %+v", manifest)
	}
	packageVersion := strings.TrimPrefix(manifest.Version, "v")

	providerURL, gameVersion := bedrockRuntimeProviderVersion(t)
	t.Logf("official Bedrock catalog=%s artifact=%s BDS=%s host=Ubuntu 22.04 amd64 java=absent", bedrock.CatalogURL, providerURL, gameVersion)

	releaseServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := fmt.Sprintf("%s_%s_linux_amd64.zip", bedrock.ID, packageVersion)
		switch r.URL.Path {
		case "/repos/acceptance/naviserver/releases/tags/" + packageVersion:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": packageVersion,
				"assets": []map[string]string{
					{"name": name, "url": releaseServerURL(r, "/package.zip")},
					{"name": name + ".sha256", "url": releaseServerURL(r, "/package.zip.sha256")},
				},
			})
		case "/package.zip":
			_, _ = w.Write(packageBytes)
		case "/package.zip.sha256":
			_, _ = fmt.Fprintln(w, hex.EncodeToString(digest[:]))
		default:
			http.NotFound(w, r)
		}
	}))
	defer releaseServer.Close()

	root, manager, supervisor, backups, store := startupFixture(t)
	supervisor.HubManager.SetDefaultHistorySize(1000)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	platform, err := configurePlugins(ctx, root, manager, supervisor, backups, store)
	if err != nil {
		t.Fatal(err)
	}
	platform.APIBase = releaseServer.URL
	platform.Client = releaseServer.Client()
	serverID := ""
	t.Cleanup(func() {
		if serverID != "" && supervisor.IsRunning(serverID) {
			_ = supervisor.StopServer(serverID)
			if !bedrockRuntimeWaitStopped(supervisor, serverID, 40*time.Second) {
				_ = supervisor.KillServer(serverID)
			}
		}
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		_ = supervisor.Shutdown(shutdownCtx)
		closeStartupPlatform(platform)
	})

	installCtx, installCancel := context.WithTimeout(context.Background(), 30*time.Second)
	installed, err := platform.Install(installCtx, "https://github.com/acceptance/naviserver", packageVersion)
	installCancel()
	if err != nil {
		t.Fatalf("install the real local Bedrock ZIP through the production package/checksum/handshake path: %v", err)
	}
	if installed.Manifest.ID != bedrock.ID || installed.Version != manifest.Version {
		t.Fatalf("unexpected activated Bedrock package: %+v", installed)
	}
	packageRecord, err := platform.Get(bedrock.ID)
	if err != nil {
		t.Fatal(err)
	}

	consentTime := time.Now().UTC().Format(time.RFC3339)
	consent := []sdk.ConsentReceipt{
		{ID: "minecraft-eula", Version: "current", UserID: "owner-authorized-temporary-acceptance", AcceptedAt: consentTime},
		{ID: "minecraft-privacy", Version: "current", UserID: "owner-authorized-temporary-acceptance", AcceptedAt: consentTime},
	}
	freshConfig := map[string]any{
		"transport": "nethernet", "server-ip": "127.0.0.1", "server-port": 19142,
		"server-portv6": 19144, "server-udp-ports": "19143", "level-name": "NaviAcceptanceFresh",
		"max-players": 1, "online-mode": true, "allow-list": false, "enable-lan-visibility": false,
	}
	provisionCtx, provisionCancel := context.WithTimeout(context.Background(), 15*time.Minute)
	fresh, err := manager.Provision(provisionCtx, serverapi.ProvisionRequest{
		Name: "Bedrock provider install acceptance", PluginID: bedrock.ID, TypeID: bedrock.ID,
		Version: "latest", Configuration: freshConfig, Consent: consent,
	})
	provisionCancel()
	if err != nil {
		t.Fatalf("fresh official BDS installation through the installed Bedrock package: %v", err)
	}
	if fresh.Version != gameVersion || fresh.PluginID != bedrock.ID {
		t.Fatalf("fresh install did not retain provider version/plugin identity: %+v", fresh)
	}
	freshDir := filepath.Join(manager.ServersPath, fresh.FolderName)
	bdsPath := filepath.Join(freshDir, "bedrock_server")
	if info, err := os.Stat(bdsPath); err != nil || info.IsDir() || info.Mode()&0111 == 0 {
		t.Fatalf("provider install did not produce executable BDS: %v %+v", err, info)
	}
	dependencies, err := exec.Command("ldd", bdsPath).CombinedOutput()
	if err != nil || strings.Contains(string(dependencies), "not found") {
		t.Fatalf("Ubuntu runtime dependencies are not resolved: %v %s", err, dependencies)
	}
	t.Logf("BDS native dependencies: %s", strings.TrimSpace(string(dependencies)))

	importDir := filepath.Join(manager.ServersPath, "bedrock-import-acceptance")
	if err = bedrockRuntimeLinkTree(freshDir, importDir); err != nil {
		t.Fatal(err)
	}
	importConfig := map[string]any{
		"transport": "nethernet", "server-ip": "127.0.0.1", "server-port": 19152,
		"server-portv6": 19154, "server-udp-ports": "19153", "server-name": "NaviServer Bedrock import acceptance",
		"level-name": "NaviAcceptanceImport", "max-players": 1, "online-mode": true,
		"allow-list": false, "enable-lan-visibility": false, "gamemode": "survival", "difficulty": "easy",
	}
	if err = os.WriteFile(filepath.Join(importDir, "server.properties"), bedrockRuntimeProperties(importConfig), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(importDir, "worlds"), 0700); err != nil {
		t.Fatal(err)
	}
	const importMarker = "worlds/navi-import-preserved.txt"
	if err = os.WriteFile(filepath.Join(importDir, filepath.FromSlash(importMarker)), []byte("preserve existing world data\n"), 0600); err != nil {
		t.Fatal(err)
	}
	beforeImportProperties, err := os.ReadFile(filepath.Join(importDir, "server.properties"))
	if err != nil {
		t.Fatal(err)
	}
	imported, err := manager.Provision(context.Background(), serverapi.ProvisionRequest{
		Name: "Bedrock import acceptance", PluginID: bedrock.ID, TypeID: bedrock.ID,
		Version: gameVersion, Configuration: importConfig, InternalImportPath: importDir,
	})
	if err != nil {
		t.Fatalf("import existing BDS through the installed Bedrock package: %v", err)
	}
	serverID = imported.ID
	if imported.FolderName != filepath.Base(importDir) || imported.Version != gameVersion {
		t.Fatalf("unexpected imported instance identity/version: %+v", imported)
	}
	if data, err := os.ReadFile(filepath.Join(importDir, filepath.FromSlash(importMarker))); err != nil || string(data) != "preserve existing world data\n" {
		t.Fatalf("import replaced existing world data: %q %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(importDir, "server.properties")); err != nil || string(data) != string(beforeImportProperties) {
		t.Fatalf("import rewrote existing settings: %v", err)
	}
	var persisted map[string]any
	serverPort, portOK := 0.0, false
	if err = json.Unmarshal(imported.Configuration, &persisted); err == nil {
		serverPort, portOK = persisted["server-port"].(float64)
	}
	if err != nil || !portOK || persisted["transport"] != "nethernet" || persisted["server-ip"] != "127.0.0.1" || serverPort != 19152 || persisted["server-udp-ports"] != "19153" {
		t.Fatalf("imported networking configuration was not retained: %+v %v", persisted, err)
	}

	if err = supervisor.StartServer(serverID); err != nil {
		t.Fatalf("start imported BDS through the core supervisor without Java: %v", err)
	}
	bedrockRuntimeWaitLog(t, supervisor, serverID, "Server started", 5*time.Minute)
	bedrockRuntimeWaitLoopbackTCP(t, 19152, 20*time.Second)
	if udpAddress := bedrockRuntimeProcSocket("udp", 19153); udpAddress != "" && udpAddress != "0100007F" {
		t.Fatalf("configured Bedrock UDP gameplay port is bound outside loopback: %s", udpAddress)
	}
	if bedrockRuntimeProcSocket("udp", 19153) == "" {
		t.Log("UDP gameplay endpoint 127.0.0.1:19153 is configured/reserved; BDS had no idle UDP listener before a client negotiation, which this no-published-port test intentionally does not perform")
	}
	importedBDSPath := filepath.Join(importDir, "bedrock_server")
	gamePIDs := bedrockRuntimeProcessIDs(importedBDSPath)
	if len(gamePIDs) != 1 {
		t.Fatalf("expected one core-supervised BDS process, got %v", gamePIDs)
	}
	active, err := store.GetServerByID(serverID)
	if err != nil || len(active.Endpoints) != 2 || active.Endpoints[0].Protocol != "tcp" || active.Endpoints[0].Port != 19152 || active.Endpoints[1].Protocol != "udp" || active.Endpoints[1].Port != 19153 {
		t.Fatalf("core did not persist the NetherNet TCP/UDP endpoint contract: %+v %v", active, err)
	}
	if conn, err := net.DialTimeout("tcp", "127.0.0.1:19152", 3*time.Second); err != nil {
		t.Fatalf("BDS NetherNet signaling TCP socket unavailable on loopback: %v", err)
	} else {
		_ = conn.Close()
	}
	files, err := manager.ListFiles(serverID, "/")
	if err != nil {
		t.Fatalf("common Bedrock file listing: %v", err)
	}
	fileNames := map[string]bool{}
	for _, file := range files {
		fileNames[file.Name] = true
	}
	if !fileNames["bedrock_server"] || !fileNames["server.properties"] || !fileNames["worlds"] {
		t.Fatalf("common Bedrock file listing omitted runtime/config/world data: %+v", files)
	}
	properties, err := manager.ReadFile(serverID, "/server.properties")
	if err != nil || !strings.Contains(string(properties), "server-udp-ports=19153") || !strings.Contains(string(properties), "server-ip=127.0.0.1") {
		t.Fatalf("common Bedrock file read/configuration path: %v", err)
	}
	stats, err := supervisor.GetServerStats(serverID)
	if err != nil || stats.Disk <= 0 || stats.RAM == 0 {
		t.Fatalf("common live Bedrock CPU/RAM/disk metrics unavailable: %+v %v", stats, err)
	}
	bedrockRuntimeSendAndWaitForOutput(t, supervisor, serverID, "help", "Showing help", 20*time.Second)

	pluginPIDs := bedrockRuntimeProcessIDs(filepath.Join(packageRecord.Directory, manifest.EntryPoint))
	if len(pluginPIDs) != 1 {
		t.Fatalf("expected one actual Bedrock package process, got %v", pluginPIDs)
	}
	host, err := platform.Get(bedrock.ID)
	if err != nil {
		t.Fatal(err)
	}
	pluginProcess, err := os.FindProcess(pluginPIDs[0])
	if err != nil || pluginProcess.Kill() != nil {
		t.Fatalf("kill only the disposable Bedrock adapter process: %v", err)
	}
	if !bedrockRuntimeWaitUntil(10*time.Second, func() bool { return !host.Available() }) || !bedrockRuntimeWaitUntil(30*time.Second, host.Available) {
		t.Fatal("Bedrock package process did not reconnect after its isolated crash")
	}
	if !supervisor.IsRunning(serverID) || !bedrockRuntimeSamePID(gamePIDs, bedrockRuntimeProcessIDs(importedBDSPath)) {
		t.Fatalf("plugin crash stopped or duplicated the game process: before=%v after=%v", gamePIDs, bedrockRuntimeProcessIDs(importedBDSPath))
	}
	if reconnected := bedrockRuntimeProcessIDs(filepath.Join(packageRecord.Directory, manifest.EntryPoint)); len(reconnected) != 1 || reconnected[0] == pluginPIDs[0] {
		t.Fatalf("expected one recovered adapter process distinct from the killed PID: before=%v after=%v", pluginPIDs, reconnected)
	}
	bedrockRuntimeSendAndWaitForOutput(t, supervisor, serverID, "help", "Showing help", 20*time.Second)

	levelDir := filepath.Join(importDir, "worlds", "NaviAcceptanceImport")
	bedrockRuntimeWaitFile(t, filepath.Join(levelDir, "level.dat"), 30*time.Second)
	stopStarted := time.Now()
	if err = supervisor.StopServer(serverID); err != nil || !bedrockRuntimeWaitStopped(supervisor, serverID, 35*time.Second) {
		t.Fatalf("graceful BDS console stop failed: %v", err)
	}
	if time.Since(stopStarted) >= 30*time.Second {
		t.Fatal("BDS stop reached the core's forced-stop fallback instead of exiting from the console command")
	}
	markerPath := filepath.Join(levelDir, "navi-backup-restore-marker.txt")
	if err = os.WriteFile(markerPath, []byte("restored from stopped backup\n"), 0600); err != nil {
		t.Fatal(err)
	}
	backupPath, err := backups.CreateBackup(context.Background(), serverID, "bedrock-package-runtime-acceptance", "acceptance", nil)
	if err != nil {
		t.Fatalf("create common stopped Bedrock backup: %v", err)
	}
	if err = os.WriteFile(markerPath, []byte("mutated after backup\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = backups.RestoreBackup(filepath.Base(backupPath), serverID, "", 0, "", ""); err != nil {
		t.Fatalf("restore through common Bedrock backup service: %v", err)
	}
	if data, err := os.ReadFile(markerPath); err != nil || string(data) != "restored from stopped backup\n" {
		t.Fatalf("stopped Bedrock restore did not recover selected world files: %q %v", data, err)
	}
	if _, err = os.Stat(filepath.Join(importDir, "bedrock_server")); err != nil {
		t.Fatalf("data-only restore removed the native BDS runtime: %v", err)
	}
	if err = supervisor.StartServer(serverID); err != nil {
		t.Fatalf("BDS restart after real package-path backup/restore: %v", err)
	}
	bedrockRuntimeWaitLog(t, supervisor, serverID, "Server started", 5*time.Minute)
	if err = supervisor.StopServer(serverID); err != nil || !bedrockRuntimeWaitStopped(supervisor, serverID, 35*time.Second) {
		t.Fatalf("post-restore BDS stop failed: %v", err)
	}

	t.Logf("Bedrock package acceptance passed: package=%s sha256=%s BDS=%s provider=%s TCP/UDP=127.0.0.1:19152/19153; fresh install/import, no-Java launch, settings/network, console, plugin crash recovery, file/metrics, graceful stop, stopped backup/restore and restart verified; no external client or host port was used", manifest.Version, hex.EncodeToString(digest[:]), gameVersion, providerURL)
}

func bedrockRuntimeProviderVersion(t *testing.T) (string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, bedrock.CatalogURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("query the Bedrock version catalog: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("Bedrock version catalog returned HTTP %d", response.StatusCode)
	}
	var catalog struct {
		Release struct {
			Latest string `json:"latest"`
		} `json:"release"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&catalog); err != nil || catalog.Release.Latest == "" || strings.ContainsAny(catalog.Release.Latest, `/\\`) {
		t.Fatalf("decode Bedrock version catalog: version=%q err=%v", catalog.Release.Latest, err)
	}
	metadataURL := strings.TrimSuffix(bedrock.CatalogURL, "/versions.json") + "/release/" + url.PathEscape(catalog.Release.Latest) + "/metadata.json"
	request, err = http.NewRequestWithContext(ctx, http.MethodGet, metadataURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("query selected Bedrock release metadata: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("Bedrock release metadata returned HTTP %d", response.StatusCode)
	}
	var metadata struct {
		Version string `json:"version"`
		Binary  struct {
			Linux struct {
				URL    string `json:"url"`
				SHA256 string `json:"sha256"`
			} `json:"linux"`
		} `json:"binary"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 32<<10)).Decode(&metadata); err != nil {
		t.Fatalf("decode selected Bedrock release metadata: %v", err)
	}
	parsed, parseErr := url.Parse(metadata.Binary.Linux.URL)
	if parseErr != nil || metadata.Version != catalog.Release.Latest || parsed.Scheme != "https" || (parsed.Hostname() != "www.minecraft.net" && parsed.Hostname() != "minecraft.net") {
		t.Fatalf("Bedrock metadata returned unexpected version or artifact URL: %+v", metadata)
	}
	checksum, checksumErr := hex.DecodeString(metadata.Binary.Linux.SHA256)
	if checksumErr != nil || len(checksum) != sha256.Size {
		t.Fatalf("Bedrock metadata returned invalid SHA-256: %q", metadata.Binary.Linux.SHA256)
	}
	return metadata.Binary.Linux.URL, metadata.Version
}

func releaseServerURL(request *http.Request, path string) string {
	return "http://" + request.Host + path
}

func bedrockRuntimeProperties(configuration map[string]any) []byte {
	keys := []string{"transport", "server-ip", "server-port", "server-portv6", "server-udp-ports", "server-name", "level-name", "max-players", "online-mode", "allow-list", "enable-lan-visibility", "gamemode", "difficulty"}
	var result strings.Builder
	for _, key := range keys {
		fmt.Fprintf(&result, "%s=%v\n", key, configuration[key])
	}
	return []byte(result.String())
}

func bedrockRuntimeLinkTree(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil || relative == "." {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected symlink in installed BDS artifact: %s", path)
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		if err := os.Link(path, target); err == nil {
			return nil
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		defer input.Close()
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(output, input)
		return errors.Join(copyErr, output.Close())
	})
}

func bedrockRuntimeWaitLog(t *testing.T, supervisor *runner.Supervisor, serverID, text string, timeout time.Duration) {
	t.Helper()
	if !bedrockRuntimeWaitUntil(timeout, func() bool {
		for _, message := range supervisor.HubManager.GetHub(serverID).GetHistorySnapshot() {
			if strings.Contains(string(message), text) {
				return true
			}
		}
		return false
	}) {
		t.Fatalf("timed out waiting for BDS console output %q", text)
	}
}

func bedrockRuntimeSendAndWaitForOutput(t *testing.T, supervisor *runner.Supervisor, serverID, command, expected string, timeout time.Duration) {
	t.Helper()
	hub := supervisor.HubManager.GetHub(serverID)
	before := len(hub.GetHistorySnapshot())
	if err := supervisor.SendCommand(serverID, command); err != nil {
		t.Fatalf("send Bedrock console command %q: %v", command, err)
	}
	if !bedrockRuntimeWaitUntil(timeout, func() bool {
		history := hub.GetHistorySnapshot()
		for _, message := range history[before:] {
			if strings.Contains(strings.ToLower(string(message)), strings.ToLower(expected)) {
				return true
			}
		}
		return false
	}) {
		history := hub.GetHistorySnapshot()
		if before > len(history) {
			before = len(history)
		}
		t.Fatalf("timed out waiting for Bedrock console output %q after %q; output since command: %q", expected, command, history[before:])
	}
}

func bedrockRuntimeWaitStopped(supervisor *runner.Supervisor, serverID string, timeout time.Duration) bool {
	return bedrockRuntimeWaitUntil(timeout, func() bool {
		if supervisor.IsRunning(serverID) {
			return false
		}
		record, err := supervisor.Store.GetServerByID(serverID)
		return err == nil && record != nil && record.Status == "STOPPED"
	})
}

func bedrockRuntimeWaitUntil(timeout time.Duration, check func() bool) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return check()
}

func bedrockRuntimeWaitLoopbackTCP(t *testing.T, tcpPort int, timeout time.Duration) {
	t.Helper()
	if !bedrockRuntimeWaitUntil(timeout, func() bool {
		return bedrockRuntimeProcSocket("tcp", tcpPort) == "0100007F"
	}) {
		t.Fatalf("expected loopback-only BDS signaling socket tcp=%d; observed %s", tcpPort, bedrockRuntimeProcSocket("tcp", tcpPort))
	}
}

func bedrockRuntimeProcSocket(protocol string, port int) string {
	path := "/proc/net/tcp"
	if protocol == "udp" {
		path = "/proc/net/udp"
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	wantedPort := strings.ToUpper(strconv.FormatInt(int64(port), 16))
	for _, line := range strings.Split(string(content), "\n")[1:] {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		address := strings.SplitN(fields[1], ":", 2)
		if len(address) == 2 && strings.EqualFold(address[1], wantedPort) {
			return strings.ToUpper(address[0])
		}
	}
	return ""
}

func bedrockRuntimeProcessIDs(executable string) []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var ids []int
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		command, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if err != nil {
			continue
		}
		arguments := strings.Split(string(command), "\x00")
		if len(arguments) > 0 && filepath.Clean(arguments[0]) == filepath.Clean(executable) {
			ids = append(ids, pid)
		}
	}
	return ids
}

func bedrockRuntimeSamePID(before, after []int) bool {
	return len(before) == 1 && len(after) == 1 && before[0] == after[0]
}

func bedrockRuntimeWaitFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	if !bedrockRuntimeWaitUntil(timeout, func() bool {
		info, err := os.Stat(path)
		return err == nil && !info.IsDir()
	}) {
		t.Fatalf("timed out waiting for BDS file %s", path)
	}
}
