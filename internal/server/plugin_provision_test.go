package server

import (
	"context"
	"encoding/json"
	"errors"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/plugins"
	"naviserver/internal/storage"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPluginProvisionLongCallOperationIdentityAndDefaults(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("python fixture unavailable")
	}
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	pm, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := sdk.Manifest{SchemaVersion: 1, ID: "fixture", Name: "Fixture", Version: "1.0.0", NaviServerRange: "*", ProtocolMajor: 1, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: "plugin", Types: []sdk.ServerType{{ID: "native", Name: "Native", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"port": {Type: "integer", Default: 19132}}}, PortAllocations: []sdk.PortAllocation{{Name: "game", Protocol: "tcp", ConfigKey: "port", Primary: true}}}}}
	raw, _ := json.Marshal(manifest)
	quoted, _ := json.Marshal(string(raw))
	dir := filepath.Join(root, "package")
	os.MkdirAll(dir, 0700)
	script := "#!" + python + "\n" + `import sys,json,time,os
manifest=json.loads(` + string(quoted) + `)
while True:
 line=sys.stdin.buffer.readline()
 if not line:break
 n=int(line.decode().split(":",1)[1]);sys.stdin.buffer.readline();q=json.loads(sys.stdin.buffer.read(n))
 if q["method"]=="handshake":result=manifest
 elif q["method"]=="reconcile":result=None
 else:
  p=q["params"];time.sleep(.08)
  open(os.path.join(p["directory"],"operation"),"w").write(p["operationId"])
  result={"version":"native1","configuration":p["configuration"]}
 out=json.dumps({"jsonrpc":"2.0","id":q["id"],"result":result}).encode();sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(out)).encode()+out);sys.stdout.buffer.flush()
`
	if err = os.WriteFile(filepath.Join(dir, "plugin"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err = pm.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	host, _ := pm.Get("fixture")
	defer host.Close()
	host.RequestTimeout = 10 * time.Millisecond
	manager := NewManager(filepath.Join(root, "servers"), store, nil)
	manager.Plugins = pm
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	record, err := manager.Provision(ctx, ProvisionRequest{Name: "Native", PluginID: "fixture", TypeID: "native", OperationID: "job-identity"})
	if err != nil {
		t.Fatal(err)
	}
	operation, err := os.ReadFile(filepath.Join(manager.ServersPath, record.FolderName, "operation"))
	if err != nil || string(operation) != "job-identity" || record.Port < 25565 || record.Port > 25600 || record.Version != "native1" || len(record.Endpoints) != 1 || record.Endpoints[0].Port != record.Port {
		t.Fatalf("%s %#v %v", operation, record, err)
	}
	override, err := manager.Provision(ctx, ProvisionRequest{
		Name: "Invalid", PluginID: "fixture", TypeID: "native",
		Configuration: map[string]any{"port": "not-a-port"},
	})
	if err != nil || override.Port < 25565 || override.Port > 25600 || len(override.Endpoints) != 1 || override.Endpoints[0].Port != override.Port {
		t.Fatalf("manual core-owned port was not replaced by a consistent allocation: %+v %v", override, err)
	}
	entries, err := os.ReadDir(manager.ServersPath)
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected exactly two successful server directories: %d entries, %v", len(entries), err)
	}
}

func TestPluginProvisionFailureCleansNewStageButPreservesFailedImport(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("python fixture unavailable")
	}
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	pm, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := sdk.Manifest{SchemaVersion: 1, ID: "fixture", Name: "Fixture", Version: "1.0.0", NaviServerRange: "*", ProtocolMajor: 1, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: "plugin", Types: []sdk.ServerType{{ID: "native", Name: "Native", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"mode": {Type: "string"}}}, PortAllocations: []sdk.PortAllocation{}}}}
	manifestJSON, _ := json.Marshal(manifest)
	quotedManifest, _ := json.Marshal(string(manifestJSON))
	dir := filepath.Join(root, "package")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	script := "#!" + python + "\n" + `import json,os,sys,threading
manifest=json.loads(` + string(quotedManifest) + `)
lock=threading.Lock()
active={}
def send(value):
 data=json.dumps(value).encode();
 with lock:sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(data)).encode()+data);sys.stdout.buffer.flush()
def finish_cancelled(q,op):
 active[op].wait()
 send({"jsonrpc":"2.0","id":q["id"],"error":{"code":-32000,"message":"fixture operation cancelled"}})
while True:
 line=sys.stdin.buffer.readline()
 if not line:break
 n=int(line.decode().split(":",1)[1]);sys.stdin.buffer.readline();q=json.loads(sys.stdin.buffer.read(n))
 if q.get("method")=="cancel":
  event=active.get(q.get("params",{}).get("operationId"))
  if event:event.set()
  continue
 if q["method"]=="handshake":
  out={"jsonrpc":"2.0","id":q["id"],"result":manifest}
 elif q["method"]=="provision.install":
  p=q["params"];open(os.path.join(p["directory"],"partial.dat"),"w").write("partial")
  if p["configuration"].get("mode")=="disconnect":
   send({"jsonrpc":"2.0","method":"progress","params":{"operationId":p["operationId"],"percent":60}});time.sleep(30);continue
  if p["configuration"].get("mode")=="cancel":
   op=p["operationId"];active[op]=threading.Event();send({"jsonrpc":"2.0","method":"progress","params":{"operationId":op,"percent":60}});threading.Thread(target=finish_cancelled,args=(q,op),daemon=True).start();continue
  out={"jsonrpc":"2.0","id":q["id"],"error":{"code":-32000,"message":"fixture install failure"}}
 elif q["method"]=="provision.import":
  p=q["params"];open(os.path.join(p["directory"],"partial-import.dat"),"w").write("partial")
  if p["configuration"].get("mode")=="cancel":
   op=p["operationId"];active[op]=threading.Event();send({"jsonrpc":"2.0","method":"progress","params":{"operationId":op,"percent":60}});threading.Thread(target=finish_cancelled,args=(q,op),daemon=True).start();continue
  out={"jsonrpc":"2.0","id":q["id"],"error":{"code":-32000,"message":"fixture import failure"}}
 else:out={"jsonrpc":"2.0","id":q["id"],"result":None}
 send(out)
`
	if err = os.WriteFile(filepath.Join(dir, "plugin"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err = pm.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	host, err := pm.Get(manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	serversPath := filepath.Join(root, "servers")
	manager := NewManager(serversPath, store, nil)
	manager.Plugins = pm
	if _, err = manager.Provision(context.Background(), ProvisionRequest{Name: "New world", PluginID: manifest.ID, TypeID: "native"}); err == nil || !strings.Contains(err.Error(), "fixture install failure") {
		t.Fatalf("expected provider install failure, got %v", err)
	}
	entries, err := os.ReadDir(serversPath)
	if err != nil && !os.IsNotExist(err) || err == nil && len(entries) != 0 {
		t.Fatalf("incomplete installation stage was retained: %#v %v", entries, err)
	}

	importDir := filepath.Join(serversPath, "existing")
	if err = os.MkdirAll(importDir, 0700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(importDir, "server.dat")
	if err = os.WriteFile(original, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = manager.Provision(context.Background(), ProvisionRequest{Name: "Imported", PluginID: manifest.ID, TypeID: "native", InternalImportPath: importDir}); err == nil || !strings.Contains(err.Error(), "fixture import failure") {
		t.Fatalf("expected provider import failure, got %v", err)
	}
	if got, err := os.ReadFile(original); err != nil || string(got) != "original" {
		t.Fatalf("failed import altered original files: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(importDir, "partial-import.dat")); err != nil {
		t.Fatalf("partial import was unexpectedly deleted: %v", err)
	}

	progress := make(chan sdk.Progress, 2)
	host.Progress = func(value sdk.Progress) { progress <- value }
	for _, tc := range []struct {
		id, importPath string
	}{
		{id: "cancel-install"},
		{id: "cancel-import", importPath: importDir},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func(tc struct{ id, importPath string }) {
			_, err := manager.Provision(ctx, ProvisionRequest{Name: "Cancelled", PluginID: manifest.ID, TypeID: "native", Configuration: map[string]any{"mode": "cancel"}, InternalImportPath: tc.importPath, OperationID: tc.id})
			done <- err
		}(tc)
		select {
		case event := <-progress:
			if event.OperationID != tc.id {
				t.Fatalf("unexpected progress identity %q", event.OperationID)
			}
		case <-time.After(time.Second):
			cancel()
			t.Fatalf("%s did not emit correlated progress", tc.id)
		}
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("%s returned %v", tc.id, err)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s did not finish after acknowledged cancellation", tc.id)
		}
		if tc.importPath == "" {
			entries, err := os.ReadDir(serversPath)
			if err != nil && !os.IsNotExist(err) || err == nil && len(entries) != 1 {
				t.Fatalf("cancelled install left a staging directory: %#v %v", entries, err)
			}
		} else if got, err := os.ReadFile(original); err != nil || string(got) != "original" {
			t.Fatalf("cancelled import removed the existing file: %q %v", got, err)
		}
	}
	servers, err := store.ListServers()
	if err != nil || len(servers) != 0 {
		t.Fatalf("failed/cancelled provisioning published a server: %#v %v", servers, err)
	}

	disconnected := make(chan error, 1)
	go func() {
		_, err := manager.Provision(context.Background(), ProvisionRequest{
			Name: "Disconnected install", PluginID: manifest.ID, TypeID: "native",
			Configuration: map[string]any{"mode": "disconnect"}, OperationID: "disconnect-install",
		})
		disconnected <- err
	}()
	select {
	case event := <-progress:
		if event.OperationID != "disconnect-install" || event.Percent != 60 {
			t.Fatalf("unexpected disconnect progress: %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("disconnecting install did not emit correlated progress")
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-disconnected:
		if !errors.Is(err, sdk.ErrDisconnected) {
			t.Fatalf("disconnecting install returned %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("install did not resolve after provider disconnect")
	}
	entries, err = os.ReadDir(serversPath)
	if err != nil || len(entries) != 1 || entries[0].Name() != "existing" {
		t.Fatalf("disconnected install retained its owned stage: %#v %v", entries, err)
	}
	servers, err = store.ListServers()
	if err != nil || len(servers) != 0 {
		t.Fatalf("disconnected install published a server: %#v %v", servers, err)
	}
}
