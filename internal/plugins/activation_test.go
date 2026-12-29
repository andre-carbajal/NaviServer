package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/recipes"
)

func activationPackage(t *testing.T, version, pidFile, dataFile string, fail bool) []byte {
	t.Helper()
	manifest := sdk.Manifest{SchemaVersion: 1, ProtocolMajor: 1, ID: "activation", Name: "Activation", Version: version, NaviServerRange: "*", EntryPoint: "plugin", Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, Types: []sdk.ServerType{{ID: "game", Name: "Game", Configuration: sdk.Schema{Type: "object"}}}}
	return activationPackageManifest(t, manifest, pidFile, dataFile, fail)
}

func activationPackageManifest(t *testing.T, manifest sdk.Manifest, pidFile, dataFile string, fail bool) []byte {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("Unix Python fixture required")
	}
	raw, _ := json.Marshal(manifest)
	quotedManifest, _ := json.Marshal(string(raw))
	quotedPID, _ := json.Marshal(pidFile)
	quotedData, _ := json.Marshal(dataFile)
	failing := "False"
	if fail {
		failing = "True"
	}
	script := "#!" + python + "\n" + `import os,sys,json
manifest=json.loads(` + string(quotedManifest) + `)
pidfile=` + string(quotedPID) + `
datafile=` + string(quotedData) + `
fail=` + failing + `
while True:
    line=sys.stdin.buffer.readline()
    if not line:break
    n=int(line.decode().split(":",1)[1]);sys.stdin.buffer.readline();req=json.loads(sys.stdin.buffer.read(n));error=None
    if req["method"]=="handshake":
        if os.path.exists(pidfile):
            old=int(open(pidfile).read())
            if old!=os.getpid():
                try:os.kill(old,0);error={"code":-32000,"message":"overlapping plugin process"}
                except ProcessLookupError:pass
        if fail:
            open(datafile,"w").write("candidate-mutated-world")
            error={"code":-32000,"message":"candidate failed"}
        if not error:open(pidfile,"w").write(str(os.getpid()))
        result=manifest
    else:result={"version":manifest["version"]}
    out={"jsonrpc":"2.0","id":req["id"]}
    out["error" if error else "result"]=error or result
    body=json.dumps(out).encode();sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(body)).encode()+body);sys.stdout.buffer.flush()
`
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	files := map[string][]byte{"manifest.json": raw, "plugin": []byte(script)}
	for _, contribution := range manifest.UI {
		files[contribution.Path] = []byte("fixture UI")
		for _, resource := range contribution.Resources {
			files[resource] = []byte("fixture resource")
		}
	}
	for name, value := range files {
		h := zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetMode(0700)
		w, err := z.CreateHeader(&h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(value)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
func activationFixture(t *testing.T) (*Manager, string, map[string][]byte) {
	t.Helper()
	root := t.TempDir()
	dataFile := filepath.Join(root, "world")
	if err := os.WriteFile(dataFile, []byte("original-world"), 0600); err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(root, "pid")
	packages := map[string][]byte{}
	for _, version := range []string{"1.0.0", "1.1.0", "2.0.0", "2.1.0-beta.1", "3.0.0"} {
		packages[version] = activationPackage(t, version, pidFile, dataFile, version == "3.0.0")
	}
	var address string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/repos/") {
			version := strings.TrimPrefix(r.URL.Path, "/repos/owner/repository/releases/tags/")
			if strings.HasSuffix(r.URL.Path, "/latest") {
				version = "1.1.0"
			}
			if packages[version] == nil {
				http.NotFound(w, r)
				return
			}
			name := "activation_" + strings.TrimPrefix(version, "v") + "_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"
			_ = json.NewEncoder(w).Encode(release{Tag: version, Prerelease: strings.Contains(version, "-"), Assets: []releaseAsset{{Name: name, URL: address + "/package/" + version}, {Name: name + ".sha256", URL: address + "/checksum/" + version}}})
			return
		}
		if after, ok := strings.CutPrefix(r.URL.Path, "/package/"); ok {
			_, _ = w.Write(packages[after])
			return
		}
		if after, ok := strings.CutPrefix(r.URL.Path, "/checksum/"); ok {
			digest := sha256.Sum256(packages[after])
			_, _ = w.Write([]byte(hex.EncodeToString(digest[:])))
			return
		}
		http.NotFound(w, r)
	}))
	address = server.URL
	t.Cleanup(server.Close)
	m, err := NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	m.APIBase = server.URL
	m.Client = server.Client()
	t.Cleanup(func() {
		m.mu.Lock()
		hosts := []*Host{}
		for _, h := range m.hosts {
			hosts = append(hosts, h)
		}
		m.mu.Unlock()
		for _, h := range hosts {
			_ = h.Close()
		}
	})
	return m, dataFile, packages
}

const activationRepository = "https://github.com/owner/repository"

func installActivation(t *testing.T, m *Manager, version string) {
	t.Helper()
	if _, err := m.Install(context.Background(), activationRepository, version); err != nil {
		t.Fatal(err)
	}
}

func TestProviderOnlyPackageActivatesAndBindsToRecipe(t *testing.T) {
	root := t.TempDir()
	store, err := recipes.NewStore(filepath.Join(root, "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	revision, err := store.Import(providerRecipeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	manifest := sdk.Manifest{
		SchemaVersion: sdk.SchemaVersion, ProtocolMajor: sdk.ProtocolMajor,
		ID: "recipe-tools", Name: "Recipe Tools", Version: "1.2.0",
		NaviServerRange: "*", EntryPoint: "plugin",
		Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		ProviderBindings: []sdk.TypeBinding{{
			TypeID: revision.Document.TypeID(), RecipeVersionRange: ">=2.0.0 <3.0.0",
			Capabilities: sdk.Capabilities{Players: true},
		}},
		UI: []sdk.UIContribution{{
			ID: "players", Title: "Players", Scope: "server",
			TypeID: revision.Document.TypeID(), Path: "players.html",
			RequiresCapabilities: []string{"players"},
		}},
	}
	dataFile := filepath.Join(root, "world")
	if err = os.WriteFile(dataFile, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(root, "pid")
	payload := activationPackageManifest(t, manifest, pidFile, dataFile, false)
	digest := sha256.Sum256(payload)
	assetName := "recipe-tools_1.2.0_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"
	var address string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/repos/owner/repository/releases/tags/"):
			_ = json.NewEncoder(w).Encode(release{Tag: "1.2.0", Assets: []releaseAsset{{Name: assetName, URL: address + "/package"}, {Name: assetName + ".sha256", URL: address + "/checksum"}}})
		case r.URL.Path == "/package":
			_, _ = w.Write(payload)
		case r.URL.Path == "/checksum":
			_, _ = fmt.Fprintf(w, "%x", digest)
		default:
			http.NotFound(w, r)
		}
	}))
	address = provider.URL
	t.Cleanup(provider.Close)
	manager, err := NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	manager.APIBase = provider.URL
	manager.Client = provider.Client()
	manager.SetRecipeStore(store)
	t.Cleanup(func() {
		manager.mu.Lock()
		host := manager.hosts[manifest.ID]
		manager.mu.Unlock()
		if host != nil {
			_ = host.Close()
		}
	})

	installed, err := manager.Install(context.Background(), activationRepository, "1.2.0")
	if err != nil {
		t.Fatalf("install provider-only package: %v", err)
	}
	if len(installed.Manifest.Types) != 0 || len(installed.Manifest.ProviderBindings) != 1 || len(installed.Manifest.UI) != 1 {
		t.Fatalf("provider-only manifest changed on install: %+v", installed.Manifest)
	}
	providerBinding, err := manager.ResolveRecipeProvider(revision.Ref())
	if err != nil || providerBinding == nil || providerBinding.Record.Manifest.ID != manifest.ID {
		t.Fatalf("installed provider did not bind to its recipe: %+v, %v", providerBinding, err)
	}
	ref := revision.Ref()
	serverType, err := manager.ResolveType(recipes.ProviderID, revision.Document.TypeID(), &ref)
	if err != nil || !serverType.Capabilities.Players {
		t.Fatalf("installed recipe provider capability not exposed: %+v, %v", serverType, err)
	}
	world, err := os.ReadFile(dataFile)
	if err != nil || string(world) != "untouched" {
		t.Fatalf("provider package activation touched unrelated game data: %q, %v", world, err)
	}
}

func TestActivationSingleProcessSnapshotRollbackAndManualPrerelease(t *testing.T) {
	m, data, _ := activationFixture(t)
	installActivation(t, m, "1.0.0")
	var commits, rollbacks, configured atomic.Int32
	dataSnapshots := map[string][]byte{}
	m.ConfigureHost = func(*Host) { configured.Add(1) }
	m.Snapshot = func(ctx context.Context, id, from, to, transactionID string) (*ActivationSnapshot, error) {
		original, err := os.ReadFile(data)
		dataSnapshots[transactionID] = original
		return &ActivationSnapshot{ID: transactionID, Commit: func() error { commits.Add(1); return nil }, Rollback: func() error { rollbacks.Add(1); return os.WriteFile(data, original, 0600) }, Finalize: func() error { return nil }}, err
	}
	m.RecoverSnapshot = func(_ context.Context, ref ActivationSnapshotRef, committed bool) error {
		if committed {
			return nil
		}
		rollbacks.Add(1)
		return os.WriteFile(data, dataSnapshots[ref.ID], 0600)
	}
	if _, err := m.Update(context.Background(), "activation", "2.0.0"); err != nil {
		t.Fatal(err)
	}
	if commits.Load() != 1 {
		t.Fatal("snapshot not committed")
	}
	if _, err := m.Update(context.Background(), "activation", "3.0.0"); err == nil {
		t.Fatal("failing candidate activated")
	}
	world, _ := os.ReadFile(data)
	if string(world) != "original-world" || rollbacks.Load() != 1 {
		t.Fatal("candidate data changes not rolled back")
	}
	old, err := m.Get("activation")
	if err != nil || !old.Available() {
		t.Fatal("previous host not revived")
	}
	var output map[string]string
	if err = old.Call(context.Background(), "echo", nil, &output); err != nil || output["version"] != "2.0.0" {
		t.Fatal("wrong recovered version")
	}
	if configured.Load() < 3 {
		t.Fatal("rollback host not configured")
	}
	if _, err = m.Update(context.Background(), "activation", "2.1.0-beta.1"); err != nil {
		t.Fatalf("explicit prerelease denied: %v", err)
	}
}
func TestDowngradeWithoutDataRestorationRejected(t *testing.T) {
	m, _, _ := activationFixture(t)
	installActivation(t, m, "2.0.0")
	if _, err := m.Update(context.Background(), "activation", "1.0.0"); err == nil || !strings.Contains(err.Error(), "snapshot") {
		t.Fatal("unsupported data downgrade accepted")
	}
	h, _ := m.Get("activation")
	if !h.Available() {
		t.Fatal("rejected downgrade stopped active plugin")
	}
}
func TestDeferredManualMajorRetriesChosenVersionAndRechecksLease(t *testing.T) {
	m, _, _ := activationFixture(t)
	installActivation(t, m, "1.0.0")
	active := atomic.Bool{}
	active.Store(true)
	m.CanUpdate = func(string) error {
		if active.Load() {
			return errors.New("active games")
		}
		return nil
	}
	if _, err := m.Update(context.Background(), "activation", "2.0.0"); err == nil {
		t.Fatal("active update accepted")
	}
	if m.List()[0].DeferredVersion != "2.0.0" {
		t.Fatal("selected major not persisted")
	}
	active.Store(false)
	if err := m.RetryDeferred(context.Background()); err != nil {
		t.Fatal(err)
	}
	if record := m.List()[0]; record.Version != "2.0.0" || record.DeferredVersion != "" {
		t.Fatal("selected deferred major not applied")
	}
}

func TestAutomaticUpdatesAreOptInAndDeferActiveGames(t *testing.T) {
	t.Run("deferred update retries when active game clears", func(t *testing.T) {
		m, _, _ := activationFixture(t)
		installActivation(t, m, "1.0.0")
		active := atomic.Bool{}
		active.Store(true)
		m.CanUpdate = func(string) error {
			if active.Load() {
				return errors.New("active games")
			}
			return nil
		}
		if _, err := m.Update(context.Background(), "activation", "1.1.0"); err == nil {
			t.Fatal("expected active update to defer")
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); m.runUpdates(ctx, 5*time.Millisecond) }()
		waitFor := func(check func() bool) bool {
			deadline := time.Now().Add(3 * time.Second)
			for time.Now().Before(deadline) {
				if check() {
					return true
				}
				time.Sleep(5 * time.Millisecond)
			}
			return check()
		}
		if record := m.List()[0]; record.Version != "1.0.0" || !strings.Contains(record.Deferred, "active") {
			cancel()
			<-done
			t.Fatalf("active game was replaced instead of deferred: %+v", record)
		}
		active.Store(false)
		if !waitFor(func() bool { return m.List()[0].Version == "1.1.0" }) {
			cancel()
			<-done
			t.Fatal("deferred update did not retry after the guard cleared")
		}
		cancel()
		<-done
	})

	t.Run("background check never auto-installs and respects disabled config", func(t *testing.T) {
		m, _, _ := activationFixture(t)
		installActivation(t, m, "1.0.0")
		m.SetUpdateCheckConfig(false, 24)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); m.runUpdates(ctx, 5*time.Millisecond) }()
		time.Sleep(60 * time.Millisecond)
		if got := m.CachedUpdateStatuses(); len(got) != 1 || got[0].UpdateAvailable || got[0].CheckedAt != "" {
			cancel()
			<-done
			t.Fatalf("disabled update check still checked: %+v", got)
		}
		m.SetUpdateCheckConfig(true, 1)
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if c := m.CachedUpdateStatuses(); len(c) == 1 && c[0].UpdateAvailable {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
		<-done
		if got := m.CachedUpdateStatuses(); len(got) != 1 || !got[0].UpdateAvailable {
			t.Fatalf("enabled update check did not cache available update: %+v", got)
		}
		if record := m.List()[0]; record.Version != "1.0.0" {
			t.Fatalf("background check auto-installed update: %+v", record)
		}
	})
}

func TestLifecycleStartUpdateAndImportRemoveBarriers(t *testing.T) {
	m, _, _ := activationFixture(t)
	installActivation(t, m, "1.0.0")
	release := m.Acquire("activation")
	active := atomic.Bool{}
	active.Store(true)
	entered := make(chan struct{}, 1)
	m.CanUpdate = func(string) error {
		entered <- struct{}{}
		if active.Load() {
			return errors.New("running")
		}
		return nil
	}
	result := make(chan error, 1)
	go func() { _, err := m.Update(context.Background(), "activation", "2.0.0"); result <- err }()
	select {
	case <-entered:
		release()
		t.Fatal("update crossed game start lease")
	case <-time.After(50 * time.Millisecond):
	}
	release()
	if err := <-result; err == nil {
		t.Fatal("guard did not observe started game")
	}
	release = m.Acquire("activation")
	associated := atomic.Bool{}
	associated.Store(true)
	m.CanRemove = func(string) error {
		if associated.Load() {
			return errors.New("import associated")
		}
		return nil
	}
	go func() { result <- m.Remove("activation") }()
	select {
	case err := <-result:
		release()
		t.Fatalf("remove crossed import lease: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	release()
	if err := <-result; err == nil {
		t.Fatal("imported association removed")
	}
}

type failOnceInventory struct {
	payload []byte
	fail    atomic.Bool
	cancel  context.CancelFunc
}

func (s *failOnceInventory) LoadPluginInventory() ([]byte, error) { return s.payload, nil }
func (s *failOnceInventory) SavePluginInventory(p []byte) error {
	if s.fail.Swap(false) {
		if s.cancel != nil {
			s.cancel()
		}
		return errors.New("inventory fsync failed")
	}
	s.payload = append([]byte{}, p...)
	return nil
}
func TestActivationPersistenceFailureRestoresDataAndHostAfterCallerCancellation(t *testing.T) {
	m, data, _ := activationFixture(t)
	installActivation(t, m, "1.0.0")
	store := &failOnceInventory{}
	if err := m.UseInventoryStore(store); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store.cancel = cancel
	store.fail.Store(true)
	var snapshot []byte
	m.Snapshot = func(_ context.Context, _, _, _, transactionID string) (*ActivationSnapshot, error) {
		b, err := os.ReadFile(data)
		snapshot = b
		return &ActivationSnapshot{ID: transactionID, Activate: func() error { return os.WriteFile(data, []byte("new-schema"), 0600) }, Commit: func() error { return nil }, Rollback: func() error { return os.WriteFile(data, b, 0600) }, Finalize: func() error { return nil }}, err
	}
	m.RecoverSnapshot = func(context.Context, ActivationSnapshotRef, bool) error { return os.WriteFile(data, snapshot, 0600) }
	if _, err := m.Update(ctx, "activation", "2.0.0"); err == nil {
		t.Fatal("durability failure ignored")
	}
	world, _ := os.ReadFile(data)
	if string(world) != "original-world" {
		t.Fatal("data rollback missed")
	}
	record := m.List()[0]
	if record.Version != "1.0.0" {
		t.Fatal("failed activation changed inventory")
	}
	old, _ := m.Get("activation")
	if !old.Available() {
		t.Fatal("canceled caller prevented previous-host recovery")
	}
}
func TestCorruptAndIncompleteCandidatePreserveCurrentHost(t *testing.T) {
	for _, kind := range []string{"corrupt", "incomplete"} {
		t.Run(kind, func(t *testing.T) {
			m, _, packages := activationFixture(t)
			installActivation(t, m, "1.0.0")
			if kind == "corrupt" {
				packages["2.0.0"] = []byte("corrupt zip")
			} else {
				manifest := m.List()[0].Manifest
				manifest.Version = "2.0.0"
				raw, _ := json.Marshal(manifest)
				var b bytes.Buffer
				z := zip.NewWriter(&b)
				w, _ := z.Create("manifest.json")
				_, _ = w.Write(raw)
				_ = z.Close()
				packages["2.0.0"] = b.Bytes()
			}
			if _, err := m.Update(context.Background(), "activation", "2.0.0"); err == nil {
				t.Fatal("invalid candidate accepted")
			}
			h, _ := m.Get("activation")
			if !h.Available() || m.List()[0].Version != "1.0.0" {
				t.Fatal("invalid candidate damaged current host")
			}
		})
	}
}
