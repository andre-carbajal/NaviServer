package runner

import (
	"context"
	"encoding/json"
	"errors"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/containerexec"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"naviserver/internal/ws"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func pluginSupervisorFixture(t *testing.T) (*Supervisor, *plugins.Host) {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("Python Unix executable fixture unavailable")
	}
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	pm, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "fixture")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := sdk.Manifest{SchemaVersion: 1, ID: "fixture", Name: "Fixture", Version: "1.0.0", NaviServerRange: "*", ProtocolMajor: 1, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: "plugin", Types: []sdk.ServerType{{ID: "fixture-game", Name: "Fixture game", Configuration: sdk.Schema{Type: "object"}}}}
	manifestJSON, _ := json.Marshal(manifest)
	quotedManifest, _ := json.Marshal(string(manifestJSON))
	quotedPython, _ := json.Marshal(python)
	script := "#!" + python + "\n" + `import os,sys,json
manifest=json.loads(` + string(quotedManifest) + `)
python=` + string(quotedPython) + `
game="import sys,os; print(\"ready:%s\"%os.getpid(),flush=True); [(print(\"echo:\"+line.strip(),flush=True),sys.exit(0) if line.strip()==\"stop\" else None) for line in sys.stdin]"
while True:
    line=sys.stdin.buffer.readline()
    if not line: break
    n=int(line.decode().split(":",1)[1]);sys.stdin.buffer.readline()
    req=json.loads(sys.stdin.buffer.read(n)); method=req["method"]; params=req.get("params")
    if method=="crash": os._exit(7)
    result=None
    if method=="handshake": result=manifest
    elif method=="reconcile":
        with open("reconciliations","a") as f: f.write(json.dumps(params)+"\n")
    elif method=="execution.plan":
        with open("plans","a") as f: f.write(params["serverId"]+"\n")
        result=params.get("configuration",{}).get("containerPlan")
        if result is None: result={"executable":python,"args":["-u","-c",game],"directory":params["directory"],"endpoints":[],"stop":{"command":"stop","timeoutSeconds":2}}
    elif method=="pid": result=os.getpid()
    out=json.dumps({"jsonrpc":"2.0","id":req["id"],"result":result}).encode()
    sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(out)).encode()+out);sys.stdout.buffer.flush()
`
	if err = os.WriteFile(filepath.Join(dir, "plugin"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err = pm.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	h, err := pm.Get(manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSupervisor(store, nil, ws.NewHubManager(128), filepath.Join(root, "servers"))
	s.Plugins = pm
	for _, id := range []string{"one", "two"} {
		if err = os.MkdirAll(filepath.Join(s.ServersPath, id), 0700); err != nil {
			t.Fatal(err)
		}
		if err = store.SaveServer(&domain.Server{ID: id, Name: id, FolderName: id, PluginID: manifest.ID, TypeID: "fixture-game", Configuration: json.RawMessage(`{}`), Status: "STOPPED", CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	h.Contexts = func() []sdk.ServerContext {
		servers, _ := store.ListServers()
		contexts := []sdk.ServerContext{}
		for i := range servers {
			contexts = append(contexts, s.Context(&servers[i]))
		}
		return contexts
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
		_ = h.Close()
		s.HubManager.RemoveHub("one")
		s.HubManager.RemoveHub("two")
	})
	return s, h
}

func TestServerContextIncludesOwningPluginConfiguration(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.UpdatePluginGlobalConfiguration("minecraft-java", 0, json.RawMessage(`{"curseforgeKey":"secret"}`)); err != nil {
		t.Fatal(err)
	}
	supervisor := NewSupervisor(store, nil, ws.NewHubManager(10), t.TempDir())
	context := supervisor.Context(&domain.Server{ID: "java", PluginID: "minecraft-java", Configuration: json.RawMessage(`{}`)})
	if context.PluginConfiguration["curseforgeKey"] != "secret" {
		t.Fatalf("plugin configuration missing from context: %#v", context.PluginConfiguration)
	}
}

func TestPluginStartRejectsExecutionPlanThatDisagreesWithSavedAllocation(t *testing.T) {
	s, host := pluginSupervisorFixture(t)
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	updateFixtureScript(t, filepath.Join(host.Directory, host.Manifest.EntryPoint), func(script string) string {
		return strings.Replace(script, `"endpoints":[]`, `"endpoints":[{"name":"game","protocol":"tcp","port":`+strconv.Itoa(port)+`}]`, 1)
	})
	if err := s.Store.UpdateServerEndpoints("one", []sdk.Endpoint{{Name: "game", Protocol: "tcp", Port: 1}}); err != nil {
		t.Fatal(err)
	}
	record, err := s.Store.GetServerByID("one")
	if err != nil || record == nil {
		t.Fatalf("load server: %v", err)
	}
	if _, err := s.pluginCommand(record, filepath.Join(s.ServersPath, record.FolderName)); err == nil || !strings.Contains(err.Error(), "persisted allocation") {
		t.Fatalf("start plan mismatch was accepted: %v", err)
	}
	saved, err := s.Store.GetServerByID("one")
	if err != nil || saved == nil || saved.Port != 1 || len(saved.Endpoints) != 1 || saved.Endpoints[0].Port != 1 {
		t.Fatalf("failed start silently replaced the allocation: %+v %v", saved, err)
	}
}

func waitPluginCondition(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not reached")
}
func logContains(s *Supervisor, id, text string) bool {
	for _, line := range s.HubManager.GetHub(id).GetHistorySnapshot() {
		if strings.Contains(string(line), text) {
			return true
		}
	}
	return false
}

func TestConsoleHistorySurvivesStopAndReconnectWithinConfiguredLimit(t *testing.T) {
	s, _ := pluginSupervisorFixture(t)
	s.HubManager.SetDefaultHistorySize(2)
	if err := s.StartServer("one"); err != nil {
		t.Fatal(err)
	}
	waitPluginCondition(t, func() bool { return logContains(s, "one", "ready:") })
	if err := s.SendCommand("one", "before-stop"); err != nil {
		t.Fatal(err)
	}
	waitPluginCondition(t, func() bool { return logContains(s, "one", "echo:before-stop") })
	if err := s.StopServer("one"); err != nil {
		t.Fatal(err)
	}
	waitPluginCondition(t, func() bool {
		serverRecord, err := s.Store.GetServerByID("one")
		return err == nil && serverRecord.Status == "STOPPED" && !s.IsRunning("one") && logContains(s, "one", "echo:stop")
	})

	// The hub snapshot is exactly what a later WebSocket connection replays.
	history := s.HubManager.GetHub("one").GetHistorySnapshot()
	if len(history) != 2 {
		t.Fatalf("stopped history has %d entries, want the configured limit of 2", len(history))
	}
	if !logContains(s, "one", "echo:before-stop") || !logContains(s, "one", "echo:stop") {
		t.Fatalf("stopped/reconnect history lost the final run output: %q", history)
	}
}

func TestPluginSupervisorTwoGamesSurviveCrashAndReconcile(t *testing.T) {
	s, h := pluginSupervisorFixture(t)
	for _, id := range []string{"one", "two"} {
		if err := s.StartServer(id); err != nil {
			t.Fatal(err)
		}
		waitPluginCondition(t, func() bool { return logContains(s, id, "ready:") })
	}
	s.mu.Lock()
	originalOne, originalTwo := s.processes["one"], s.processes["two"]
	s.mu.Unlock()
	var oldPID int
	if err := h.Call(context.Background(), "pid", nil, &oldPID); err != nil {
		t.Fatal(err)
	}
	if err := h.Call(context.Background(), "crash", nil, nil); err == nil {
		t.Fatal("expected interrupted crash call")
	}
	waitPluginCondition(t, func() bool { return h.Available() })
	var newPID int
	if err := h.Call(context.Background(), "pid", nil, &newPID); err != nil || newPID == oldPID {
		t.Fatalf("reconnection: %v %d/%d", err, oldPID, newPID)
	}
	s.mu.Lock()
	same := s.processes["one"] == originalOne && s.processes["two"] == originalTwo
	s.mu.Unlock()
	if !same {
		t.Fatal("original game process handles replaced")
	}
	for _, id := range []string{"one", "two"} {
		if !s.IsRunning(id) || !logContains(s, id, "ready:") {
			t.Fatal("game or logs lost")
		}
		if err := s.SendCommand(id, "after-recovery"); err != nil {
			t.Fatal(err)
		}
		waitPluginCondition(t, func() bool { return logContains(s, id, "echo:after-recovery") })
	}
	b, err := os.ReadFile(filepath.Join(h.Directory, "plans"))
	if err != nil || len(strings.Fields(string(b))) != 2 {
		t.Fatalf("execution plans replayed: %q %v", b, err)
	}
	b, err = os.ReadFile(filepath.Join(h.Directory, "reconciliations"))
	if err != nil || strings.Count(string(b), "\n") < 2 {
		t.Fatalf("reconcile missing %s %v", b, err)
	}
	for _, id := range []string{"one", "two"} {
		if err := s.StopServer(id); err != nil {
			t.Fatal(err)
		}
		if !s.waitForServerToStop(id, 3*time.Second) {
			t.Fatal("cached stop failed")
		}
	}
}

func TestPluginContainerPlanIsValidatedAndNeverFallsBackToHostProcess(t *testing.T) {
	t.Run("valid-container-plan-fails-closed-without-a-configured-test-runtime", func(t *testing.T) {
		s, _ := pluginSupervisorFixture(t)
		// An empty engine is deliberately injected so this test cannot touch the
		// host's Podman service or any real container.
		s.containerEngine = &containerexec.Engine{}
		record, err := s.Store.GetServerByID("one")
		if err != nil || record == nil {
			t.Fatalf("load server: %v", err)
		}
		record.Configuration = containerPlanJSON(t)
		if err := s.Store.UpdatePluginConfiguration("one", record.Configuration); err != nil {
			t.Fatal(err)
		}
		if err := s.StartServer("one"); !errors.Is(err, containerexec.ErrUnsupported) {
			t.Fatalf("start error = %v, want fail-closed unsupported-runtime error", err)
		}
		if s.IsRunning("one") {
			t.Fatal("container plan launched as a native host process")
		}
	})

	t.Run("mixed-container-and-host-fields-are-rejected", func(t *testing.T) {
		s, _ := pluginSupervisorFixture(t)
		record, err := s.Store.GetServerByID("one")
		if err != nil || record == nil {
			t.Fatalf("load server: %v", err)
		}
		record.Configuration = json.RawMessage(`{"containerPlan":{"executable":"/bin/true","container":{"image":"docker.io/library/game","imageDigest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","dataMount":"/srv","uid":1000,"gid":1000,"runtime":{"command":["/srv/start"]},"endpoints":[{"name":"game","protocol":"tcp","hostPort":25565,"containerPort":25565}],"limits":{"cpuCores":2,"memoryBytes":1073741824,"pids":256}},"stop":{"command":"stop","timeoutSeconds":30}}}`)
		if err := s.Store.UpdatePluginConfiguration("one", record.Configuration); err != nil {
			t.Fatal(err)
		}
		if err := s.StartServer("one"); err == nil || !strings.Contains(err.Error(), "native host execution fields") {
			t.Fatalf("start error = %v, want mixed-plan rejection", err)
		}
		if s.IsRunning("one") {
			t.Fatal("mixed plan launched as a native host process")
		}
	})

	t.Run("unknown-container-option-is-rejected", func(t *testing.T) {
		s, _ := pluginSupervisorFixture(t)
		raw := json.RawMessage(`{"containerPlan":{"container":{"image":"docker.io/library/game","imageDigest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","dataMount":"/srv","uid":1000,"gid":1000,"runtime":{"command":["/srv/start"]},"endpoints":[{"name":"game","protocol":"tcp","hostPort":25565,"containerPort":25565}],"limits":{"cpuCores":2,"memoryBytes":1073741824,"pids":256},"privileged":true},"stop":{"command":"stop","timeoutSeconds":30}}}`)
		if err := s.Store.UpdatePluginConfiguration("one", raw); err != nil {
			t.Fatal(err)
		}
		if err := s.StartServer("one"); err == nil || !strings.Contains(err.Error(), "unknown field") {
			t.Fatalf("start error = %v, want unknown-option rejection", err)
		}
		if s.IsRunning("one") {
			t.Fatal("unknown plan launched as a native host process")
		}
	})
}

func TestConfiguredSupervisorRequiresJavaEULABeforePluginExecutionPlan(t *testing.T) {
	s, host := pluginSupervisorFixture(t)
	record, err := s.Store.GetServerByID("one")
	if err != nil {
		t.Fatal(err)
	}
	record.TypeID = "minecraft-java"
	record.Loader = "vanilla"
	record.Consent = json.RawMessage(`[{"id":"minecraft-eula","version":"current","userId":"creator","acceptedAt":"2026-11-02T00:00:00Z"}]`)
	if err = s.Store.DeleteServer(record.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.Store.SaveServer(record); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(s.ServersPath, record.ID, "eula.txt"), []byte("eula=false\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err = s.StartServer(record.ID); !errors.Is(err, server.ErrJavaEULARequired) {
		t.Fatalf("configured Java start error = %v, want EULA-required", err)
	}
	if s.IsRunning(record.ID) {
		t.Fatal("configured Java process started before EULA acceptance")
	}
	if _, err = os.Stat(filepath.Join(host.Directory, "plans")); !os.IsNotExist(err) {
		t.Fatalf("plugin execution plan ran before EULA acceptance: stat error=%v", err)
	}
	if err = os.WriteFile(filepath.Join(s.ServersPath, record.ID, "eula.txt"), []byte("eula=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = s.StartServer(record.ID); err != nil {
		t.Fatalf("configured Java start rejected accepted EULA: %v", err)
	}
	if plans, err := os.ReadFile(filepath.Join(host.Directory, "plans")); err != nil || strings.TrimSpace(string(plans)) != record.ID {
		t.Fatalf("accepted EULA did not reach the execution plan: %q err=%v", plans, err)
	}
}
func TestPluginSupervisorConcurrentStartsOnlyLaunchOnce(t *testing.T) {
	s, h := pluginSupervisorFixture(t)
	gate := make(chan struct{})
	results := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); <-gate; results <- s.StartServer("one") }()
	}
	close(gate)
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("got %d successful starts", success)
	}
	b, err := os.ReadFile(filepath.Join(h.Directory, "plans"))
	if err != nil || strings.TrimSpace(string(b)) != "one" {
		t.Fatalf("duplicate launch plans: %q %v", b, err)
	}
}

func TestConfiguredPluginSupervisorRejectsUnassociatedServer(t *testing.T) {
	s, h := pluginSupervisorFixture(t)
	record := &domain.Server{ID: "legacy", Name: "Legacy", FolderName: "legacy", Loader: "vanilla", Version: "1.21.1", RAM: 2048, Port: 25565, Status: "STOPPED", CreatedAt: time.Now()}
	if err := os.MkdirAll(filepath.Join(s.ServersPath, record.FolderName), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.SaveServer(record); err != nil {
		t.Fatal(err)
	}
	if err := s.StartServer(record.ID); err == nil || !strings.Contains(err.Error(), "not associated") {
		t.Fatalf("unassociated server did not fail closed: %v", err)
	}
	if s.IsRunning(record.ID) {
		t.Fatal("unassociated server started through legacy runner")
	}
	if _, err := os.Stat(filepath.Join(h.Directory, "plans")); !os.IsNotExist(err) {
		t.Fatalf("unassociated server reached plugin execution plan: %v", err)
	}
}

func TestPluginSupervisorStoppedLeaseBlocksStart(t *testing.T) {
	s, _ := pluginSupervisorFixture(t)
	release, err := s.AcquireStopped("one")
	if err != nil {
		t.Fatal(err)
	}
	requested := make(chan struct{})
	result := make(chan error, 1)
	go func() { close(requested); result <- s.StartServer("one") }()
	<-requested
	select {
	case err := <-result:
		release()
		t.Fatalf("start crossed stopped lease: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if s.IsRunning("one") {
		release()
		t.Fatal("game started under lease")
	}
	release()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("start remained blocked after release")
	}
	if release, err := s.AcquireStopped("one"); err == nil {
		release()
		t.Fatal("live server accepted stopped lease")
	}
}
