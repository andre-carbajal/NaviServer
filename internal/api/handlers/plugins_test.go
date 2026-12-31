package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"image"
	"image/png"
	"naviserver/internal/backup"
	"naviserver/internal/domain"
	"naviserver/internal/operations"
	"naviserver/internal/plugins"
	gamerecipes "naviserver/internal/recipes"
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
	"testing"
	"time"
)

func pluginHandlerFixture(t *testing.T) (*PluginHandler, *plugins.Host) {
	t.Helper()
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	manager := server.NewManager(filepath.Join(root, "servers"), store)
	pm, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	manager.Plugins = pm
	schema := sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"label": {Type: "string"}, "password": {Type: "string", Secret: true}, "credentials": {Type: "object", Properties: map[string]sdk.Schema{"token": {Type: "string", Secret: true}}}, "port": {Type: "integer", Default: 25565}}}
	manifest := sdk.Manifest{SchemaVersion: 1, ID: "test-plugin", Name: "Test", Version: "1.0.0", NaviServerRange: "*", ProtocolMajor: 1, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: "ui/plugin", PluginConfiguration: &sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"apiKey": {Type: "string", Secret: true}}}, Types: []sdk.ServerType{{ID: "game", Name: "Game", Configuration: schema, PortAllocations: []sdk.PortAllocation{{Name: "game", Protocol: "tcp", ConfigKey: "port", Primary: true}}}}, Operations: []sdk.OperationDescriptor{{Method: "extension.echo", Scope: "server", Permission: "console"}, {Method: "extension.power", Scope: "server", Permission: "power"}, {Method: "extension.global", Scope: "global", Permission: "admin"}, {Method: "create.options", Scope: "create", Permission: "admin"}}, UI: []sdk.UIContribution{{ID: "creation", Title: "Create", Scope: "create", TypeID: "game", Path: "ui/create.html", Operations: []string{"create.options"}}, {ID: "server", Title: "Server", Scope: "server", TypeID: "game", Path: "ui/index.html", Operations: []string{"extension.echo", "extension.power"}}, {ID: "global", Title: "Global", Scope: "global", Path: "ui/global.html", Operations: []string{"extension.global"}}}}
	dir := filepath.Join(root, "package")
	if err = os.MkdirAll(filepath.Join(dir, "ui"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ui/index.html", "ui/global.html", "ui/create.html", "ui/private.key"} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte("private-or-ui"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("Python executable fixture unavailable")
	}
	raw, _ := json.Marshal(manifest)
	quoted, _ := json.Marshal(string(raw))
	script := "#!" + python + "\n" + `import sys,json
manifest=json.loads(` + string(quoted) + `)
while True:
    line=sys.stdin.buffer.readline()
    if not line: break
    n=int(line.decode().split(":",1)[1]);sys.stdin.buffer.readline()
    req=json.loads(sys.stdin.buffer.read(n))
    result=manifest if req["method"]=="handshake" else req.get("params")
    out=json.dumps({"jsonrpc":"2.0","id":req["id"],"result":result}).encode()
    sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(out)).encode()+out);sys.stdout.buffer.flush()
`
	if err = os.WriteFile(filepath.Join(dir, "ui/plugin"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err = pm.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	host, err := pm.Get(manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	for _, id := range []string{"allowed", "denied"} {
		if err = store.SaveServer(&domain.Server{ID: id, Name: id, FolderName: id, PluginID: manifest.ID, TypeID: "game", Status: "STOPPED", Configuration: json.RawMessage(`{"label":"old","password":"top-secret","credentials":{"token":"nested-secret"}}`), CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if err = store.CreateUser(&domain.User{ID: "user", Username: "user", Password: "hash", Role: "user"}); err != nil {
		t.Fatal(err)
	}
	if err = store.SetPermissions([]domain.Permission{{UserID: "user", ServerID: "allowed", CanViewConsole: true, CanControlPower: false}}); err != nil {
		t.Fatal(err)
	}
	supervisor := runner.NewSupervisor(store, ws.NewHubManager(10), manager.ServersPath)
	supervisor.Plugins = pm
	bm := backup.NewManager(manager.ServersPath, filepath.Join(root, "backups"), store)
	bm.AcquireStopped = supervisor.AcquireStopped
	return &PluginHandler{BaseHandler: &BaseHandler{Store: store, Manager: manager, Supervisor: supervisor, BackupManager: bm}}, host
}
func pluginRequest(method, path, body, role string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	return r.WithContext(context.WithValue(r.Context(), domain.UserContextKey, map[string]string{"id": "user", "role": role}))
}

func TestPluginConfigurationSaveKeepsAllocatedPortAndScalarInSync(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	if err := h.Store.SetPortRange(45700, 45701); err != nil {
		t.Fatal(err)
	}
	if err := h.Store.UpdatePluginConfiguration("allowed", json.RawMessage(`{"label":"current","password":"stored-secret","credentials":{"token":"nested-secret"},"port":45700}`)); err != nil {
		t.Fatal(err)
	}
	if err := h.Store.UpdateServerEndpoints("allowed", []sdk.Endpoint{{Name: "game", Protocol: "tcp", Port: 45700}}); err != nil {
		t.Fatal(err)
	}
	get := pluginRequest(http.MethodGet, "/plugin-servers/allowed/configuration", "", "admin")
	get.SetPathValue("id", "allowed")
	getResponse := httptest.NewRecorder()
	h.Configuration(getResponse, get)
	if getResponse.Code != http.StatusOK || !strings.Contains(getResponse.Body.String(), `"configKey":"port"`) {
		t.Fatalf("configuration response omitted allocation metadata: %d %s", getResponse.Code, getResponse.Body.String())
	}
	r := pluginRequest(http.MethodPut, "/plugin-servers/allowed/configuration", `{"revision":1,"configuration":{"label":"edited","port":1234}}`, "admin")
	r.SetPathValue("id", "allowed")
	w := httptest.NewRecorder()
	h.Configuration(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("configuration update failed: %d %s", w.Code, w.Body.String())
	}
	saved, err := h.Store.GetServerByID("allowed")
	if err != nil || saved == nil {
		t.Fatalf("load updated server: %v", err)
	}
	var configuration map[string]any
	if err := json.Unmarshal(saved.Configuration, &configuration); err != nil {
		t.Fatal(err)
	}
	if configuration["port"] != float64(45700) || saved.Port != 45700 || len(saved.Endpoints) != 1 || saved.Endpoints[0].Port != 45700 || saved.ConfigurationRevision != 2 {
		t.Fatalf("configuration, endpoint, and legacy scalar diverged: config=%v server=%+v", configuration, saved)
	}
}

func TestPluginOperationAuthorizationAndContribution(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	for _, tt := range []struct {
		name, body string
		code       int
	}{{"allowed", `{"pluginVersion":"1.0.0","resourcePath":"ui/index.html","contributionId":"server","serverId":"allowed","method":"extension.echo","params":{"message":"hello"}}`, 200}, {"cross-server", `{"pluginVersion":"1.0.0","resourcePath":"ui/index.html","contributionId":"server","serverId":"denied","method":"extension.echo","params":{}}`, 403}, {"power", `{"pluginVersion":"1.0.0","resourcePath":"ui/index.html","contributionId":"server","serverId":"allowed","method":"extension.power","params":{}}`, 403}, {"undeclared", `{"pluginVersion":"1.0.0","resourcePath":"ui/index.html","contributionId":"server","serverId":"allowed","method":"execution.plan","params":{}}`, 403}, {"global", `{"pluginVersion":"1.0.0","resourcePath":"ui/global.html","contributionId":"global","method":"extension.global","params":{}}`, 403}, {"stale-version", `{"pluginVersion":"0.9.0","resourcePath":"ui/index.html","contributionId":"server","serverId":"allowed","method":"extension.echo","params":{}}`, 409}, {"stale-resource", `{"pluginVersion":"1.0.0","resourcePath":"ui/old.html","contributionId":"server","serverId":"allowed","method":"extension.echo","params":{}}`, 409}} {
		t.Run(tt.name, func(t *testing.T) {
			r := pluginRequest("POST", "/plugins/test-plugin/operations", tt.body, "user")
			r.SetPathValue("id", "test-plugin")
			rec := httptest.NewRecorder()
			h.Operations(rec, r)
			if rec.Code != tt.code {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPluginOperationRejectsNestedServerScopeOverride(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	for _, params := range []string{`{"serverId":"denied"}`, `{"nested":{"serverId":"denied"}}`, `{"pluginConfiguration":{"apiKey":"spoof"}}`, `{"permissions":{"canWriteConsole":true}}`, `{"canWriteConsole":true}`} {
		r := pluginRequest("POST", "/plugins/test-plugin/operations", `{"pluginVersion":"1.0.0","resourcePath":"ui/index.html","contributionId":"server","serverId":"allowed","method":"extension.echo","params":`+params+`}`, "user")
		r.SetPathValue("id", "test-plugin")
		rec := httptest.NewRecorder()
		h.Operations(rec, r)
		if rec.Code < 400 {
			t.Fatalf("accepted scope override: %s", rec.Body.String())
		}
	}
}

func TestPluginOperationProvidesServerContextAndConsoleWritePermission(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	callEcho := func(role string) map[string]any {
		r := pluginRequest("POST", "/plugins/test-plugin/operations", `{"pluginVersion":"1.0.0","resourcePath":"ui/index.html","contributionId":"server","serverId":"allowed","method":"extension.echo","params":{"action":"read"}}`, role)
		r.SetPathValue("id", "test-plugin")
		rec := httptest.NewRecorder()
		h.Operations(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for role=%s, got %d %s", role, rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	out := callEcho("user")
	perms, _ := out["permissions"].(map[string]any)
	if out["directory"] == "" || perms == nil || perms["canWriteConsole"] != true {
		t.Fatalf("expected host server context and canWriteConsole=true, got %+v", out)
	}

	if err := h.Store.SetPermissions([]domain.Permission{{UserID: "user", ServerID: "allowed", Permissions: []string{domain.PermConsoleRead}}}); err != nil {
		t.Fatal(err)
	}
	readOnly := callEcho("user")
	readOnlyPerms, _ := readOnly["permissions"].(map[string]any)
	if readOnlyPerms == nil || readOnlyPerms["canWriteConsole"] != false {
		t.Fatalf("expected canWriteConsole=false for console.read user, got %+v", readOnly)
	}
}

func TestPluginOperationRedactsConfiguredSecretsFromUIResults(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	if err := h.Store.UpdatePluginGlobalConfiguration("test-plugin", 0, json.RawMessage(`{"apiKey":"top-secret"}`)); err != nil {
		t.Fatal(err)
	}
	r := pluginRequest("POST", "/plugins/test-plugin/operations", `{"pluginVersion":"1.0.0","resourcePath":"ui/global.html","contributionId":"global","method":"extension.global","params":{"echo":"top-secret"}}`, "admin")
	r.SetPathValue("id", "test-plugin")
	rec := httptest.NewRecorder()
	h.Operations(rec, r)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "top-secret") || !strings.Contains(rec.Body.String(), "[REDACTED]") {
		t.Fatalf("plugin operation leaked configured secret: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPluginOperationFailsClosedWhenProviderIsUnavailable(t *testing.T) {
	h, host := pluginHandlerFixture(t)
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	r := pluginRequest("POST", "/plugins/test-plugin/operations", `{"pluginVersion":"1.0.0","resourcePath":"ui/index.html","contributionId":"server","serverId":"allowed","method":"extension.echo","params":{}}`, "user")
	r.SetPathValue("id", "test-plugin")
	rec := httptest.NewRecorder()
	h.Operations(rec, r)
	if rec.Code != http.StatusConflict || strings.Contains(rec.Body.String(), "plugin host closed") {
		t.Fatalf("unavailable provider did not fail closed: %d %q", rec.Code, rec.Body.String())
	}
}

func TestRecipeProviderOperationsRequireCurrentContributionAndRecipePin(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	recipeStore, err := gamerecipes.NewStore(filepath.Join(t.TempDir(), "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	h.Manager.Plugins.SetRecipeStore(recipeStore)
	raw, err := os.ReadFile(filepath.Join("..", "..", "recipes", "testdata", "provider-v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	revision, err := recipeStore.Import(raw)
	if err != nil {
		t.Fatal(err)
	}
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("Python executable fixture unavailable")
	}
	manifest := sdk.Manifest{
		SchemaVersion: 1, ID: "recipe-tools", Name: "Recipe Tools", Version: "1.2.0",
		NaviServerRange: "*", ProtocolMajor: 1, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: "provider",
		ProviderBindings: []sdk.TypeBinding{{TypeID: revision.Document.TypeID(), RecipeVersionRange: ">=2.0.0 <3.0.0", Capabilities: sdk.Capabilities{Players: true, Addons: true}}},
		Operations:       []sdk.OperationDescriptor{{Method: "extension.read", Scope: "server", Permission: "console"}},
		UI:               []sdk.UIContribution{{ID: "recipe-screen", Title: "Recipe", Scope: "server", TypeID: revision.Document.TypeID(), Path: "ui/recipe.html", RequiresCapabilities: []string{"players"}, Operations: []string{"extension.read"}}},
	}
	dir := t.TempDir()
	if err = os.MkdirAll(filepath.Join(dir, "ui"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "ui", "recipe.html"), []byte("<p>Recipe</p>"), 0600); err != nil {
		t.Fatal(err)
	}
	manifestJSON, _ := json.Marshal(manifest)
	quotedManifest, _ := json.Marshal(string(manifestJSON))
	script := "#!" + python + "\n" + `import json,sys
manifest=json.loads(` + string(quotedManifest) + `)
while True:
    line=sys.stdin.buffer.readline()
    if not line: break
    n=int(line.decode().split(":",1)[1]);sys.stdin.buffer.readline()
    req=json.loads(sys.stdin.buffer.read(n))
    result=manifest if req["method"]=="handshake" else req.get("params")
    out=json.dumps({"jsonrpc":"2.0","id":req["id"],"result":result}).encode()
    sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(out)).encode()+out);sys.stdout.buffer.flush()
`
	if err = os.WriteFile(filepath.Join(dir, "provider"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err = h.Manager.Plugins.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	host, err := h.Manager.Plugins.Get(manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	serverRecord := &domain.Server{ID: "recipe-owned", Name: "Recipe", FolderName: "recipe-owned", PluginID: gamerecipes.ProviderID, TypeID: revision.Document.TypeID(), RecipeID: revision.Document.ID, RecipeVersion: revision.Document.Version, RecipeDigest: revision.Digest, Configuration: json.RawMessage(`{}`), Status: "STOPPED", CreatedAt: time.Now()}
	if err = h.Store.SaveServer(serverRecord); err != nil {
		t.Fatal(err)
	}
	if err = h.Store.SetPermissions([]domain.Permission{{UserID: "user", ServerID: serverRecord.ID, CanViewConsole: true}}); err != nil {
		t.Fatal(err)
	}
	makeRequest := func(pluginVersion, resourcePath string, ref gamerecipes.Ref) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{
			"pluginVersion": pluginVersion, "resourcePath": resourcePath, "contributionId": "recipe-screen",
			"serverId": serverRecord.ID, "method": "extension.read", "params": map[string]any{}, "recipe": ref,
		})
		r := pluginRequest("POST", "/plugins/recipe-tools/operations", string(body), "user")
		r.SetPathValue("id", "recipe-tools")
		response := httptest.NewRecorder()
		h.Operations(response, r)
		return response
	}
	if response := makeRequest(manifest.Version, "ui/recipe.html", revision.Ref()); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"serverId":"recipe-owned"`) {
		t.Fatalf("compatible recipe provider call failed: %d %s", response.Code, response.Body.String())
	}
	addonHandler := &AddonsHandler{BaseHandler: h.BaseHandler}
	addonResult, handled, addonErr := addonHandler.callAddonPlugin(httptest.NewRequest(http.MethodGet, "/", nil), serverRecord.ID, "addons.search", map[string]any{"query": "example"}, false)
	var addonContext map[string]any
	if addonErr != nil || !handled || json.Unmarshal(addonResult, &addonContext) != nil || addonContext["serverId"] != serverRecord.ID || addonContext["query"] != "example" {
		t.Fatalf("recipe-bound addon capability did not use its provider: handled=%v err=%v result=%s", handled, addonErr, addonResult)
	}
	if response := makeRequest("1.1.0", "ui/recipe.html", revision.Ref()); response.Code != http.StatusConflict {
		t.Fatalf("stale plugin version returned %d: %s", response.Code, response.Body.String())
	}
	if response := makeRequest(manifest.Version, "ui/old.html", revision.Ref()); response.Code != http.StatusConflict {
		t.Fatalf("stale contribution resource returned %d: %s", response.Code, response.Body.String())
	}
	wrongPin := revision.Ref()
	wrongPin.Digest = strings.Repeat("0", 64)
	if response := makeRequest(manifest.Version, "ui/recipe.html", wrongPin); response.Code != http.StatusForbidden {
		t.Fatalf("wrong immutable recipe pin returned %d: %s", response.Code, response.Body.String())
	}
}
func TestPluginAssetsExcludeExecutableAndUndeclaredSecrets(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	for _, tt := range []struct {
		path string
		code int
	}{{"ui/index.html", 200}, {"ui/plugin", 404}, {"ui/private.key", 404}, {"../inventory.json", 404}} {
		r := pluginRequest("GET", "/plugin-assets/test-plugin/1.0.0/"+tt.path, "", "user")
		r.SetPathValue("id", "test-plugin")
		r.SetPathValue("version", "1.0.0")
		r.SetPathValue("path", tt.path)
		rec := httptest.NewRecorder()
		h.Assets(rec, r)
		if rec.Code != tt.code {
			t.Fatalf("%s got %d: %s", tt.path, rec.Code, rec.Body.String())
		}
	}
}

func TestPluginIconsServeOnlyDeclaredValidatedPNGs(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	var icon bytes.Buffer
	if err := png.Encode(&icon, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"plugin.png", "type.png", "other.png"} {
		if err := os.WriteFile(filepath.Join(dir, "assets", name), icon.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := sdk.Manifest{SchemaVersion: sdk.SchemaVersion, ProtocolMajor: sdk.ProtocolMajor, ID: "icon-plugin", Name: "Icon Plugin", Version: "1.2.3", EntryPoint: "plugin", Icon: "assets/plugin.png", Types: []sdk.ServerType{{ID: "icon-game", Name: "Icon Game", Icon: "assets/type.png", Configuration: sdk.Schema{Type: "object"}}}}
	if err := h.Manager.Plugins.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	typesResponse := httptest.NewRecorder()
	h.Types(typesResponse, httptest.NewRequest(http.MethodGet, "/server-types", nil))
	var types []plugins.TypeRegistration
	if typesResponse.Code != http.StatusOK || json.Unmarshal(typesResponse.Body.Bytes(), &types) != nil {
		t.Fatalf("server type registry failed: %d %s", typesResponse.Code, typesResponse.Body.String())
	}
	var found *plugins.TypeRegistration
	for i := range types {
		if types[i].TypeID == "icon-game" {
			found = &types[i]
		}
	}
	if found == nil || found.PluginVersion != "1.2.3" || found.Icon != "assets/type.png" {
		t.Fatalf("type icon metadata missing or wrong: %#v", found)
	}
	for _, tc := range []struct {
		path string
		code int
	}{{"assets/plugin.png", http.StatusOK}, {"assets/type.png", http.StatusOK}, {"assets/other.png", http.StatusNotFound}} {
		r := httptest.NewRequest(http.MethodGet, "/plugin-assets/icon-plugin/1.2.3/"+tc.path, nil)
		r.SetPathValue("id", "icon-plugin")
		r.SetPathValue("version", "1.2.3")
		r.SetPathValue("path", tc.path)
		response := httptest.NewRecorder()
		h.Assets(response, r)
		if response.Code != tc.code {
			t.Fatalf("%s returned %d, want %d", tc.path, response.Code, tc.code)
		}
		if tc.code == http.StatusOK && (response.Header().Get("Content-Type") != "image/png" || response.Header().Get("X-Content-Type-Options") != "nosniff" || !bytes.Equal(response.Body.Bytes(), icon.Bytes())) {
			t.Fatalf("unsafe or transformed icon response: headers=%v", response.Header())
		}
	}
}
func TestPluginConfigurationRedactsAndPreservesNestedSecrets(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	r := pluginRequest("GET", "/servers/allowed/configuration", "", "admin")
	r.SetPathValue("id", "allowed")
	rec := httptest.NewRecorder()
	h.Configuration(rec, r)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "top-secret") || strings.Contains(rec.Body.String(), "nested-secret") {
		t.Fatalf("GET leaked secrets: %d %s", rec.Code, rec.Body.String())
	}
	r = pluginRequest("PUT", "/servers/allowed/configuration", `{"configuration":{"label":"new","credentials":{}}}`, "admin")
	r.SetPathValue("id", "allowed")
	rec = httptest.NewRecorder()
	h.Configuration(rec, r)
	if rec.Code != 200 {
		t.Fatalf("PUT %d %s", rec.Code, rec.Body.String())
	}
	record, _ := h.Store.GetServerByID("allowed")
	var values map[string]any
	_ = json.Unmarshal(record.Configuration, &values)
	nested, _ := values["credentials"].(map[string]any)
	if values["password"] != "top-secret" || nested["token"] != "nested-secret" {
		t.Fatalf("omitted secrets erased: %s", record.Configuration)
	}
}
func TestPluginConfigurationRejectsStaleRevision(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	if err := h.Store.UpdatePluginConfiguration("allowed", json.RawMessage(`{"label":"current"}`)); err != nil {
		t.Fatal(err)
	}
	r := pluginRequest("PUT", "/servers/allowed/configuration", `{"revision":0,"configuration":{"label":"stale"}}`, "admin")
	r.SetPathValue("id", "allowed")
	rec := httptest.NewRecorder()
	h.Configuration(rec, r)
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale revision got %d: %s", rec.Code, rec.Body.String())
	}
	record, err := h.Store.GetServerByID("allowed")
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]any
	if err = json.Unmarshal(record.Configuration, &values); err != nil {
		t.Fatal(err)
	}
	if values["label"] != "current" {
		t.Fatalf("stale configuration overwrote current value: %s", record.Configuration)
	}
}
func TestPluginConfigurationRejectsInvalidDirectPayload(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	r := pluginRequest("PUT", "/servers/allowed/configuration", `{"revision":0,"configuration":{"label":42}}`, "admin")
	r.SetPathValue("id", "allowed")
	rec := httptest.NewRecorder()
	h.Configuration(rec, r)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid schema value got %d: %s", rec.Code, rec.Body.String())
	}
	record, err := h.Store.GetServerByID("allowed")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(record.Configuration), `"label":"old"`) {
		t.Fatalf("invalid configuration was persisted: %s", record.Configuration)
	}
}
func TestPluginConfigurationNullDoesNotPanic(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	defer func() {
		if p := recover(); p != nil {
			t.Errorf("null configuration panic: %v", p)
		}
	}()
	r := pluginRequest("PUT", "/servers/allowed/configuration", `{"configuration":null}`, "admin")
	r.SetPathValue("id", "allowed")
	rec := httptest.NewRecorder()
	h.Configuration(rec, r)
	if rec.Code < 400 {
		t.Fatal("null configuration accepted")
	}
}

func TestPluginWideConfigurationRedactsPreservesAndClearsSecrets(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	if err := h.Store.UpdatePluginGlobalConfiguration("test-plugin", 0, json.RawMessage(`{"apiKey":"top-secret"}`)); err != nil {
		t.Fatal(err)
	}
	r := pluginRequest("GET", "/plugins/test-plugin/configuration", "", "admin")
	r.SetPathValue("id", "test-plugin")
	rec := httptest.NewRecorder()
	h.PluginConfiguration(rec, r)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "top-secret") || !strings.Contains(rec.Body.String(), "[REDACTED]") {
		t.Fatalf("secret was not redacted: %d %s", rec.Code, rec.Body.String())
	}
	r = pluginRequest("PUT", "/plugins/test-plugin/configuration", `{"revision":1,"configuration":{}}`, "admin")
	r.SetPathValue("id", "test-plugin")
	rec = httptest.NewRecorder()
	h.PluginConfiguration(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("omitted secret update: %d %s", rec.Code, rec.Body.String())
	}
	configuration, revision, err := h.Store.GetPluginConfiguration("test-plugin")
	if err != nil || revision != 2 || !strings.Contains(string(configuration), "top-secret") {
		t.Fatalf("omitted secret erased: %s revision=%d err=%v", configuration, revision, err)
	}
	r = pluginRequest("PUT", "/plugins/test-plugin/configuration", `{"revision":2,"configuration":{"apiKey":""}}`, "admin")
	r.SetPathValue("id", "test-plugin")
	rec = httptest.NewRecorder()
	h.PluginConfiguration(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("explicit secret clear: %d %s", rec.Code, rec.Body.String())
	}
	configuration, revision, err = h.Store.GetPluginConfiguration("test-plugin")
	if err != nil || revision != 3 || string(configuration) != `{"apiKey":""}` {
		t.Fatalf("explicit clear did not persist: %s revision=%d err=%v", configuration, revision, err)
	}
}

func TestPluginWideConfigurationRejectsInvalidAndStaleWrites(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	for _, test := range []struct {
		body string
		want int
	}{{`{"revision":0,"configuration":{"apiKey":42}}`, http.StatusBadRequest}, {`{"revision":1,"configuration":{}}`, http.StatusConflict}} {
		r := pluginRequest("PUT", "/plugins/test-plugin/configuration", test.body, "admin")
		r.SetPathValue("id", "test-plugin")
		rec := httptest.NewRecorder()
		h.PluginConfiguration(rec, r)
		if rec.Code != test.want {
			t.Fatalf("body %s got %d want %d (%s)", test.body, rec.Code, test.want, rec.Body.String())
		}
	}
}
func TestPluginBackupActiveAcceptedOnlineJob(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	h.BackupManager.OnlineBackupSettleDelay = 0
	if err := h.Store.UpdateStatus("allowed", "RUNNING"); err != nil {
		t.Fatal(err)
	}
	serverHandler := &ServerHandler{BaseHandler: h.BaseHandler}
	r := pluginRequest("POST", "/servers/allowed/backup", `{"name":"backup","requestId":"req"}`, "admin")
	r.SetPathValue("id", "allowed")
	rec := httptest.NewRecorder()
	serverHandler.HandleBackupServer(rec, r)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for online backup, got %d %s", rec.Code, rec.Body.String())
	}
	// Allow async job goroutine to finish before test store closes.
	time.Sleep(100 * time.Millisecond)
}

func TestPluginManagementAsyncReturnsAcceptedJob(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	h.Manager.Jobs = operations.New(context.Background())
	t.Cleanup(h.Manager.Jobs.Close)

	r := pluginRequest(http.MethodPost, "/plugins?async=true", `{"repository":"https://github.com/example/plugin","version":"1.0.0"}`, "admin")
	rec := httptest.NewRecorder()
	h.Management(rec, r)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted for async install, got %d %s", rec.Code, rec.Body.String())
	}
	var accepted map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &accepted); err != nil || accepted["id"] == "" {
		t.Fatalf("expected job id in response, got %s %v", rec.Body.String(), err)
	}
	// Let the background goroutine exit before t.TempDir / store cleanup.
	time.Sleep(100 * time.Millisecond)
}

func TestApplySchemaOverridesUpdatesLabelsAndHidesFields(t *testing.T) {
	props := map[string]sdk.Schema{
		"javaVersion": {Type: "integer", Enum: []any{0, 21}, EnumLabels: map[string]string{"0": "Automatic"}},
		"ram":         {Type: "integer"},
	}
	applySchemaOverrides(props, map[string]any{
		"javaVersion": map[string]any{"enumLabels": map[string]any{"0": "Automatic (Java 25)", "21": "Java 21"}},
	})
	if props["javaVersion"].EnumLabels["0"] != "Automatic (Java 25)" {
		t.Fatalf("expected updated enumLabels, got %+v", props["javaVersion"].EnumLabels)
	}

	applySchemaOverrides(props, map[string]any{
		"javaVersion": map[string]any{"hidden": true},
	})
	if _, exists := props["javaVersion"]; exists {
		t.Fatal("expected hidden javaVersion removed from schema properties")
	}
	if _, exists := props["ram"]; !exists {
		t.Fatal("expected ram preserved")
	}
}

func TestPluginCreationOperationScope(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	for _, tt := range []struct {
		name, body, role string
		code             int
	}{
		{"admin", `{"pluginVersion":"1.0.0","resourcePath":"ui/create.html","contributionId":"creation","method":"create.options","params":{"loader":"fabric"}}`, "admin", 200},
		{"non-admin", `{"pluginVersion":"1.0.0","resourcePath":"ui/create.html","contributionId":"creation","method":"create.options","params":{}}`, "user", 403},
		{"existing-server", `{"pluginVersion":"1.0.0","resourcePath":"ui/create.html","contributionId":"creation","serverId":"allowed","method":"create.options","params":{}}`, "admin", 403},
		{"wrong-screen", `{"pluginVersion":"1.0.0","resourcePath":"ui/global.html","contributionId":"global","method":"create.options","params":{}}`, "admin", 403},
		{"context-injection", `{"pluginVersion":"1.0.0","resourcePath":"ui/create.html","contributionId":"creation","method":"create.options","params":{"nested":{"directory":"/tmp"}}}`, "admin", 400},
		{"consent-injection", `{"pluginVersion":"1.0.0","resourcePath":"ui/create.html","contributionId":"creation","method":"create.options","params":{"consent":[]}}`, "admin", 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := pluginRequest("POST", "/plugins/test-plugin/operations", tt.body, tt.role)
			r.SetPathValue("id", "test-plugin")
			w := httptest.NewRecorder()
			h.Operations(w, r)
			if w.Code != tt.code {
				t.Fatalf("%d: %s", w.Code, w.Body.String())
			}
			if tt.code == 200 {
				var payload map[string]json.RawMessage
				json.Unmarshal(w.Body.Bytes(), &payload)
				if string(payload["typeId"]) != `"game"` || len(payload["serverId"]) != 0 {
					t.Fatalf("unbound context: %s", w.Body.String())
				}
			}
		})
	}
}
