package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/backup"
	"naviserver/internal/domain"
	"naviserver/internal/loader"
	"naviserver/internal/operations"
	"naviserver/internal/plugins"
	"naviserver/internal/server"
	"naviserver/internal/storage"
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

type fakeVersionLoader struct {
	fail bool
}

func (l fakeVersionLoader) Load(options loader.LoaderOptions, destDir string, progressChan chan<- domain.ProgressEvent) (string, error) {
	if err := os.WriteFile(filepath.Join(destDir, "server.jar"), []byte("updated"), 0644); err != nil {
		return "", err
	}
	if l.fail {
		return "", fmt.Errorf("fake loader failure")
	}
	return options.MCVersion, nil
}

func (l fakeVersionLoader) GetSupportedVersions(options loader.LoaderOptions) ([]string, error) {
	return []string{"1.21.1", "1.21.2"}, nil
}

func (l fakeVersionLoader) GetMetadata(options loader.LoaderOptions) (*loader.LoaderMetadata, error) {
	return &loader.LoaderMetadata{MinecraftVersions: []string{"1.21.1", "1.21.2"}}, nil
}

func newVersionUpdateHandler(t *testing.T, failLoader bool) (*ServerHandler, *storage.GormStore, string, string) {
	t.Helper()

	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")
	serversPath := filepath.Join(tempDir, "servers")
	backupsPath := filepath.Join(tempDir, "backups")

	store, err := storage.NewGormStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	restore := loader.RegisterLoaderForTest("test-loader", func() loader.ServerLoader {
		return fakeVersionLoader{fail: failLoader}
	})
	t.Cleanup(restore)

	srv := &domain.Server{
		ID:         "srv-1",
		Name:       "Test Server",
		FolderName: "test-server",
		Version:    "1.21.1",
		Loader:     "test-loader",
		Port:       25565,
		RAM:        4096,
		Status:     "STOPPED",
		CreatedAt:  time.Now(),
	}
	if err := store.SaveServer(srv); err != nil {
		t.Fatalf("failed to save server: %v", err)
	}

	serverDir := filepath.Join(serversPath, srv.FolderName)
	if err := os.MkdirAll(serverDir, 0755); err != nil {
		t.Fatalf("failed to create server dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "server.jar"), []byte("original"), 0644); err != nil {
		t.Fatalf("failed to write server jar: %v", err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "server.properties"), []byte("server-port=25565\n"), 0644); err != nil {
		t.Fatalf("failed to write server properties: %v", err)
	}

	manager := server.NewManager(serversPath, store, nil)
	backupManager := backup.NewManager(serversPath, backupsPath, store)
	handler := &ServerHandler{
		BaseHandler: &BaseHandler{
			Manager:       manager,
			Store:         store,
			BackupManager: backupManager,
		},
	}
	return handler, store, serverDir, backupsPath
}

func TestHandleUpdateServerVersionCreatesBackupAndUpdatesVersion(t *testing.T) {
	handler, store, serverDir, backupsPath := newVersionUpdateHandler(t, false)

	raw, _ := json.Marshal(map[string]string{"version": "1.21.2"})
	req := httptest.NewRequest(http.MethodPost, "/servers/srv-1/version-update", bytes.NewReader(raw))
	req.SetPathValue("id", "srv-1")
	rec := httptest.NewRecorder()

	handler.HandleUpdateServerVersion(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d (%s)", http.StatusOK, rec.Code, rec.Body.String())
	}

	updated, err := store.GetServerByID("srv-1")
	if err != nil {
		t.Fatalf("failed to reload server: %v", err)
	}
	if updated.Version != "1.21.2" {
		t.Fatalf("expected version 1.21.2, got %s", updated.Version)
	}
	jar, _ := os.ReadFile(filepath.Join(serverDir, "server.jar"))
	if string(jar) != "updated" {
		t.Fatalf("expected updated jar, got %q", string(jar))
	}
	backups, err := os.ReadDir(backupsPath)
	if err != nil {
		t.Fatalf("failed to read backups: %v", err)
	}
	if len(backups) != 1 || !strings.Contains(backups[0].Name(), "pre-update-Test_Server-1.21.1-to-1.21.2") {
		t.Fatalf("expected pre-update backup, got %#v", backups)
	}
}

func TestHandleUpdateServerVersionRestoresBackupWhenLoaderFails(t *testing.T) {
	handler, store, serverDir, _ := newVersionUpdateHandler(t, true)

	raw, _ := json.Marshal(map[string]string{"version": "1.21.2"})
	req := httptest.NewRequest(http.MethodPost, "/servers/srv-1/version-update", bytes.NewReader(raw))
	req.SetPathValue("id", "srv-1")
	rec := httptest.NewRecorder()

	handler.HandleUpdateServerVersion(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d (%s)", http.StatusInternalServerError, rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "restored backup") {
		t.Fatalf("expected restore message, got %s", rec.Body.String())
	}

	updated, err := store.GetServerByID("srv-1")
	if err != nil {
		t.Fatalf("failed to reload server: %v", err)
	}
	if updated.Version != "1.21.1" {
		t.Fatalf("expected version to remain 1.21.1, got %s", updated.Version)
	}
	jar, _ := os.ReadFile(filepath.Join(serverDir, "server.jar"))
	if string(jar) != "original" {
		t.Fatalf("expected restored jar, got %q", string(jar))
	}
}

func TestHandleUpdateServerVersionConflictWhenRunningWithoutBackupManager(t *testing.T) {
	handler, store, _ := newTestServerHandler(t)
	srv := saveTestServer(t, store, "RUNNING")

	raw, _ := json.Marshal(map[string]string{"version": "1.21.2"})
	req := httptest.NewRequest(http.MethodPost, "/servers/srv-1/version-update", bytes.NewReader(raw))
	req.SetPathValue("id", srv.ID)
	rec := httptest.NewRecorder()

	handler.HandleUpdateServerVersion(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d (%s)", http.StatusConflict, rec.Code, rec.Body.String())
	}
}

func TestRecipeRevisionUpdateIsDeniedBeforeCreatingBackup(t *testing.T) {
	handler, store, _, backupsPath := newVersionUpdateHandler(t, false)
	record := &domain.Server{ID: "recipe-server", Name: "Pinned recipe", FolderName: "recipe-server", PluginID: "game-recipes", TypeID: "recipe.example", RecipeID: "example", RecipeVersion: "1.0.0", RecipeDigest: "digest", Version: "1.0.0", Status: "STOPPED", CreatedAt: time.Now()}
	if err := store.SaveServer(record); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]string{"version": "2.0.0"})
	req := httptest.NewRequest(http.MethodPost, "/servers/recipe-server/version-update", bytes.NewReader(raw))
	req.SetPathValue("id", record.ID)
	response := httptest.NewRecorder()
	handler.HandleUpdateServerVersion(response, req)
	if response.Code != http.StatusConflict {
		t.Fatalf("recipe version update should be rejected: %d %s", response.Code, response.Body.String())
	}
	if _, err := handler.Manager.ApplyServerVersionUpdate(record.ID, "2.0.0"); err == nil {
		t.Fatal("direct recipe update bypassed the immutable-pin guard")
	}
	backups, err := os.ReadDir(backupsPath)
	if err != nil && !os.IsNotExist(err) || err == nil && len(backups) != 0 {
		t.Fatalf("unsupported recipe update created a backup: %#v %v", backups, err)
	}
	loaded, err := store.GetServerByID(record.ID)
	if err != nil || loaded.RecipeVersion != "1.0.0" || loaded.RecipeDigest != "digest" {
		t.Fatalf("recipe pin changed after rejected update: %#v %v", loaded, err)
	}
}

func newPluginVersionUpdateHandler(t *testing.T, mode string) (*ServerHandler, *storage.GormStore, string, *operations.Registry) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Python protocol fixture requires a POSIX host")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python protocol fixture unavailable")
	}
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	resetLoader := loader.RegisterLoaderForTest("test-loader", func() loader.ServerLoader { return fakeVersionLoader{} })
	t.Cleanup(resetLoader)
	serverRoot := filepath.Join(root, "servers")
	manager := server.NewManager(serverRoot, store, nil)
	manager.AcquireStopped = func(string) (func(), error) { return func() {}, nil }
	manager.PluginContext = func(record *domain.Server) sdk.ServerContext {
		configuration := map[string]any{}
		_ = json.Unmarshal(record.Configuration, &configuration)
		return sdk.ServerContext{ServerID: record.ID, TypeID: record.TypeID, Directory: filepath.Join(serverRoot, record.FolderName), Version: record.Version, Loader: record.Loader, Status: record.Status, Configuration: configuration}
	}
	pluginManager, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := sdk.Manifest{SchemaVersion: 1, ID: "minecraft-java", Name: "Fixture Java", Version: "1.0.0", NaviServerRange: "*", ProtocolMajor: 1, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: "plugin", Types: []sdk.ServerType{{ID: "java", Name: "Java", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"mode": {Type: "string"}}}}}}
	manifestData, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	quotedManifest, _ := json.Marshal(string(manifestData))
	packageDir := filepath.Join(root, "package")
	if err = os.MkdirAll(packageDir, 0700); err != nil {
		t.Fatal(err)
	}
	program := "#!" + python + "\n" + `import json,os,sys,threading
manifest=json.loads(` + string(quotedManifest) + `)
lock=threading.Lock()
active={}
def send(value):
 data=json.dumps(value,separators=(',',':')).encode()
 with lock:
  sys.stdout.buffer.write(('Content-Length: %d\r\n\r\n'%len(data)).encode()+data)
  sys.stdout.buffer.flush()
def update(req):
 p=req['params']; op=p['operationId']; path=os.path.join(p['directory'],'server.jar')
 open(path,'w').write('partial-update')
 send({'jsonrpc':'2.0','method':'progress','params':{'operationId':op,'percent':68,'message':'provider detail'}})
 if p['configuration'].get('mode')=='cancel':
  active[op].wait(10)
  open(path,'w').write('write-after-cancel-notification')
 send({'jsonrpc':'2.0','id':req['id'],'error':{'code':-32000,'message':'fixture update failure'}})
while True:
 line=sys.stdin.buffer.readline()
 if not line: break
 n=int(line.decode().split(':',1)[1]); sys.stdin.buffer.readline(); q=json.loads(sys.stdin.buffer.read(n))
 method=q.get('method')
 if method=='cancel':
  event=active.get(q.get('params',{}).get('operationId'))
  if event: event.set()
  continue
 if method=='handshake': result=manifest
 elif method=='reconcile': result=None
 elif method=='provision.update':
  active[q['params']['operationId']]=threading.Event()
  threading.Thread(target=update,args=(q,),daemon=True).start()
  continue
 else: result=None
 data=json.dumps({'jsonrpc':'2.0','id':q['id'],'result':result}).encode()
 with lock:
  sys.stdout.buffer.write(('Content-Length: %d\r\n\r\n'%len(data)).encode()+data)
  sys.stdout.buffer.flush()
`
	if err = os.WriteFile(filepath.Join(packageDir, "plugin"), []byte(program), 0700); err != nil {
		t.Fatal(err)
	}
	if err = pluginManager.RegisterBuiltin(manifest, packageDir); err != nil {
		t.Fatal(err)
	}
	host, err := pluginManager.Get(manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	manager.Plugins = pluginManager
	registry := operations.New(context.Background())
	t.Cleanup(registry.Close)
	host.Progress = registry.Progress
	manager.Jobs = registry
	backupManager := backup.NewManager(serverRoot, filepath.Join(root, "backups"), store)
	backupManager.AcquireStopped = manager.AcquireStopped
	serverDir := filepath.Join(serverRoot, "plugin-java")
	if err = os.MkdirAll(serverDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(serverDir, "server.jar"), []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	configuration, _ := json.Marshal(map[string]string{"mode": mode})
	record := &domain.Server{ID: "plugin-srv", Name: "Plugin Server", FolderName: "plugin-java", PluginID: manifest.ID, TypeID: "java", Loader: "test-loader", Version: "1.21.1", Status: "STOPPED", Configuration: configuration, CreatedAt: time.Now()}
	if err = store.SaveServer(record); err != nil {
		t.Fatal(err)
	}
	handler := &ServerHandler{BaseHandler: &BaseHandler{Manager: manager, Store: store, BackupManager: backupManager}}
	t.Cleanup(func() { _ = host.Close() })
	return handler, store, serverDir, registry
}

func TestPluginVersionUpdateFailureRestoresPartialDataAndCancellationWaitsForProvider(t *testing.T) {
	for _, mode := range []string{"fail", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			handler, store, serverDir, registry := newPluginVersionUpdateHandler(t, mode)
			request := func(version, requestID string, includeDependencies bool) *httptest.ResponseRecorder {
				body, _ := json.Marshal(map[string]any{"version": version, "requestId": requestID, "includeDependencies": includeDependencies})
				r := httptest.NewRequest(http.MethodPost, "/servers/plugin-srv/version-update", bytes.NewReader(body))
				r.SetPathValue("id", "plugin-srv")
				r = r.WithContext(context.WithValue(r.Context(), domain.UserContextKey, map[string]string{"id": "admin", "role": "admin"}))
				w := httptest.NewRecorder()
				handler.HandleUpdateServerVersion(w, r)
				return w
			}
			first := request("1.21.2", "update-retry", true)
			if first.Code != http.StatusAccepted {
				t.Fatalf("expected async acceptance, got %d %s", first.Code, first.Body.String())
			}
			var accepted map[string]string
			if err := json.Unmarshal(first.Body.Bytes(), &accepted); err != nil || accepted["id"] == "" {
				t.Fatalf("missing operation identity: %s %v", first.Body.String(), err)
			}
			duplicate := request("1.21.2", "update-retry", true)
			var reused map[string]string
			if duplicate.Code != http.StatusAccepted || json.Unmarshal(duplicate.Body.Bytes(), &reused) != nil || reused["id"] != accepted["id"] {
				t.Fatalf("idempotent retry did not reuse job: %d %s", duplicate.Code, duplicate.Body.String())
			}
			if changed := request("1.21.2", "update-retry", false); changed.Code != http.StatusConflict {
				t.Fatalf("mutated request reused idempotency key: %d %s", changed.Code, changed.Body.String())
			}
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				job, _ := registry.Get(accepted["id"])
				if job != nil && job.Progress >= 68 {
					break
				}
				time.Sleep(time.Millisecond)
			}
			job, _ := registry.Get(accepted["id"])
			if job == nil || job.Progress < 68 {
				t.Fatalf("provider progress was not correlated: %+v", job)
			}
			if mode == "cancel" {
				pluginsHandler := &PluginHandler{BaseHandler: &BaseHandler{Manager: handler.Manager}}
				r := httptest.NewRequest(http.MethodDelete, "/plugin-jobs/"+job.ID, nil)
				r.SetPathValue("id", job.ID)
				r = r.WithContext(context.WithValue(r.Context(), domain.UserContextKey, map[string]string{"id": "admin", "role": "admin"}))
				w := httptest.NewRecorder()
				pluginsHandler.Job(w, r)
				if w.Code != http.StatusAccepted {
					t.Fatalf("cancellation was not accepted: %d %s", w.Code, w.Body.String())
				}
			}
			wantState := "failed"
			if mode == "cancel" {
				wantState = "cancelled"
			}
			deadline = time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				job, _ = registry.Get(accepted["id"])
				if job != nil && job.State == wantState {
					break
				}
				time.Sleep(time.Millisecond)
			}
			job, _ = registry.Get(accepted["id"])
			if job == nil || job.State != wantState {
				t.Fatalf("unexpected terminal result: %+v", job)
			}
			result, ok := job.Result.(map[string]any)
			if !ok || result["restored"] != true {
				t.Fatalf("pre-update backup was not reported restored: %#v", job.Result)
			}
			contents, err := os.ReadFile(filepath.Join(serverDir, "server.jar"))
			if err != nil || string(contents) != "original" {
				t.Fatalf("partial provider data survived reconciliation: %q %v", contents, err)
			}
			updated, err := store.GetServerByID("plugin-srv")
			if err != nil || updated.Version != "1.21.1" {
				t.Fatalf("failed/cancelled update changed version: %+v %v", updated, err)
			}
		})
	}
}

func TestPluginVersionUpdateDoesNotInjectUnknownVersionIntoStrictConfiguration(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Python protocol fixture requires a POSIX host")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python protocol fixture unavailable")
	}
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	serverRoot := filepath.Join(root, "servers")
	manager := server.NewManager(serverRoot, store, nil)
	manager.AcquireStopped = func(string) (func(), error) { return func() {}, nil }
	manager.PluginContext = func(record *domain.Server) sdk.ServerContext {
		configuration := map[string]any{}
		_ = json.Unmarshal(record.Configuration, &configuration)
		return sdk.ServerContext{
			ServerID:      record.ID,
			TypeID:        record.TypeID,
			Directory:     filepath.Join(serverRoot, record.FolderName),
			Version:       record.Version,
			Status:        record.Status,
			Configuration: configuration,
		}
	}
	pluginManager, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := sdk.Manifest{
		SchemaVersion:   1,
		ID:              "minecraft-bedrock",
		Name:            "Fixture Bedrock",
		Version:         "1.0.0",
		NaviServerRange: "*",
		ProtocolMajor:   1,
		Platforms:       []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		EntryPoint:      "plugin",
		Types: []sdk.ServerType{{
			ID:            "minecraft-bedrock",
			Name:          "Minecraft Bedrock",
			Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"transport": {Type: "string"}}},
		}},
	}
	manifestData, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	quotedManifest, _ := json.Marshal(string(manifestData))
	packageDir := filepath.Join(root, "package")
	if err = os.MkdirAll(packageDir, 0700); err != nil {
		t.Fatal(err)
	}
	program := "#!" + python + "\n" + `import json,sys
manifest=json.loads(` + string(quotedManifest) + `)
while True:
 line=sys.stdin.buffer.readline()
 if not line: break
 n=int(line.decode().split(':',1)[1]); sys.stdin.buffer.readline(); q=json.loads(sys.stdin.buffer.read(n))
 method=q.get('method')
 if method=='handshake': result=manifest
 elif method=='reconcile': result=None
 elif method=='create.options': result={'versions':['1.26.71','1.26.65']}
 elif method=='provision.update':
  cfg=q['params'].get('configuration') or {}
  if 'version' in cfg:
   err={'jsonrpc':'2.0','id':q['id'],'error':{'code':-32000,'message':'unsupported Bedrock setting version'}}
   data=json.dumps(err,separators=(',',':')).encode()
   sys.stdout.buffer.write(('Content-Length: %d\r\n\r\n'%len(data)).encode()+data)
   sys.stdout.buffer.flush()
   continue
  result={'version':q['params']['version'],'configuration':cfg}
 else: result=None
 data=json.dumps({'jsonrpc':'2.0','id':q['id'],'result':result}).encode()
 sys.stdout.buffer.write(('Content-Length: %d\r\n\r\n'%len(data)).encode()+data)
 sys.stdout.buffer.flush()
`
	if err = os.WriteFile(filepath.Join(packageDir, "plugin"), []byte(program), 0700); err != nil {
		t.Fatal(err)
	}
	if err = pluginManager.RegisterBuiltin(manifest, packageDir); err != nil {
		t.Fatal(err)
	}
	host, err := pluginManager.Get(manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	manager.Plugins = pluginManager
	registry := operations.New(context.Background())
	t.Cleanup(registry.Close)
	manager.Jobs = registry
	backupManager := backup.NewManager(serverRoot, filepath.Join(root, "backups"), store)
	backupManager.AcquireStopped = manager.AcquireStopped
	serverDir := filepath.Join(serverRoot, "bedrock-srv")
	if err = os.MkdirAll(serverDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(serverDir, "bedrock_server"), []byte("1.26.65"), 0700); err != nil {
		t.Fatal(err)
	}
	configuration, _ := json.Marshal(map[string]string{"transport": "nethernet"})
	record := &domain.Server{
		ID:            "bedrock-srv",
		Name:          "Bedrock Server",
		FolderName:    "bedrock-srv",
		PluginID:      manifest.ID,
		TypeID:        "minecraft-bedrock",
		Version:       "1.26.65",
		Status:        "STOPPED",
		Configuration: configuration,
		CreatedAt:     time.Now(),
	}
	if err = store.SaveServer(record); err != nil {
		t.Fatal(err)
	}
	handler := &ServerHandler{BaseHandler: &BaseHandler{Manager: manager, Store: store, BackupManager: backupManager}}

	body, _ := json.Marshal(map[string]any{"version": "1.26.71", "requestId": "bedrock-update-1", "includeDependencies": false})
	req := httptest.NewRequest(http.MethodPost, "/servers/bedrock-srv/version-update", bytes.NewReader(body))
	req.SetPathValue("id", "bedrock-srv")
	req = req.WithContext(context.WithValue(req.Context(), domain.UserContextKey, map[string]string{"id": "admin", "role": "admin"}))
	rec := httptest.NewRecorder()
	handler.HandleUpdateServerVersion(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected async acceptance, got %d %s", rec.Code, rec.Body.String())
	}
	var accepted map[string]string
	if err = json.Unmarshal(rec.Body.Bytes(), &accepted); err != nil || accepted["id"] == "" {
		t.Fatalf("missing operation id: %s %v", rec.Body.String(), err)
	}
	deadline := time.Now().Add(3 * time.Second)
	var job *operations.Job
	for time.Now().Before(deadline) {
		job, _ = registry.Get(accepted["id"])
		if job != nil && job.State != "running" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if job == nil || job.State != "succeeded" {
		t.Fatalf("expected Bedrock version update to succeed without unknown version setting, got %+v", job)
	}
	updated, err := store.GetServerByID("bedrock-srv")
	if err != nil || updated.Version != "1.26.71" {
		t.Fatalf("expected updated version 1.26.71, got %+v %v", updated, err)
	}
	var savedConf map[string]any
	if err = json.Unmarshal(updated.Configuration, &savedConf); err != nil {
		t.Fatal(err)
	}
	if _, leaked := savedConf["version"]; leaked {
		t.Fatalf("unexpected version key persisted in Bedrock configuration: %+v", savedConf)
	}
}
