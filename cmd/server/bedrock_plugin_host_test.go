package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	bedrock "naviserver/internal/gameplugins/bedrock"
	"naviserver/internal/plugins"
)

// This stays provider-free: it verifies the packaged adapter's real process
// protocol and fail-closed host gate without downloading or launching BDS.
func TestBedrockPluginProcessContractAndUnsupportedHostGate(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the Bedrock package process fixture targets Linux/amd64")
	}
	root := t.TempDir()
	packageDir := filepath.Join(root, "plugins", bedrock.ID)
	if err := os.MkdirAll(packageDir, 0700); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(packageDir, bedrock.Manifest().EntryPoint), "../plugins/minecraft-bedrock")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the actual Bedrock adapter process: %v %s", err, output)
	}
	writeBuiltinIconAssets(t, bedrock.ID, packageDir)
	platform, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	if err = platform.RegisterBuiltin(bedrock.Manifest(), packageDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeStartupPlatform(platform) })
	host, err := platform.Get(bedrock.ID)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var handshake sdk.Manifest
	if err = host.Call(ctx, "handshake", nil, &handshake); err != nil {
		t.Fatalf("Bedrock package handshake: %v", err)
	}
	if handshake.ID != bedrock.ID || len(handshake.Platforms) != 1 || handshake.Platforms[0].Distribution != "ubuntu" || len(handshake.Types) != 1 || handshake.Types[0].Capabilities.Players || handshake.Types[0].Capabilities.Addons {
		t.Fatalf("Bedrock package declared an unexpected host or optional capability: %+v", handshake)
	}
	var requirements []sdk.ConsentRequirement
	if err = host.Call(ctx, "consent.requirements", nil, &requirements); err != nil {
		t.Fatalf("Bedrock consent requirements: %v", err)
	}
	if len(requirements) != 2 || requirements[0].ID != "minecraft-eula" || requirements[1].ID != "minecraft-privacy" {
		t.Fatalf("unexpected Bedrock consent requirements: %+v", requirements)
	}
	config := map[string]any{"transport": "nethernet", "server-ip": "127.0.0.1", "server-port": 19142, "server-udp-ports": "19143", "max-players": 1, "level-name": "Acceptance"}
	request := sdk.ServerContext{ServerID: "bedrock-process-fixture", Directory: filepath.Join(root, "server"), Configuration: config}
	var validated map[string]any
	if err = host.Call(ctx, "configuration.validate", request, &validated); err != nil {
		t.Fatalf("Bedrock configuration validation through the package process: %v", err)
	}
	if validated["transport"] != "nethernet" || validated["server-ip"] != "127.0.0.1" {
		t.Fatalf("validated Bedrock configuration changed its protocol/bind scope: %+v", validated)
	}
	var policy sdk.BackupPolicy
	if err = host.Call(ctx, "backup.policy", request, &policy); err != nil {
		t.Fatalf("Bedrock backup policy through the package process: %v", err)
	}
	if len(policy.Includes) == 0 || len(policy.Before) != 0 || len(policy.After) != 0 {
		t.Fatalf("unexpected Bedrock backup selection or live hooks: %+v", policy)
	}
	var metrics sdk.Metrics
	if err = host.Call(ctx, "metrics", nil, &metrics); err != nil {
		t.Fatalf("Bedrock common metrics contract: %v", err)
	}
	if metrics.Players != nil || len(metrics.Additional) != 0 {
		t.Fatalf("Bedrock reported undeclared optional metrics: %+v", metrics)
	}
	var plan sdk.ExecutionPlan
	err = host.Call(ctx, "execution.plan", request, &plan)
	if err == nil || (!strings.Contains(err.Error(), "host is unsupported") && !strings.Contains(err.Error(), "BDS executable missing")) {
		t.Fatalf("execution must reject this host or the intentionally absent game binary: %v", err)
	}
}
