package server

import (
	"bytes"
	"encoding/json"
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

func TestGetServerIconPathFallsBackToPluginIcon(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")
	serversPath := filepath.Join(tempDir, "servers")
	store, err := storage.NewGormStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	srv := &domain.Server{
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
	if err := store.SaveServer(srv); err != nil {
		t.Fatalf("failed to save server: %v", err)
	}
	serverDir := filepath.Join(serversPath, srv.FolderName)
	if err := os.MkdirAll(serverDir, 0o755); err != nil {
		t.Fatal(err)
	}

	pluginDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(pluginDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	var imgBuf bytes.Buffer
	if err := png.Encode(&imgBuf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	defaultIcon := filepath.Join(pluginDir, "assets", "minecraft-bedrock.png")
	if err := os.WriteFile(defaultIcon, imgBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest := sdk.Manifest{
		SchemaVersion:   1,
		ID:              "minecraft-bedrock",
		Name:            "Minecraft Bedrock",
		Version:         "1.0.1",
		NaviServerRange: "*",
		ProtocolMajor:   1,
		Platforms:       []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		EntryPoint:      "plugin",
		Icon:            "assets/minecraft-bedrock.png",
		Types:           []sdk.ServerType{{ID: "minecraft-bedrock", Name: "Minecraft Bedrock"}},
	}
	if b, err := json.Marshal(manifest); err != nil {
		t.Fatal(err)
	} else if err := os.WriteFile(filepath.Join(pluginDir, "manifest.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	pm, err := plugins.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := pm.RegisterBuiltin(manifest, pluginDir); err != nil {
		t.Fatal(err)
	}
	host, _ := pm.Get("minecraft-bedrock")
	t.Cleanup(func() { host.Close() })

	manager := NewManager(serversPath, store)
	manager.Plugins = pm

	got, err := manager.GetServerIconPath(srv.ID)
	if err != nil {
		t.Fatalf("expected fallback plugin icon, got err: %v", err)
	}
	wantReal, _ := filepath.EvalSymlinks(defaultIcon)
	if got != wantReal {
		t.Fatalf("GetServerIconPath() = %q, want %q", got, wantReal)
	}

	customDir := filepath.Join(serverDir, ".naviserver")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatal(err)
	}
	customIcon := filepath.Join(customDir, "icon.png")
	if err := os.WriteFile(customIcon, imgBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	gotCustom, err := manager.GetServerIconPath(srv.ID)
	if err != nil {
		t.Fatalf("expected custom icon, got err: %v", err)
	}
	if gotCustom != customIcon {
		t.Fatalf("GetServerIconPath() = %q, want custom %q", gotCustom, customIcon)
	}
}
