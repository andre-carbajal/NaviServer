package handlers

import (
	"context"
	"encoding/json"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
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
	"testing"
	"time"
)

func addonPluginFixture(t *testing.T) (*AddonsHandler, *domain.Server) {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("Python executable fixture unavailable")
	}
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	pm, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "adapter")
	os.MkdirAll(dir, 0700)
	manifest := sdk.Manifest{SchemaVersion: 1, ID: "fixture", Name: "Fixture", Version: "1.0.0", NaviServerRange: "*", ProtocolMajor: 1, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: "plugin", PluginConfiguration: &sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"curseforgeKey": {Type: "string", Secret: true}}}, Types: []sdk.ServerType{{ID: "fixture-game", Name: "Fixture", Configuration: sdk.Schema{Type: "object"}, Capabilities: sdk.Capabilities{Addons: true}}}}
	b, _ := json.Marshal(manifest)
	quoted, _ := json.Marshal(string(b))
	script := "#!" + python + "\n" + `import json,sys
manifest=json.loads(` + string(quoted) + `)
while True:
 line=sys.stdin.buffer.readline()
 if not line: break
 n=int(line.decode().split(":",1)[1]);sys.stdin.buffer.readline();r=json.loads(sys.stdin.buffer.read(n))
 result=manifest if r["method"]=="handshake" else r.get("params",{})
 out=json.dumps({"jsonrpc":"2.0","id":r["id"],"result":result}).encode()
 sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(out)).encode()+out);sys.stdout.buffer.flush()
`
	os.WriteFile(filepath.Join(dir, "plugin"), []byte(script), 0700)
	if err = pm.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	host, _ := pm.Get("fixture")
	t.Cleanup(func() { host.Close() })
	srv := &domain.Server{ID: "owned", Name: "Owned", FolderName: "owned", PluginID: "fixture", TypeID: "fixture-game", Loader: "paper", Status: "STOPPED", Port: 25565, CreatedAt: time.Now()}
	if err = store.SaveServer(srv); err != nil {
		t.Fatal(err)
	}
	manager := server.NewManager(filepath.Join(root, "servers"), store, nil)
	manager.Plugins = pm
	sup := runner.NewSupervisor(store, nil, ws.NewHubManager(32), manager.ServersPath)
	sup.Plugins = pm
	return &AddonsHandler{BaseHandler: &BaseHandler{Manager: manager, Supervisor: sup, Store: store}}, srv
}
func TestAddonBridgeAuthoritativeContext(t *testing.T) {
	h, srv := addonPluginFixture(t)
	if err := h.Store.UpdatePluginGlobalConfiguration("fixture", 0, json.RawMessage(`{"curseforgeKey":"trusted-secret"}`)); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	handled := h.pluginAddons(w, r, srv.ID, "addons.search", map[string]any{"query": "fixture", "serverId": "other", "directory": "/etc", "status": "RUNNING", "curseforgeKey": "untrusted"}, http.StatusOK, false)
	if !handled || w.Code != 200 {
		t.Fatalf("%v %d %s", handled, w.Code, w.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	pluginConfiguration, _ := got["pluginConfiguration"].(map[string]any)
	if got["serverId"] != "owned" || got["status"] != "STOPPED" || got["directory"] == "/etc" || got["curseforgeKey"] != nil || pluginConfiguration["curseforgeKey"] != "trusted-secret" {
		t.Fatal(got)
	}
}
func TestAddonBridgeMutationRejectsRunning(t *testing.T) {
	h, srv := addonPluginFixture(t)
	srv.Status = "RUNNING"
	if err := h.Store.UpdateStatus(srv.ID, srv.Status); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.pluginAddons(w, httptest.NewRequest(http.MethodPost, "/", nil), srv.ID, "addons.delete", map[string]any{"addonId": "fixture"}, 204, true)
	if w.Code != http.StatusConflict {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
func TestAddonBridgePreservesAuthorization(t *testing.T) {
	h, srv := addonPluginFixture(t)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.SetPathValue("id", srv.ID)
	w := httptest.NewRecorder()
	h.HandleListAddons(w, r)
	if w.Code != 403 {
		t.Fatalf("%d", w.Code)
	}
	r = r.WithContext(context.WithValue(r.Context(), domain.UserContextKey, map[string]string{"id": "admin", "role": "admin"}))
	w = httptest.NewRecorder()
	h.HandleListAddons(w, r)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
