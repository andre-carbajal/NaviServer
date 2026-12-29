package plugins_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"io"
	"naviserver/internal/backup"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/runner"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"naviserver/internal/ws"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func lifecyclePackage(t *testing.T, manifest sdk.Manifest, marker, release string) []byte {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("Unix Python fixture required")
	}
	manifestJSON, _ := json.Marshal(manifest)
	quotedManifest, _ := json.Marshal(string(manifestJSON))
	quotedMarker, _ := json.Marshal(marker)
	quotedRelease, _ := json.Marshal(release)
	script := "#!" + python + "\n" + `import json,os,sys,time
manifest=json.loads(` + string(quotedManifest) + `)
marker=` + string(quotedMarker) + `
release=` + string(quotedRelease) + `
while True:
    line=sys.stdin.buffer.readline()
    if not line: break
    length=int(line.decode().split(":",1)[1]); sys.stdin.buffer.readline()
    request=json.loads(sys.stdin.buffer.read(length)); method=request["method"]
    if method=="handshake": result=manifest
    else:
        if method=="settings.apply" and not os.path.exists(release):
            open(marker,"w").write("entered")
            while not os.path.exists(release): time.sleep(0.005)
            open(release,"w").write("done")
        result={}
    body=json.dumps({"jsonrpc":"2.0","id":request["id"],"result":result}).encode()
    sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(body)).encode()+body); sys.stdout.buffer.flush()
`
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	for name, content := range map[string][]byte{"manifest.json": manifestJSON, "plugin": []byte(script)} {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0700)
		writer, err := z.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = writer.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
}

func TestStoppedBackupAndConfigurationSerializeWithPluginUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Python executable fixture requires a Unix host")
	}
	root := t.TempDir()
	pluginRoot := filepath.Join(root, "plugins")
	serversRoot := filepath.Join(root, "servers")
	backupRoot := filepath.Join(root, "backups")
	marker := filepath.Join(root, "settings-entered")
	release := filepath.Join(root, "settings-release")
	manifest := func(version string) sdk.Manifest {
		return sdk.Manifest{SchemaVersion: 1, ProtocolMajor: sdk.ProtocolMajor, ID: "fixture", Name: "Fixture", Version: version, NaviServerRange: "*", EntryPoint: "plugin", Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, Types: []sdk.ServerType{{ID: "game", Name: "Game", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"ram": {Type: "integer"}, "javaVersion": {Type: "integer"}, "customArgs": {Type: "string"}}}}}}
	}
	packages := map[string][]byte{}
	for _, version := range []string{"2.0.0", "3.0.0"} {
		packages[version] = lifecyclePackage(t, manifest(version), marker, release)
	}
	providerResponses := make(chan string, 4)
	var provider *httptest.Server
	provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if after, ok := strings.CutPrefix(r.URL.Path, "/repos/owner/repository/releases/tags/"); ok {
			version := after
			name := "fixture_" + version + "_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"
			_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": version, "assets": []map[string]string{{"name": name, "url": provider.URL + "/package/" + version}, {"name": name + ".sha256", "url": provider.URL + "/checksum/" + version}}})
			return
		}
		for _, kind := range []string{"package", "checksum"} {
			prefix := "/" + kind + "/"
			if after, ok := strings.CutPrefix(r.URL.Path, prefix); ok {
				version := after
				payload, ok := packages[version]
				if !ok {
					http.NotFound(w, r)
					return
				}
				if kind == "package" {
					_, _ = w.Write(payload)
				} else {
					digest := sha256.Sum256(payload)
					_, _ = fmt.Fprint(w, hex.EncodeToString(digest[:]))
					providerResponses <- version
				}
				return
			}
		}
		http.NotFound(w, r)
	}))
	defer provider.Close()
	oldDir := filepath.Join(pluginRoot, "packages", "fixture", "1.0.0")
	if err := os.MkdirAll(oldDir, 0700); err != nil {
		t.Fatal(err)
	}
	oldManifest := manifest("1.0.0")
	oldJSON, _ := json.Marshal(oldManifest)
	if err := os.WriteFile(filepath.Join(oldDir, "manifest.json"), oldJSON, 0600); err != nil {
		t.Fatal(err)
	}
	oldScript := lifecyclePackage(t, oldManifest, marker, release)
	oldArchive, err := zip.NewReader(bytes.NewReader(oldScript), int64(len(oldScript)))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range oldArchive.File {
		if entry.Name != "plugin" {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
		if err = os.WriteFile(filepath.Join(oldDir, "plugin"), content, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.MkdirAll(serversRoot, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	serverRecord := &domain.Server{ID: "fixture-server", Name: "Fixture", FolderName: "fixture-server", PluginID: "fixture", TypeID: "game", Configuration: json.RawMessage(`{"port":19132,"ram":2048,"javaVersion":21,"customArgs":""}`), Version: "1.0.0", Port: 19132, Status: "STOPPED", CreatedAt: time.Now()}
	if err = store.SaveServer(serverRecord); err != nil {
		t.Fatal(err)
	}
	serverDir := filepath.Join(serversRoot, serverRecord.FolderName)
	if err = os.MkdirAll(serverDir, 0700); err != nil {
		t.Fatal(err)
	}
	world := filepath.Join(serverDir, "world.dat")
	if err = os.WriteFile(world, []byte("world remains stopped"), 0600); err != nil {
		t.Fatal(err)
	}
	initialInventory, _ := json.Marshal(map[string]any{"records": map[string]any{"fixture": map[string]any{"manifest": oldManifest, "source": "https://github.com/owner/repository", "version": "1.0.0", "status": "installed", "updatePolicy": map[string]any{"automatic": false, "intervalHours": 24}, "directory": oldDir}}, "removed": map[string]bool{}})
	if err = os.MkdirAll(pluginRoot, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(pluginRoot, "inventory.json"), initialInventory, 0600); err != nil {
		t.Fatal(err)
	}
	pluginManager, err := plugins.NewManager(pluginRoot)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if host, err := pluginManager.Get("fixture"); err == nil {
			_ = host.Close()
		}
	})
	pluginManager.APIBase = provider.URL
	pluginManager.Client = provider.Client()
	supervisor := runner.NewSupervisor(store, ws.NewHubManager(10), serversRoot)
	supervisor.Plugins = pluginManager
	var statefulOperation atomic.Bool
	guardCalls := make(chan bool, 4)
	pluginManager.CanUpdate = func(id string) error {
		guardCalls <- statefulOperation.Load()
		associated, err := store.ServersForPlugin(id)
		if err != nil {
			return err
		}
		for _, record := range associated {
			if record.Status != "STOPPED" || supervisor.IsRunning(record.ID) {
				return errors.New("server is not stopped")
			}
		}
		if statefulOperation.Load() {
			return errors.New("stateful operation is active")
		}
		return nil
	}
	acquireStopped := func(id string) (func(), error) {
		unlock, err := supervisor.AcquireStopped(id)
		if err != nil {
			return nil, err
		}
		statefulOperation.Store(true)
		return func() { statefulOperation.Store(false); unlock() }, nil
	}

	backups := backup.NewManager(serversRoot, backupRoot, store)
	backups.AcquireStopped = acquireStopped
	backupEntered, backupRelease := make(chan struct{}), make(chan struct{})
	backups.Policy = func(context.Context, *domain.Server) (backup.BackupSelection, error) {
		close(backupEntered)
		<-backupRelease
		return backup.BackupSelection{}, nil
	}
	backupDone := make(chan error, 1)
	go func() {
		_, err := backups.CreateBackup(context.Background(), serverRecord.ID, "race", "test", nil)
		backupDone <- err
	}()
	select {
	case <-backupEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("backup did not enter its plugin-scoped policy")
	}
	updateDone := make(chan error, 1)
	go func() { _, err := pluginManager.Update(context.Background(), "fixture", "2.0.0"); updateDone <- err }()
	select {
	case version := <-providerResponses:
		if version != "2.0.0" {
			t.Fatalf("unexpected package downloaded: %s", version)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("update provider fixture did not respond")
	}
	select {
	case active := <-guardCalls:
		t.Fatalf("update crossed backup lease while operation active=%t", active)
	case <-time.After(100 * time.Millisecond):
	}
	close(backupRelease)
	if err = <-backupDone; err != nil {
		t.Fatal(err)
	}
	select {
	case active := <-guardCalls:
		if active {
			t.Fatal("update guard ran before backup released its lease")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("update did not continue after backup completed")
	}
	if err = <-updateDone; err != nil {
		t.Fatalf("update after backup failed: %v", err)
	}
	if record := pluginManager.List()[0]; record.Version != "2.0.0" {
		t.Fatalf("update did not activate after backup: %+v", record)
	}

	serverManager := server.NewManager(serversRoot, store)
	serverManager.Plugins = pluginManager
	serverManager.AcquireStopped = acquireStopped
	serverManager.PluginContext = supervisor.Context
	settingsDone := make(chan error, 1)
	go func() {
		settingsDone <- serverManager.UpdateServerSettings(serverRecord.ID, map[string]any{"name": "Fixture", "ram": 4096, "customArgs": "", "javaVersion": 21, "gamemode": "survival", "difficulty": "easy", "maxPlayers": 20, "viewDistance": 10, "simulationDistance": 10})
	}()
	waitForFile(t, marker)
	updateDone = make(chan error, 1)
	go func() { _, err := pluginManager.Update(context.Background(), "fixture", "3.0.0"); updateDone <- err }()
	select {
	case version := <-providerResponses:
		if version != "3.0.0" {
			t.Fatalf("unexpected package downloaded: %s", version)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("configuration race update provider fixture did not respond")
	}
	select {
	case active := <-guardCalls:
		t.Fatalf("update crossed settings lease while operation active=%t", active)
	case <-time.After(100 * time.Millisecond):
	}
	if err = os.WriteFile(release, []byte("continue"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = <-settingsDone; err != nil {
		t.Fatalf("settings update failed: %v", err)
	}
	select {
	case active := <-guardCalls:
		if active {
			t.Fatal("update guard ran before settings operation released its lease")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("update did not continue after settings completed")
	}
	if err = <-updateDone; err != nil {
		t.Fatalf("update after settings failed: %v", err)
	}
	if record := pluginManager.List()[0]; record.Version != "3.0.0" {
		t.Fatalf("update did not activate after settings: %+v", record)
	}
	current, err := store.GetServerByID(serverRecord.ID)
	var currentCfg map[string]any
	if err == nil && current != nil {
		_ = json.Unmarshal(current.Configuration, &currentCfg)
	}
	if err != nil || current == nil || current.Status != "STOPPED" || currentCfg["ram"] != float64(4096) {
		t.Fatalf("server lifecycle/configuration changed unexpectedly: %+v cfg=%v %v", current, currentCfg, err)
	}
	if associated, err := store.ServersForPlugin("fixture"); err != nil || len(associated) != 1 || associated[0].ID != serverRecord.ID {
		t.Fatalf("server association was lost: %+v %v", associated, err)
	}
	if worldBytes, err := os.ReadFile(world); err != nil || string(worldBytes) != "world remains stopped" {
		t.Fatalf("world data changed during plugin maintenance: %q %v", worldBytes, err)
	}
}
