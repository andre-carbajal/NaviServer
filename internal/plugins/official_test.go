package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

func seededTestManifest(id, version string) sdk.Manifest {
	return sdk.Manifest{
		SchemaVersion:   1,
		ProtocolMajor:   1,
		ID:              id,
		Name:            "Seeded " + id,
		Version:         version,
		NaviServerRange: "*",
		EntryPoint:      "plugin",
		Platforms:       []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		Types: []sdk.ServerType{{
			ID:            id,
			Name:          "Game " + id,
			Configuration: sdk.Schema{Type: "object"},
		}},
	}
}

func TestOfficialPluginsManifestAndHelpers(t *testing.T) {
	list := OfficialPlugins()
	if len(list) < 2 {
		t.Fatalf("expected at least 2 official plugins, got %d", len(list))
	}
	javaPlugin, ok := OfficialPluginByID("minecraft-java")
	if !ok {
		t.Fatal("minecraft-java missing from official catalog")
	}
	if !javaPlugin.Seed || !javaPlugin.Required || javaPlugin.SeedVersion != "1.1.5" {
		t.Fatalf("unexpected minecraft-java metadata: %+v", javaPlugin)
	}
	if javaPlugin.Repository != "https://github.com/andre-carbajal/plugin-minecraft-java" {
		t.Fatalf("unexpected minecraft-java repository: %q", javaPlugin.Repository)
	}
	if !javaPlugin.IsPlatformCompatible("darwin", "arm64") || !javaPlugin.IsPlatformCompatible("linux", "amd64") || !javaPlugin.IsPlatformCompatible("windows", "arm64") {
		t.Fatal("minecraft-java should support linux/darwin/windows x amd64/arm64")
	}

	bedrockPlugin, ok := OfficialPluginByID("minecraft-bedrock")
	if !ok {
		t.Fatal("minecraft-bedrock missing from official catalog")
	}
	if bedrockPlugin.Seed || bedrockPlugin.Required || bedrockPlugin.SeedVersion != "" {
		t.Fatalf("unexpected minecraft-bedrock metadata: %+v", bedrockPlugin)
	}
	if bedrockPlugin.Repository != "https://github.com/andre-carbajal/plugin-minecraft-bedrock" {
		t.Fatalf("unexpected minecraft-bedrock repository: %q", bedrockPlugin.Repository)
	}
	if !bedrockPlugin.IsPlatformCompatible("linux", "amd64") || !bedrockPlugin.IsPlatformCompatible("windows", "amd64") {
		t.Fatal("minecraft-bedrock should support linux/amd64 and windows/amd64")
	}
	if bedrockPlugin.IsPlatformCompatible("darwin", "arm64") || bedrockPlugin.IsPlatformCompatible("linux", "arm64") {
		t.Fatal("minecraft-bedrock should not report compatibility on darwin/arm64 or linux/arm64")
	}

	terrariaPlugin, ok := OfficialPluginByID("terraria")
	if !ok {
		t.Fatal("terraria missing from official catalog")
	}
	if terrariaPlugin.Seed || terrariaPlugin.Required || terrariaPlugin.SeedVersion != "" {
		t.Fatalf("unexpected terraria metadata: %+v", terrariaPlugin)
	}
	if terrariaPlugin.Repository != "https://github.com/andre-carbajal/plugin-terraria" {
		t.Fatalf("unexpected terraria repository: %q", terrariaPlugin.Repository)
	}
	if !terrariaPlugin.IsPlatformCompatible("linux", "amd64") || !terrariaPlugin.IsPlatformCompatible("windows", "amd64") || !terrariaPlugin.IsPlatformCompatible("darwin", "amd64") {
		t.Fatal("terraria should support linux/amd64, windows/amd64, and darwin/amd64")
	}

	hytalePlugin, ok := OfficialPluginByID("hytale")
	if !ok {
		t.Fatal("hytale missing from official catalog")
	}
	if hytalePlugin.Seed || hytalePlugin.Required || hytalePlugin.SeedVersion != "" {
		t.Fatalf("unexpected hytale metadata: %+v", hytalePlugin)
	}
	if hytalePlugin.Repository != "https://github.com/andre-carbajal/plugin-hytale" {
		t.Fatalf("unexpected hytale repository: %q", hytalePlugin.Repository)
	}
	if !hytalePlugin.IsPlatformCompatible("linux", "amd64") || !hytalePlugin.IsPlatformCompatible("linux", "arm64") || !hytalePlugin.IsPlatformCompatible("darwin", "amd64") || !hytalePlugin.IsPlatformCompatible("darwin", "arm64") || !hytalePlugin.IsPlatformCompatible("windows", "amd64") || !hytalePlugin.IsPlatformCompatible("windows", "arm64") {
		t.Fatal("hytale should support linux/darwin/windows x amd64/arm64")
	}
	if hytalePlugin.IsPlatformCompatible("freebsd", "amd64") || hytalePlugin.IsPlatformCompatible("linux", "386") {
		t.Fatal("hytale should not report compatibility on unsupported os/arch")
	}

	if _, ok := OfficialPluginByID("nonexistent-plugin"); ok {
		t.Fatal("unexpected match for unknown official plugin")
	}
}

func TestOfficialCatalogReflectsInstallationAndPlatformCompatibility(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	javaManifest := seededTestManifest("minecraft-java", "1.2.3")
	if err := m.RegisterSeeded(javaManifest, t.TempDir(), "https://github.com/andre-carbajal/plugin-minecraft-java"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if h, err := m.Get("minecraft-java"); err == nil {
			_ = h.Close()
		}
	}()

	catalog := m.officialCatalogForPlatform("darwin", "arm64")
	if len(catalog) != len(OfficialPlugins()) {
		t.Fatalf("catalog length mismatch: got %d", len(catalog))
	}
	var javaStatus, bedrockStatus *OfficialPluginStatus
	for i := range catalog {
		switch catalog[i].ID {
		case "minecraft-java":
			javaStatus = &catalog[i]
		case "minecraft-bedrock":
			bedrockStatus = &catalog[i]
		}
	}
	if javaStatus == nil || bedrockStatus == nil {
		t.Fatalf("missing expected official plugins in catalog: %+v", catalog)
	}
	if !javaStatus.Compatible || !javaStatus.Installed || javaStatus.InstalledVersion != "1.2.3" {
		t.Fatalf("unexpected minecraft-java status: %+v", javaStatus)
	}
	if bedrockStatus.Compatible || bedrockStatus.Installed || bedrockStatus.InstalledVersion != "" {
		t.Fatalf("unexpected minecraft-bedrock status on darwin/arm64: %+v", bedrockStatus)
	}

	linuxCatalog := m.officialCatalogForPlatform("linux", "amd64")
	for _, item := range linuxCatalog {
		if item.ID == "minecraft-bedrock" && !item.Compatible {
			t.Fatalf("expected minecraft-bedrock compatible on linux/amd64: %+v", item)
		}
	}
}

func TestRegisterSeededSetsCanonicalSource(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	manifest := seededTestManifest("minecraft-java", "1.0.0")
	dir := t.TempDir()
	if err := m.RegisterSeeded(manifest, dir, "https://github.com/andre-carbajal/plugin-minecraft-java.git/"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if h, err := m.Get(manifest.ID); err == nil {
			_ = h.Close()
		}
	}()
	records := m.List()
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if records[0].Source != "https://github.com/andre-carbajal/plugin-minecraft-java" {
		t.Fatalf("expected canonical source URL, got %q", records[0].Source)
	}
	if records[0].Version != "1.0.0" || records[0].Directory != dir || records[0].UpdatePolicy.IntervalHours != 24 {
		t.Fatalf("unexpected seeded record: %+v", records[0])
	}
	if err := m.RegisterSeeded(seededTestManifest("bad-source", "1.0.0"), t.TempDir(), "http://example.com/not-github"); err == nil {
		t.Fatal("expected invalid source URL to fail")
	}
}

func TestRegisterSeededBackfillsLegacyEmptySource(t *testing.T) {
	root := t.TempDir()
	m, err := NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	manifest := seededTestManifest("minecraft-java", "1.0.0")
	dir := t.TempDir()
	if err := m.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	oldHost, _ := m.Get(manifest.ID)
	defer oldHost.Close()
	if m.List()[0].Source != "" {
		t.Fatalf("expected legacy builtin to have empty source, got %q", m.List()[0].Source)
	}

	const repo = "https://github.com/andre-carbajal/plugin-minecraft-java"
	if err := m.RegisterSeeded(manifest, dir, repo); err != nil {
		t.Fatal(err)
	}
	if got := m.List()[0].Source; got != repo {
		t.Fatalf("expected backfilled source %q, got %q", repo, got)
	}
	// Reload from disk to verify persistence.
	reloaded, err := NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.List()[0].Source; got != repo {
		t.Fatalf("expected persisted backfilled source %q, got %q", repo, got)
	}
}

func TestRegisterSeededAntiDowngradeKeepsNewerInstalledVersion(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const repo = "https://github.com/andre-carbajal/plugin-minecraft-java"
	newerDir := filepath.Join(t.TempDir(), "v1.2.0")
	olderDir := filepath.Join(t.TempDir(), "v1.0.0")

	if err := m.RegisterSeeded(seededTestManifest("minecraft-java", "1.2.0"), newerDir, repo); err != nil {
		t.Fatal(err)
	}
	installedHost, _ := m.Get("minecraft-java")
	defer installedHost.Close()

	if err := m.RegisterSeeded(seededTestManifest("minecraft-java", "1.0.0"), olderDir, repo); err != nil {
		t.Fatal(err)
	}
	rec := m.List()[0]
	if rec.Version != "1.2.0" || rec.Directory != newerDir {
		t.Fatalf("seeded older version downgraded installed plugin: %+v", rec)
	}
	currentHost, _ := m.Get("minecraft-java")
	if currentHost != installedHost {
		t.Fatal("anti-downgrade should not replace active host")
	}
}

func TestRegisterSeededUpgradesWhenSeededIsNewer(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const repo = "https://github.com/andre-carbajal/plugin-minecraft-java"
	v1Dir := filepath.Join(t.TempDir(), "v1.0.0")
	v2Dir := filepath.Join(t.TempDir(), "v1.1.0")

	if err := m.RegisterSeeded(seededTestManifest("minecraft-java", "1.0.0"), v1Dir, repo); err != nil {
		t.Fatal(err)
	}
	oldHost, _ := m.Get("minecraft-java")
	defer oldHost.Close()

	// When servers are running, upgrade is deferred cleanly without error or replacing host.
	m.CanUpdate = func(string) error { return errors.New("server running") }
	if err := m.RegisterSeeded(seededTestManifest("minecraft-java", "1.1.0"), v2Dir, repo); err != nil {
		t.Fatalf("expected deferred seeded upgrade not to fail startup, got %v", err)
	}
	rec := m.List()[0]
	if rec.Version != "1.0.0" || rec.DeferredVersion != "1.1.0" {
		t.Fatalf("expected version 1.0.0 with deferredVersion 1.1.0, got %+v", rec)
	}

	// Once servers are stopped, upgrade proceeds and refreshes host.
	m.CanUpdate = func(string) error { return nil }
	configured := 0
	m.ConfigureHost = func(*Host) { configured++ }
	if err := m.RegisterSeeded(seededTestManifest("minecraft-java", "1.1.0"), v2Dir, repo); err != nil {
		t.Fatal(err)
	}
	newHost, _ := m.Get("minecraft-java")
	defer newHost.Close()
	rec = m.List()[0]
	if rec.Version != "1.1.0" || rec.Directory != v2Dir || rec.DeferredVersion != "" || rec.Deferred != "" {
		t.Fatalf("expected upgraded seeded record, got %+v", rec)
	}
	if newHost == oldHost || configured != 1 {
		t.Fatalf("expected host refresh on seeded upgrade (configured=%d)", configured)
	}
}

func TestRegisterSeededRespectsTombstoneForNonRequiredPlugins(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const repo = "https://github.com/andre-carbajal/plugin-minecraft-bedrock"
	manifest := seededTestManifest("minecraft-bedrock", "1.0.0")
	dir := t.TempDir()
	if err := m.RegisterSeeded(manifest, dir, repo); err != nil {
		t.Fatal(err)
	}
	if err := m.Remove(manifest.ID); err != nil {
		t.Fatal(err)
	}
	// Re-seeding a removed non-required plugin must respect the tombstone.
	if err := m.RegisterSeeded(manifest, dir, repo); err != nil {
		t.Fatal(err)
	}
	if len(m.List()) != 0 {
		t.Fatalf("expected tombstone to prevent reinstalling removed non-required plugin, got %+v", m.List())
	}

	// If marked required, tombstone does not prevent seeding.
	if err := m.MarkRequired(manifest.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.RegisterSeeded(manifest, dir, repo); err != nil {
		t.Fatal(err)
	}
	if len(m.List()) != 1 || m.List()[0].Manifest.ID != manifest.ID {
		t.Fatalf("expected required plugin to be seeded, got %+v", m.List())
	}
}

func TestCheckUpdatesAndBackgroundCacheWithoutAutoApply(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/andre-carbajal/plugin-minecraft-java/releases/latest" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":   "v1.2.0",
				"draft":      false,
				"prerelease": false,
				"assets":     []any{},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m.APIBase = srv.URL

	manifest := seededTestManifest("minecraft-java", "1.0.0")
	if err := m.RegisterSeeded(manifest, t.TempDir(), "https://github.com/andre-carbajal/plugin-minecraft-java"); err != nil {
		t.Fatal(err)
	}
	if m.List()[0].UpdatePolicy.Automatic {
		t.Fatal("expected automatic updates to remain disabled by default")
	}

	statuses, err := m.CheckUpdates(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 1 || !statuses[0].UpdateAvailable || statuses[0].LatestVersion != "v1.2.0" {
		t.Fatalf("unexpected update check result: %+v", statuses)
	}

	cached := m.CachedUpdateStatuses()
	if len(cached) != 1 || !cached[0].UpdateAvailable || cached[0].LatestVersion != "v1.2.0" {
		t.Fatalf("unexpected cached update statuses: %+v", cached)
	}

	// Background runUpdates populates cache without auto-installing when Automatic is false.
	m.mu.Lock()
	m.updateChecks = map[string]PluginUpdateStatus{}
	m.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.runUpdates(ctx, 5*time.Millisecond)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c := m.CachedUpdateStatuses()
		if len(c) == 1 && c[0].UpdateAvailable && c[0].LatestVersion == "v1.2.0" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if got := m.CachedUpdateStatuses(); len(got) != 1 || !got[0].UpdateAvailable {
		t.Fatalf("background check did not cache available update: %+v", got)
	}
	if m.List()[0].Version != "1.0.0" {
		t.Fatalf("background check should not auto-install when Automatic is false, got %s", m.List()[0].Version)
	}
}
