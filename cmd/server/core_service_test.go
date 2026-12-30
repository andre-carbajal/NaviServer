package main

import (
	"context"
	"encoding/json"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/runner"
	"naviserver/internal/storage"
	"naviserver/internal/ws"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPluginCoreServiceEnforcesOwnershipAndCommandSafety(t *testing.T) {
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	pm, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	supervisor := runner.NewSupervisor(store, ws.NewHubManager(4), filepath.Join(root, "servers"))

	for _, srv := range []domain.Server{
		{ID: "java-srv", Name: "Java", FolderName: "java-srv", PluginID: "minecraft-java", TypeID: "minecraft-java", Status: "STOPPED", CreatedAt: time.Now()},
		{ID: "bedrock-srv", Name: "Bedrock", FolderName: "bedrock-srv", PluginID: "minecraft-bedrock", TypeID: "minecraft-bedrock", Status: "STOPPED", CreatedAt: time.Now()},
	} {
		if err := store.SaveServer(&srv); err != nil {
			t.Fatal(err)
		}
	}

	handler := pluginCoreService("minecraft-java", pm, store, supervisor)

	res, err := handler(context.Background(), "core.server.stats", json.RawMessage(`{"serverId":"java-srv"}`))
	if err != nil {
		t.Fatalf("expected stats for owned server, got %v", err)
	}
	statsMap, ok := res.(map[string]any)
	if !ok || statsMap["serverId"] != "java-srv" || statsMap["running"] != false {
		t.Fatalf("unexpected stats response: %+v", res)
	}

	if _, err := handler(context.Background(), "core.server.stats", json.RawMessage(`{"serverId":"bedrock-srv"}`)); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("expected cross-plugin rejection, got %v", err)
	}

	for _, badCmd := range []string{"", "say ok\nstop", "op a\rban b"} {
		payload, _ := json.Marshal(map[string]string{"serverId": "java-srv", "command": badCmd})
		if _, err := handler(context.Background(), "core.server.command", payload); err == nil {
			t.Fatalf("expected invalid command %q to fail", badCmd)
		}
	}

	if _, err := handler(context.Background(), "core.server.command", json.RawMessage(`{"serverId":"java-srv","command":"whitelist list"}`)); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("expected stopped server error from SendCommand, got %v", err)
	}
}
