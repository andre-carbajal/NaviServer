package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func packageFixture(t *testing.T, extra string) []byte {
	t.Helper()
	m := sdk.Manifest{SchemaVersion: 1, ProtocolMajor: 1, ID: "test", Name: "Test", Version: "1.0.0", NaviServerRange: "*", EntryPoint: "plugin", Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, Types: []sdk.ServerType{{ID: "test", Name: "Test", Configuration: sdk.Schema{Type: "object"}}}}
	return packageFixtureManifest(t, m, extra)
}
func packageFixtureManifest(t *testing.T, m sdk.Manifest, extra string) []byte {
	t.Helper()
	b := bytes.Buffer{}
	z := zip.NewWriter(&b)
	raw, _ := json.Marshal(m)
	for n, v := range map[string]string{"manifest.json": string(raw), "plugin": "fixture"} {
		w, _ := z.Create(n)
		w.Write([]byte(v))
	}
	if extra != "" {
		w, _ := z.Create(extra)
		w.Write([]byte("unsafe"))
	}
	z.Close()
	return b.Bytes()
}

func packageFixtureWithIcon(t *testing.T, m sdk.Manifest, icon []byte) []byte {
	t.Helper()
	b := bytes.Buffer{}
	z := zip.NewWriter(&b)
	raw, _ := json.Marshal(m)
	for name, data := range map[string][]byte{"manifest.json": raw, "plugin": []byte("fixture"), m.Icon: icon} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPackageExtractionValidatesBundledPNGIcons(t *testing.T) {
	manifest := sdk.Manifest{SchemaVersion: sdk.SchemaVersion, ProtocolMajor: sdk.ProtocolMajor, ID: "test", Name: "Test", Version: "1.0.0", NaviServerRange: "*", EntryPoint: "plugin", Icon: "assets/icon.png", Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, Types: []sdk.ServerType{{ID: "test", Name: "Test", Configuration: sdk.Schema{Type: "object"}}}}
	if _, err := extractPackage(packageFixtureManifest(t, manifest, ""), t.TempDir()); err == nil {
		t.Fatal("accepted package with missing declared icon")
	}
	if _, err := extractPackage(packageFixtureWithIcon(t, manifest, []byte("not a PNG")), t.TempDir()); err == nil {
		t.Fatal("accepted invalid PNG icon")
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	if _, err := extractPackage(packageFixtureWithIcon(t, manifest, encoded.Bytes()), t.TempDir()); err != nil {
		t.Fatalf("valid bundled PNG rejected: %v", err)
	}
}

func TestServerTypeRegistryIncludesEffectiveIconAndPluginVersion(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name := range map[string]bool{"plugin.png": true, "custom.png": true} {
		if err := os.WriteFile(filepath.Join(dir, name), encoded.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	manager, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	manifest := sdk.Manifest{ID: "icon-plugin", Version: "1.2.3", Icon: "plugin.png", Types: []sdk.ServerType{
		{ID: "default", Name: "Default", Configuration: sdk.Schema{Type: "object"}},
		{ID: "custom", Name: "Custom", Icon: "custom.png", Configuration: sdk.Schema{Type: "object"}},
	}}
	if err := manager.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	types, err := manager.ServerTypes()
	if err != nil || len(types) != 2 {
		t.Fatalf("type registry unavailable: %#v, %v", types, err)
	}
	byType := map[string]TypeRegistration{}
	for _, serverType := range types {
		byType[serverType.TypeID] = serverType
	}
	if byType["default"].PluginVersion != "1.2.3" || byType["default"].Icon != "plugin.png" || byType["custom"].PluginVersion != "1.2.3" || byType["custom"].Icon != "custom.png" {
		t.Fatalf("registry did not carry version/effective icon metadata: %#v", types)
	}
}

func TestPackageExtraction(t *testing.T) {
	m, e := extractPackage(packageFixture(t, ""), t.TempDir())
	if e != nil || m.ID != "test" {
		t.Fatalf("%v %v", m, e)
	}
	for _, p := range []string{"..", "../escape", "/absolute", "bad\\path", "C:/bad", "./alias", "nested/../escape", "a//b", "manifest.json"} {
		if _, e := extractPackage(packageFixture(t, p), t.TempDir()); e == nil {
			t.Fatalf("accepted %s", p)
		}
	}
	if _, e := extractPackage([]byte("broken"), t.TempDir()); e == nil {
		t.Fatal("accepted corrupt zip")
	}
}

func TestPackageExtractionAllowsNestedUIResources(t *testing.T) {
	manifest := sdk.Manifest{
		SchemaVersion: sdk.SchemaVersion, ProtocolMajor: sdk.ProtocolMajor,
		ID: "test", Name: "Test", Version: "1.0.0", NaviServerRange: "*",
		EntryPoint: "plugin",
		Platforms:  []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		Types:      []sdk.ServerType{{ID: "test", Name: "Test", Configuration: sdk.Schema{Type: "object"}}},
		UI: []sdk.UIContribution{{
			ID: "create", Title: "Create", Scope: "create", TypeID: "test",
			Path: "ui/create.html", Resources: []string{"assets/loaders/vanilla.webp"},
		}},
	}
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	raw, _ := json.Marshal(manifest)
	for name, data := range map[string][]byte{
		"manifest.json":               raw,
		"plugin":                      []byte("fixture"),
		"ui/create.html":              []byte("<html></html>"),
		"assets/loaders/vanilla.webp": []byte("RIFFxxxxWEBP"),
	} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := extractPackage(buffer.Bytes(), t.TempDir())
	if err != nil {
		t.Fatalf("package with nested UI resources rejected: %v", err)
	}
	if len(got.UI) != 1 || len(got.UI[0].Resources) != 1 || got.UI[0].Resources[0] != "assets/loaders/vanilla.webp" {
		t.Fatalf("unexpected UI resources in extracted manifest: %+v", got.UI)
	}
}

func TestPackageExtractionAllowsProviderOnlyManifest(t *testing.T) {
	manifest := sdk.Manifest{
		SchemaVersion: sdk.SchemaVersion, ProtocolMajor: sdk.ProtocolMajor,
		ID: "recipe-tools", Name: "Recipe Tools", Version: "1.2.0",
		NaviServerRange: "*", EntryPoint: "plugin",
		Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		ProviderBindings: []sdk.TypeBinding{{
			TypeID: "recipe.example.dedicated", RecipeVersionRange: ">=2.0.0 <3.0.0",
			Capabilities: sdk.Capabilities{Players: true},
		}},
	}

	got, err := extractPackage(packageFixtureManifest(t, manifest, ""), t.TempDir())
	if err != nil {
		t.Fatalf("valid provider-only package rejected at extraction: %v", err)
	}
	if len(got.Types) != 0 || len(got.ProviderBindings) != 1 || got.ProviderBindings[0].TypeID != "recipe.example.dedicated" {
		t.Fatalf("provider-only manifest changed during extraction: %+v", got)
	}
	manifest.ProviderBindings = nil
	if _, err = extractPackage(packageFixtureManifest(t, manifest, ""), t.TempDir()); err == nil {
		t.Fatal("package without owned types or provider bindings accepted")
	}
}

func TestPackageExtractionRejectsUnsupportedHostAndDeclaredExpansion(t *testing.T) {
	manifest := sdk.Manifest{SchemaVersion: 1, ProtocolMajor: 1, ID: "test", Name: "Test", Version: "1.0.0", NaviServerRange: "*", EntryPoint: "plugin", Platforms: []sdk.Platform{{OS: "unsupported-os", Arch: runtime.GOARCH}}, Types: []sdk.ServerType{{ID: "test", Name: "Test", Configuration: sdk.Schema{Type: "object"}}}}
	if _, err := extractPackage(packageFixtureManifest(t, manifest, ""), t.TempDir()); err == nil || !strings.Contains(err.Error(), "support") {
		t.Fatalf("unsupported host accepted: %v", err)
	}

	manifest.Platforms = []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	raw, _ := json.Marshal(manifest)
	for name, data := range map[string][]byte{"manifest.json": raw, "plugin": []byte("fixture")} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	huge := &zip.FileHeader{Name: "expanded-beyond-limit", Method: zip.Store}
	huge.UncompressedSize64 = (512 << 20) + 1
	huge.CompressedSize64 = 0
	if _, err := z.CreateRaw(huge); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := extractPackage(buffer.Bytes(), t.TempDir()); err == nil || !strings.Contains(err.Error(), "expanded package exceeds limit") {
		t.Fatalf("oversized archive accepted: %v", err)
	}
}
func TestRemovalTombstoneAndPolicy(t *testing.T) {
	root := t.TempDir()
	m, e := NewManager(root)
	if e != nil {
		t.Fatal(e)
	}
	mf := sdk.Manifest{ID: "java", Version: "1.0.0"}
	if e = m.RegisterBuiltin(mf, "builtin"); e != nil {
		t.Fatal(e)
	}
	if e = m.SetPolicy("java", true, 24); e != nil {
		t.Fatal(e)
	}
	m.CanRemove = func(string) error { return errors.New("associated") }
	if m.Remove("java") == nil {
		t.Fatal("removed associated plugin")
	}
	m.CanRemove = nil
	if e = m.Remove("java"); e != nil {
		t.Fatal(e)
	}
	m, e = NewManager(root)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.RegisterBuiltin(mf, "builtin"); e != nil {
		t.Fatal(e)
	}
	if len(m.List()) != 0 {
		t.Fatal("reinstalled tombstone")
	}
}
func TestRequiredBuiltinCannotBeRemovedAndClearsTombstone(t *testing.T) {
	root := t.TempDir()
	m, e := NewManager(root)
	if e != nil {
		t.Fatal(e)
	}
	mf := sdk.Manifest{ID: "java", Version: "1.0.0"}
	if e = m.RegisterBuiltin(mf, "builtin"); e != nil {
		t.Fatal(e)
	}
	// Simulate an older install where the bundled plugin was removed.
	if e = m.Remove("java"); e != nil {
		t.Fatal(e)
	}
	m, e = NewManager(root)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.MarkRequired("java"); e != nil {
		t.Fatal(e)
	}
	if e = m.RegisterBuiltin(mf, "builtin"); e != nil {
		t.Fatal(e)
	}
	records := m.List()
	if len(records) != 1 || !records[0].Required {
		t.Fatalf("required builtin not restored: %+v", records)
	}
	m.CanRemove = nil
	if e = m.Remove("java"); !errors.Is(e, ErrRequiredPlugin) {
		t.Fatalf("required builtin removal not rejected: %v", e)
	}
	if len(m.List()) != 1 {
		t.Fatal("required builtin removed")
	}
	raw, _ := os.ReadFile(root + "/inventory.json")
	if bytes.Contains(raw, []byte(`"required"`)) {
		t.Fatal("runtime-only required flag persisted to inventory")
	}
}
func TestCredentialPersistenceAndRedaction(t *testing.T) {
	root := t.TempDir()
	m, _ := NewManager(root)
	if e := m.SetGitHubToken("secret-fixture"); e != nil {
		t.Fatal(e)
	}
	info, _ := os.Stat(root + "/github-token")
	if info.Mode().Perm() != 0600 {
		t.Fatal("wrong permissions")
	}
	raw, _ := json.Marshal(m.List())
	if bytes.Contains(raw, []byte("secret-fixture")) {
		t.Fatal("secret exposed")
	}
	m, _ = NewManager(root)
	if !m.HasGitHubToken() {
		t.Fatal("token not persisted")
	}
	if m.SetGitHubToken("x\ny") == nil {
		t.Fatal("accepted newline")
	}
}
func TestLifecycleLeaseSerializes(t *testing.T) {
	m, _ := NewManager(t.TempDir())
	release := m.Acquire("test")
	entered := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() { done := m.Acquire("test"); defer done(); close(entered) })
	select {
	case <-entered:
		t.Fatal("lease not exclusive")
	default:
	}
	release()
	wg.Wait()
}
func TestStableVersionOrder(t *testing.T) {
	if !newerVersion("1.9.0", "1.10.0") || newerVersion("1.10.0", "1.9.0") {
		t.Fatal("wrong semantic order")
	}
	if !newerVersion("1.999999999999999999999999.0", "1.1000000000000000000000000.0") || newerVersion("1.2.3+first", "1.2.3+second") {
		t.Fatal("wrong large-number or build-metadata order")
	}
	if newerVersion("1.999999999999999999999999.0", "2.0.0") || newerVersion("1.2.3-rc.1", "1.2.3") {
		t.Fatal("automatic updates must remain same-major and stable-only")
	}
	for _, u := range []string{"http://github.com/a/b", "https://evil.test/a/b", "https://github.com/a/b?token=secret", "https://github.com/a/b/releases"} {
		if _, e := repositoryPath(u); e == nil {
			t.Fatalf("accepted %s", u)
		}
	}
}

func TestRecipeVersionOrderHandlesLargeComponents(t *testing.T) {
	if compareRecipeVersions("999999999999999999999999.0.0", "2.0.0") <= 0 || compareRecipeVersions("1.1000000000000000000000000.0", "1.9.0") <= 0 {
		t.Fatal("recipe versions with large numeric components were ordered incorrectly")
	}
}

func TestPackageAssetsSelectExactVersionHostAndUniqueChecksum(t *testing.T) {
	name := "test_1.2.3_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"
	release := release{Tag: "v1.2.3", Assets: []releaseAsset{
		{Name: "test_1.2.30_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"},
		{Name: "test_1.2.3_otheros_otherarch.zip"},
		{Name: name},
		{Name: name + ".sha256"},
	}}
	archive, checksum, err := packageAssets(release)
	if err != nil || archive.Name != name || checksum.Name != name+".sha256" {
		t.Fatalf("wrong package selection: %q %q %v", archive.Name, checksum.Name, err)
	}

	release.Assets = append(release.Assets, releaseAsset{Name: name + ".sha256"})
	if _, _, err = packageAssets(release); err == nil {
		t.Fatal("ambiguous checksum companion accepted")
	}
	release.Assets = []releaseAsset{{Name: "test_1.2.30_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"}}
	if _, _, err = packageAssets(release); err == nil {
		t.Fatal("different release version accepted")
	}
}

func TestReleaseProviderErrorsDoNotActivatePackage(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, http.StatusText(status), status)
			}))
			defer provider.Close()
			manager, err := NewManager(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			manager.APIBase = provider.URL
			manager.Client = provider.Client()
			if _, err = manager.Install(context.Background(), "https://github.com/test/repo", ""); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", status)) {
				t.Fatalf("provider HTTP %d error not surfaced: %v", status, err)
			}
			if len(manager.List()) != 0 {
				t.Fatal("provider error activated a partial package")
			}
		})
	}
}

func TestPrivateReleaseAndFailedActivation(t *testing.T) {
	payload := packageFixture(t, "")
	sum := sha256.Sum256(payload)
	corrupted := false
	filenameMismatch := false
	authenticated := 0
	var provider *httptest.Server
	provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-private" {
			t.Error("missing scoped private authorization")
		}
		wantAccept := "application/octet-stream"
		if strings.Contains(r.URL.Path, "/releases/") {
			wantAccept = "application/vnd.github+json"
		}
		if r.Header.Get("Accept") != wantAccept {
			t.Errorf("unexpected Accept header for %s: got %q, want %q", r.URL.Path, r.Header.Get("Accept"), wantAccept)
		}
		authenticated++
		switch {
		case strings.Contains(r.URL.Path, "/releases/"):
			name := "test_1.0.0_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"
			if filenameMismatch {
				name = "wrong_1.0.0_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"
			}
			json.NewEncoder(w).Encode(release{Tag: "1.0.0", Assets: []releaseAsset{{Name: name, APIURL: provider.URL + "/zip"}, {Name: name + ".sha256", APIURL: provider.URL + "/sum"}}})
		case r.URL.Path == "/zip":
			w.Write(payload)
		case r.URL.Path == "/sum":
			if corrupted {
				fmt.Fprint(w, "corrupt")
			} else {
				fmt.Fprintf(w, "%x", sum)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()
	m, _ := NewManager(t.TempDir())
	m.APIBase = provider.URL
	m.SetGitHubToken("fixture-private")
	corrupted = true
	if _, e := m.Install(context.Background(), "https://github.com/test/repo", ""); e == nil || !strings.Contains(e.Error(), "checksum") {
		t.Fatalf("expected corrupt checksum, got %v", e)
	}
	corrupted = false
	filenameMismatch = true
	if _, e := m.Install(context.Background(), "https://github.com/test/repo", ""); e == nil || !strings.Contains(e.Error(), "filename") {
		t.Fatalf("expected package filename identity rejection, got %v", e)
	}
	filenameMismatch = false
	if _, e := m.Install(context.Background(), "https://github.com/test/repo", ""); e == nil || !strings.Contains(e.Error(), "handshake") {
		t.Fatalf("expected activation rejection, got %v", e)
	}
	if len(m.List()) != 0 {
		t.Fatal("failed activation persisted inventory")
	}
	m.mu.Lock()
	m.state.Records["test"] = Record{Manifest: sdk.Manifest{ID: "test", Version: "0.9.0"}, Version: "0.9.0", Source: "https://github.com/test/repo", Status: "installed", UpdatePolicy: UpdatePolicy{IntervalHours: 24}}
	m.mu.Unlock()
	if _, e := m.Update(context.Background(), "test", "1.0.0"); e == nil {
		t.Fatal("invalid replacement activated")
	}
	if m.List()[0].Version != "0.9.0" {
		t.Fatal("failed update lost previous inventory")
	}
	if authenticated != 12 {
		t.Fatalf("unexpected downloads %d", authenticated)
	}
}
