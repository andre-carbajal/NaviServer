package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/plugins"
)

func TestPreparedTerrariaAndHytalePluginsHandshakeAndRPC(t *testing.T) {
	devRoot := filepath.Join("..", "..", "dist", "dev", "plugins")
	cases := []struct {
		id         string
		repo       string
		typeID     string
		wantProto  string
		wantTunnel string
	}{
		{
			id:         "terraria",
			repo:       "https://github.com/andre-carbajal/plugin-terraria",
			typeID:     "terraria-mobile",
			wantProto:  "tcp",
			wantTunnel: "terraria",
		},
		{
			id:         "hytale",
			repo:       "https://github.com/andre-carbajal/plugin-hytale",
			typeID:     "hytale",
			wantProto:  "udp",
			wantTunnel: "hytale",
		},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			pkgDir, err := filepath.Abs(filepath.Join(devRoot, tc.id))
			if err != nil {
				t.Fatal(err)
			}
			manifestBytes, err := os.ReadFile(filepath.Join(pkgDir, "manifest.json"))
			if err != nil {
				t.Skipf("dev plugin package not prepared at %s: %v", pkgDir, err)
			}
			var manifest sdk.Manifest
			if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
				t.Fatal(err)
			}
			if err := sdk.ValidateManifest(manifest); err != nil {
				t.Fatalf("manifest validation failed: %v", err)
			}

			pm, err := plugins.NewManager(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := pm.RegisterSeeded(manifest, pkgDir, tc.repo); err != nil {
				t.Fatalf("RegisterSeeded failed: %v", err)
			}
			host, err := pm.Get(tc.id)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = host.Close() })

			ctx := context.Background()
			var reqs []sdk.ConsentRequirement
			if err := host.Call(ctx, "consent.requirements", sdk.ServerContext{TypeID: tc.typeID}, &reqs); err != nil {
				t.Fatalf("consent.requirements failed: %v", err)
			}

			var policy sdk.BackupPolicy
			if err := host.Call(ctx, "backup.policy", sdk.ServerContext{TypeID: tc.typeID}, &policy); err != nil {
				t.Fatalf("backup.policy failed: %v", err)
			}
			if len(policy.Includes) == 0 {
				t.Fatalf("expected non-empty backup policy includes for %s", tc.id)
			}

			var tunnelDesc sdk.TunnelDescriptor
			if err := host.Call(ctx, sdk.MethodTunnelDescribe, sdk.ServerContext{TypeID: tc.typeID, Port: 7777}, &tunnelDesc); err != nil {
				t.Fatalf("tunnel.describe failed: %v", err)
			}
			if !tunnelDesc.Supported || tunnelDesc.Protocol != tc.wantProto || tunnelDesc.ProviderHints["playit.tunnelType"] != tc.wantTunnel {
				t.Fatalf("unexpected tunnel descriptor: %+v", tunnelDesc)
			}

			if tc.id == "terraria" {
				ipField := manifest.Types[0].Configuration.Properties["ip"]
				if ipField.Title != "Bind IP Address" || ipField.Description == "" {
					t.Fatalf("unexpected prepared Terraria ip schema: %+v", ipField)
				}
			}

			if tc.id == "hytale" && runtime.GOOS == "linux" {
				t.Setenv("XDG_CONFIG_HOME", t.TempDir())
				// Spawn a fresh manager so the child process inherits isolated XDG_CONFIG_HOME.
				isoPM, err := plugins.NewManager(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				if err := isoPM.RegisterSeeded(manifest, pkgDir, tc.repo); err != nil {
					t.Fatalf("isolated RegisterSeeded failed: %v", err)
				}
				isoHost, err := isoPM.Get(tc.id)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = isoHost.Close() })

				var opts struct {
					Authenticated bool     `json:"authenticated"`
					AuthPending   bool     `json:"authPending"`
					Versions      []string `json:"versions"`
				}
				if err := isoHost.Call(ctx, "create.options", map[string]any{
					"typeId": "hytale",
					"params": map[string]any{"patchline": "release", "version": "2026.05.13-99ade04"},
				}, &opts); err != nil {
					t.Fatalf("create.options with version failed: %v", err)
				}
				if opts.Authenticated || opts.AuthPending || len(opts.Versions) != 0 {
					t.Fatalf("expected non-pending unauthenticated create.options result, got %+v", opts)
				}
			}
		})
	}
}
