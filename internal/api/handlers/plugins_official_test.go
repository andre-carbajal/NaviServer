package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/plugins"
	"naviserver/internal/server"
	"naviserver/internal/storage"
)

func TestPluginHandlerOfficialCatalog(t *testing.T) {
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mgr := server.NewManager(filepath.Join(root, "servers"), store, nil)
	pm, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	mgr.Plugins = pm

	manifest := sdk.Manifest{
		SchemaVersion:   1,
		ProtocolMajor:   1,
		ID:              "minecraft-java",
		Name:            "Minecraft Java",
		Version:         "1.0.0",
		NaviServerRange: "*",
		EntryPoint:      "plugin",
		Platforms:       []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		Types:           []sdk.ServerType{{ID: "minecraft-java", Name: "Minecraft Java", Configuration: sdk.Schema{Type: "object"}}},
	}
	if err := pm.RegisterSeeded(manifest, t.TempDir(), "https://github.com/andre-carbajal/plugin-minecraft-java"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if h, err := pm.Get("minecraft-java"); err == nil {
			_ = h.Close()
		}
	})

	h := &PluginHandler{BaseHandler: &BaseHandler{Store: store, Manager: mgr}}
	req := pluginRequest(http.MethodGet, "/plugins/official", "", "admin")
	rec := httptest.NewRecorder()
	h.OfficialCatalog(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}
	var catalog []plugins.OfficialPluginStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatalf("invalid JSON response: %v (%s)", err, rec.Body.String())
	}
	if len(catalog) < 2 {
		t.Fatalf("expected at least 2 official plugins, got %d", len(catalog))
	}
	foundJava := false
	for _, item := range catalog {
		if item.ID == "minecraft-java" {
			foundJava = true
			if !item.Installed || item.InstalledVersion != "1.0.0" || !item.Required || !item.Seed {
				t.Fatalf("unexpected minecraft-java status: %+v", item)
			}
		}
	}
	if !foundJava {
		t.Fatalf("minecraft-java missing from response: %+v", catalog)
	}

	// Verify 503 when plugin platform is unavailable.
	unavailable := &PluginHandler{BaseHandler: &BaseHandler{Store: store, Manager: &server.Manager{}}}
	recUnavailable := httptest.NewRecorder()
	unavailable.OfficialCatalog(recUnavailable, pluginRequest(http.MethodGet, "/plugins/official", "", "admin"))
	if recUnavailable.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when plugin manager is nil, got %d", recUnavailable.Code)
	}
}
