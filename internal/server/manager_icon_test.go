package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/storage"
)

func registerIconFixturePlugin(
	t *testing.T,
	pm *plugins.Manager,
	pluginID string,
	iconRel string,
	serverType sdk.ServerType,
) string {
	t.Helper()
	pluginDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(pluginDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	var imgBuf bytes.Buffer
	if err := png.Encode(&imgBuf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	iconAbs := filepath.Join(pluginDir, filepath.FromSlash(iconRel))
	if err := os.WriteFile(iconAbs, imgBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest := sdk.Manifest{
		SchemaVersion:   1,
		ID:              pluginID,
		Name:            pluginID,
		Version:         "1.0.1",
		NaviServerRange: "*",
		ProtocolMajor:   1,
		Platforms:       []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		EntryPoint:      "plugin",
		Icon:            iconRel,
		Types:           []sdk.ServerType{serverType},
	}
	b, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "manifest.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := pm.RegisterBuiltin(manifest, pluginDir); err != nil {
		t.Fatal(err)
	}
	host, _ := pm.Get(pluginID)
	t.Cleanup(func() { host.Close() })
	return iconAbs
}

func TestGetServerIconPathPolicyByIconFile(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")
	serversPath := filepath.Join(tempDir, "servers")
	store, err := storage.NewGormStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	bedrockSrv := &domain.Server{
		ID:         "srv-bedrock",
		Name:       "Bedrock",
		FolderName: "Bedrock",
		PluginID:   "minecraft-bedrock",
		ProviderID: "minecraft-bedrock",
		TypeID:     "minecraft-bedrock",
		Version:    "1.26.71",
		Port:       19132,
		Status:     "STOPPED",
		CreatedAt:  time.Now(),
	}
	javaSrv := &domain.Server{
		ID:         "srv-java",
		Name:       "Java",
		FolderName: "Java",
		PluginID:   "minecraft-java",
		ProviderID: "minecraft-java",
		TypeID:     "minecraft-java",
		Version:    "26.4.1",
		Port:       25565,
		Status:     "STOPPED",
		CreatedAt:  time.Now(),
	}
	for _, srv := range []*domain.Server{bedrockSrv, javaSrv} {
		if err := store.SaveServer(srv); err != nil {
			t.Fatalf("failed to save server %s: %v", srv.ID, err)
		}
		if err := os.MkdirAll(filepath.Join(serversPath, srv.FolderName), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	pm, err := plugins.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bedrockDefaultIcon := registerIconFixturePlugin(
		t,
		pm,
		"minecraft-bedrock",
		"assets/minecraft-bedrock.png",
		sdk.ServerType{ID: "minecraft-bedrock", Name: "Minecraft Bedrock"},
	)
	_ = registerIconFixturePlugin(
		t,
		pm,
		"minecraft-java",
		"assets/minecraft-java.png",
		sdk.ServerType{ID: "minecraft-java", Name: "Minecraft Java", IconFile: "server-icon.png"},
	)

	manager := NewManager(serversPath, store)
	manager.Plugins = pm

	// Bedrock: always uses bundled default icon and rejects custom icon modifications.
	if err := os.MkdirAll(filepath.Join(serversPath, bedrockSrv.FolderName, ".naviserver"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serversPath, bedrockSrv.FolderName, ".naviserver", "icon.png"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotBedrock, err := manager.GetServerIconPath(bedrockSrv.ID)
	if err != nil {
		t.Fatalf("expected Bedrock default plugin icon, got err: %v", err)
	}
	wantBedrockReal, _ := filepath.EvalSymlinks(bedrockDefaultIcon)
	if gotBedrock != wantBedrockReal {
		t.Fatalf("Bedrock GetServerIconPath() = %q, want %q", gotBedrock, wantBedrockReal)
	}
	if err := manager.SaveServerIcon(bedrockSrv.ID, image.NewRGBA(image.Rect(0, 0, 8, 8))); !errors.Is(err, ErrUnsupportedServerIcon) {
		t.Fatalf("expected ErrUnsupportedServerIcon for Bedrock SaveServerIcon, got %v", err)
	}
	if err := manager.DeleteServerIcon(bedrockSrv.ID); !errors.Is(err, ErrUnsupportedServerIcon) {
		t.Fatalf("expected ErrUnsupportedServerIcon for Bedrock DeleteServerIcon, got %v", err)
	}

	// Java: does NOT fall back to plugin default icon; saves/deletes server-icon.png directly.
	if gotJava, err := manager.GetServerIconPath(javaSrv.ID); err == nil {
		t.Fatalf("expected Java without server-icon.png to return error, got %q", gotJava)
	}
	if err := manager.SaveServerIcon(javaSrv.ID, image.NewRGBA(image.Rect(0, 0, 128, 128))); err != nil {
		t.Fatalf("Java SaveServerIcon failed: %v", err)
	}
	wantJavaIcon := filepath.Join(serversPath, javaSrv.FolderName, "server-icon.png")
	if gotJava, err := manager.GetServerIconPath(javaSrv.ID); err != nil || gotJava != wantJavaIcon {
		t.Fatalf("Java GetServerIconPath() = (%q, %v), want (%q, nil)", gotJava, err, wantJavaIcon)
	}
	if err := manager.DeleteServerIcon(javaSrv.ID); err != nil {
		t.Fatalf("Java DeleteServerIcon failed: %v", err)
	}
	if gotJava, err := manager.GetServerIconPath(javaSrv.ID); err == nil {
		t.Fatalf("expected Java icon after delete to be missing, got %q", gotJava)
	}
}
