package runner

import (
	"context"
	"encoding/json"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/backup"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/recipes"
	"naviserver/internal/storage"
	"naviserver/internal/ws"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func recipeSupervisorFixture(t *testing.T, ready, exitsEarly bool) (*Supervisor, *domain.Server) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Unix executable fixture unavailable")
	}
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	pm, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	recipeStore, err := recipes.NewStore(filepath.Join(root, "recipes"))
	if err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	pm.SetRecipeStore(recipeStore)
	s := NewSupervisor(store, nil, ws.NewHubManager(128), filepath.Join(root, "servers"))
	s.Plugins = pm

	raw, err := os.ReadFile(filepath.Join("..", "recipes", "testdata", "minimal-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	revision, err := recipes.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	document := revision.Document
	document.Platforms = []sdk.Platform{recipes.HostPlatform()}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	property := document.Configuration.Properties["gamePort"]
	property.Default = float64(port)
	document.Configuration.Properties["gamePort"] = property
	document.Execution.Args = nil
	document.Execution.Endpoints = []recipes.Endpoint{
		{Name: "game", Protocol: "tcp", PortVariable: "gamePort"},
		{Name: "query", Protocol: "udp", PortVariable: "gamePort"},
	}
	document.Execution.Readiness.StdoutPattern = "^Server ready$"
	document.Execution.Readiness.TimeoutSeconds = 1
	document.Execution.Stop.TimeoutSeconds = 1
	if exitsEarly {
		document.Execution.Readiness.TimeoutSeconds = 3
	}
	raw, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	revision, err = recipeStore.Import(raw)
	if err != nil {
		t.Fatal(err)
	}

	instanceDir := filepath.Join(s.ServersPath, "recipe-server")
	if err := os.MkdirAll(filepath.Join(instanceDir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n"
	if exitsEarly {
		script += "exit 1\n"
	} else {
		if ready {
			script += "printf 'Server ready\\n'\n"
		}
		script += "while IFS= read -r line; do [ \"$line\" = stop ] && exit 0; done\n"
	}
	if err := os.WriteFile(filepath.Join(instanceDir, "bin", "server"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	configuration := json.RawMessage(`{"gamePort":` + strconv.Itoa(port) + `}`)
	consent, err := json.Marshal([]sdk.ConsentReceipt{{ID: "example-terms", Version: "1", UserID: "admin-1", AcceptedAt: time.Now().UTC().Format(time.RFC3339)}})
	if err != nil {
		t.Fatal(err)
	}
	record := &domain.Server{
		ID: "recipe-server", Name: "Recipe server", FolderName: "recipe-server",
		PluginID: recipes.ProviderID, TypeID: revision.Document.TypeID(),
		RecipeID: revision.Document.ID, RecipeVersion: revision.Document.Version, RecipeDigest: revision.Digest,
		Configuration: configuration, Consent: consent, Status: "STOPPED", CreatedAt: time.Now(),
	}
	if err := store.SaveServer(record); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
		_ = store.Close()
		s.HubManager.RemoveHub(record.ID)
		s.HubManager.RemoveHub("recipe-server-two")
	})
	return s, record
}

func TestRecipeSupervisorRunsPinnedPlanAndSupportsTCPUDPSamePort(t *testing.T) {
	s, record := recipeSupervisorFixture(t, true, false)
	if err := s.StartServer(record.ID); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.Store.GetServerByID(record.ID)
	if err != nil || loaded.Status != "RUNNING" || len(loaded.Endpoints) != 2 || loaded.Endpoints[0].Protocol != "tcp" || loaded.Endpoints[1].Protocol != "udp" || loaded.Endpoints[0].Port != loaded.Endpoints[1].Port {
		t.Fatalf("recipe plan was not supervised with its declared endpoints: %#v err=%v", loaded, err)
	}
	secondDir := filepath.Join(s.ServersPath, "recipe-server-two")
	if err := os.MkdirAll(filepath.Join(secondDir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secondDir, "bin", "server"), []byte("#!/bin/sh\nprintf 'Server ready\\n'\nwhile IFS= read -r line; do [ \"$line\" = stop ] && exit 0; done\n"), 0700); err != nil {
		t.Fatal(err)
	}
	second := *record
	second.ID = "recipe-server-two"
	second.Name = "Second recipe server"
	second.FolderName = "recipe-server-two"
	second.Status = "STOPPED"
	if err := s.Store.SaveServer(&second); err != nil {
		t.Fatal(err)
	}
	if err := s.StartServer(second.ID); err == nil || s.IsRunning(second.ID) {
		t.Fatalf("overlapping TCP endpoint was not rejected: err=%v", err)
	}
	if err := s.StopServer(record.ID); err != nil {
		t.Fatal(err)
	}
	waitPluginCondition(t, func() bool { return !s.IsRunning(record.ID) })
	loaded, err = s.Store.GetServerByID(record.ID)
	if err != nil || loaded.Status != "STOPPED" {
		t.Fatalf("recipe process did not stop cleanly: status=%q err=%v", loaded.Status, err)
	}
}

func TestRecipeSupervisorFailsStartAndRequestsGracefulStopOnReadinessTimeout(t *testing.T) {
	s, record := recipeSupervisorFixture(t, false, false)
	started := time.Now()
	err := s.StartServer(record.ID)
	if err == nil || time.Since(started) < time.Second {
		t.Fatalf("readiness timeout was not reported: elapsed=%s err=%v", time.Since(started), err)
	}
	waitPluginCondition(t, func() bool { return !s.IsRunning(record.ID) })
	loaded, loadErr := s.Store.GetServerByID(record.ID)
	if loadErr != nil || loaded.Status != "STOPPED" {
		t.Fatalf("timed-out recipe was not stopped: status=%q err=%v", loaded.Status, loadErr)
	}
}

func TestRecipeSupervisorFailsWhenProcessExitsBeforeReadiness(t *testing.T) {
	s, record := recipeSupervisorFixture(t, false, true)
	if err := s.StartServer(record.ID); err == nil {
		t.Fatal("early process exit was reported as a successful start")
	}
	waitPluginCondition(t, func() bool { return !s.IsRunning(record.ID) })
	loaded, err := s.Store.GetServerByID(record.ID)
	if err != nil || loaded.Status != "STOPPED" {
		t.Fatalf("early-exit recipe has unexpected status %q: %v", loaded.Status, err)
	}
}

func TestRecipeProviderMetricsAreLimitedToRecipeCapabilitiesAndDescriptors(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("Python Unix executable fixture unavailable")
	}
	s, record := recipeSupervisorFixture(t, true, false)
	raw, err := os.ReadFile(filepath.Join("..", "recipes", "testdata", "provider-v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document recipes.Document
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	document.Platforms = []sdk.Platform{recipes.HostPlatform()}
	raw, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := s.Plugins.ImportRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	metric := sdk.MetricDescriptor{ID: "ticks", Name: "Ticks", Type: "integer", Unit: "tick/s"}
	manifest := sdk.Manifest{
		SchemaVersion: 1, ID: "recipe-tools", Name: "Recipe tools", Version: "1.2.0",
		NaviServerRange: "*", ProtocolMajor: 1, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		EntryPoint: "plugin", Types: []sdk.ServerType{{ID: "recipe-tools.own", Name: "Tools", Configuration: sdk.Schema{Type: "object"}}},
		ProviderBindings: []sdk.TypeBinding{{TypeID: document.TypeID(), RecipeVersionRange: ">=2.0.0 <3.0.0", Capabilities: sdk.Capabilities{Players: true, Metrics: []sdk.MetricDescriptor{metric}}}},
	}
	manifestJSON, _ := json.Marshal(manifest)
	quotedManifest, _ := json.Marshal(string(manifestJSON))
	dir := t.TempDir()
	script := "#!" + python + "\n" + `import json,sys
manifest=json.loads(` + string(quotedManifest) + `)
while True:
    line=sys.stdin.buffer.readline()
    if not line: break
    n=int(line.decode().split(":",1)[1]);sys.stdin.buffer.readline()
    req=json.loads(sys.stdin.buffer.read(n)); method=req["method"]
    result=None
    if method=="handshake": result=manifest
    elif method=="metrics": result={"players":{"online":2,"max":10,"players":[{"name":"Ada","id":"player-1"}]},"additional":{"ticks":20,"undeclared":"must not escape"}}
    out=json.dumps({"jsonrpc":"2.0","id":req["id"],"result":result}).encode()
    sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(out)).encode()+out);sys.stdout.buffer.flush()
`
	if err := os.WriteFile(filepath.Join(dir, "plugin"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Plugins.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	record.RecipeID, record.RecipeVersion, record.RecipeDigest = revision.Document.ID, revision.Document.Version, revision.Digest
	stats := &domain.ServerStats{}
	s.pluginMetrics(record, stats)
	if stats.OnlinePlayers != 2 || stats.MaxPlayers != 10 || len(stats.Players) != 1 || stats.Players[0].Name != "Ada" {
		t.Fatalf("declared player capability was not applied: %#v", stats)
	}
	if len(stats.Additional) != 1 || stats.Additional["ticks"] != float64(20) {
		t.Fatalf("provider metrics exceeded the recipe allowlist: %#v", stats.Additional)
	}
}

func TestRecipeBackupLeaseSerializesStartUntilArchiveFinishes(t *testing.T) {
	s, record := recipeSupervisorFixture(t, true, false)
	backups := backup.NewManager(s.ServersPath, t.TempDir(), s.Store)
	backups.AcquireStopped = s.AcquireStopped
	entered, release := make(chan struct{}), make(chan struct{})
	backups.Policy = func(context.Context, *domain.Server) (backup.BackupSelection, error) {
		return backup.BackupSelection{Before: func(ctx context.Context) error {
			close(entered)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}}, nil
	}
	backupResult := make(chan error, 1)
	go func() {
		_, err := backups.CreateBackup(context.Background(), record.ID, "", "owner", nil)
		backupResult <- err
	}()
	<-entered
	startResult := make(chan error, 1)
	go func() { startResult <- s.StartServer(record.ID) }()
	select {
	case err := <-startResult:
		close(release)
		t.Fatalf("start crossed the backup's stopped lease: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if s.IsRunning(record.ID) {
		close(release)
		t.Fatal("recipe process started during the backup")
	}
	close(release)
	if err := <-backupResult; err != nil {
		t.Fatal(err)
	}
	if err := <-startResult; err != nil {
		t.Fatal(err)
	}
	if err := s.StopServer(record.ID); err != nil {
		t.Fatal(err)
	}
}
