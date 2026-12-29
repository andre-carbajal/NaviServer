package server

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/storage"
)

func newSettingsManagerForTest(t *testing.T) (*Manager, string) {
	t.Helper()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")
	serversPath := filepath.Join(tempDir, "servers")
	store, err := storage.NewGormStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	manager := NewManager(serversPath, store)
	srv := &domain.Server{
		ID:         "srv-1",
		Name:       "Test Server",
		FolderName: "test-server",
		Version:    "1.21.1",
		Port:       25565,
		Status:     "STOPPED",
		CreatedAt:  time.Now(),
	}
	if err := store.SaveServer(srv); err != nil {
		t.Fatalf("failed to save server: %v", err)
	}
	return manager, filepath.Join(serversPath, srv.FolderName)
}

func TestPluginSettingsSynchronizesExecutionConfiguration(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("Unix Python fixture unavailable")
	}
	m, serverRoot := newSettingsManagerForTest(t)
	if err = os.MkdirAll(serverRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(serverRoot, "world.dat"), []byte("preserve"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err = m.Store.MigrateJavaAssociations(); err != nil {
		t.Fatal(err)
	}
	if err = m.Store.UpdatePluginConfiguration("srv-1", json.RawMessage(`{"name":"Old display","loader":"paper","version":"1.21.1","buildVersion":"preserve","ram":2048,"customArgs":"old","javaVersion":8}`)); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	manifest := sdk.Manifest{SchemaVersion: 1, ID: "minecraft-java", Name: "Java", Version: "1.0.0", NaviServerRange: "*", ProtocolMajor: 1, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: "plugin", Types: []sdk.ServerType{{ID: "minecraft-java", Name: "Java", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"ram": {Type: "integer"}, "javaVersion": {Type: "integer"}, "customArgs": {Type: "string"}}}}}}
	b, _ := json.Marshal(manifest)
	quote, _ := json.Marshal(string(b))
	script := "#!" + python + "\n" + `import json,sys
manifest=json.loads(` + string(quote) + `)
while True:
 line=sys.stdin.buffer.readline()
 if not line: break
 n=int(line.decode().split(":",1)[1]);sys.stdin.buffer.readline();r=json.loads(sys.stdin.buffer.read(n))
 result=manifest if r["method"]=="handshake" else None
 out=json.dumps({"jsonrpc":"2.0","id":r["id"],"result":result}).encode()
 sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(out)).encode()+out);sys.stdout.buffer.flush()
`
	os.WriteFile(filepath.Join(dir, "plugin"), []byte(script), 0700)
	pm, err := plugins.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = pm.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	host, _ := pm.Get("minecraft-java")
	t.Cleanup(func() { host.Close() })
	m.Plugins = pm
	leases := 0
	m.AcquireStopped = func(string) (func(), error) { leases++; return func() { leases-- }, nil }
	m.PluginContext = func(srv *domain.Server) sdk.ServerContext {
		return sdk.ServerContext{ServerID: srv.ID, Status: srv.Status, Directory: filepath.Join(m.ServersPath, srv.FolderName)}
	}
	next := map[string]any{"name": "Renamed display", "ram": 4096, "customArgs": "-Xfoo", "javaVersion": 21, "gamemode": "survival", "difficulty": "normal", "maxPlayers": 20, "viewDistance": 10, "simulationDistance": 10}
	if err = m.UpdateServerSettings("srv-1", next); err != nil {
		t.Fatal(err)
	}
	if leases != 0 {
		t.Fatal("lease not released")
	}
	srv, err := m.GetServer("srv-1")
	if err != nil {
		t.Fatal(err)
	}
	var conf map[string]any
	if err = json.Unmarshal(srv.Configuration, &conf); err != nil {
		t.Fatal(err)
	}
	if conf["ram"] != float64(4096) || conf["javaVersion"] != float64(21) || conf["customArgs"] != "-Xfoo" || conf["name"] != nil || conf["buildVersion"] != "preserve" || conf["loader"] != "paper" {
		t.Fatal(conf)
	}
	if srv.Name != "Renamed display" || srv.FolderName != "Renamed_display" {
		t.Fatal(srv)
	}
	if contents, readErr := os.ReadFile(filepath.Join(m.ServersPath, srv.FolderName, "world.dat")); readErr != nil || string(contents) != "preserve" {
		t.Fatalf("plugin settings rename lost instance files: contents=%q err=%v", contents, readErr)
	}
}
