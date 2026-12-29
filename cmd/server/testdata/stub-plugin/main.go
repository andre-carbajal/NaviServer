package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

func main() {
	manifestBytes, err := os.ReadFile("manifest.json")
	if err != nil {
		os.Exit(2)
	}
	var manifest sdk.Manifest
	if json.Unmarshal(manifestBytes, &manifest) != nil {
		os.Exit(2)
	}
	peer := sdk.NewClientWithHandler(os.Stdin, os.Stdout, func(_ context.Context, method string, params json.RawMessage) (any, error) {
		switch method {
		case "handshake":
			return manifest, nil
		case "reconcile":
			return nil, nil
		case "execution.plan":
			var req sdk.ServerContext
			if err := json.Unmarshal(params, &req); err != nil {
				return nil, err
			}
			javaVersion := sdk.ConfigInt(req.Configuration, "javaVersion", 21)
			javaBin := filepath.Join(req.RuntimesPath, fmt.Sprintf("java-%d", javaVersion), "bin", "java")
			return sdk.ExecutionPlan{
				Executable:   javaBin,
				Args:         []string{"-jar", "server.jar"},
				Directory:    req.Directory,
				ReadyPattern: `Done \(`,
				Stop:         sdk.StopPlan{Command: "stop"},
			}, nil
		case "backup.policy":
			if manifest.ID == "minecraft-bedrock" {
				return sdk.BackupPolicy{
					Includes: []string{
						"server.properties",
						"allowlist.json",
						"permissions.json",
						"behavior_packs/**",
						"resource_packs/**",
						"worlds/**",
					},
				}, nil
			}
			return sdk.BackupPolicy{Includes: []string{"."}}, nil
		case "restore.prepare":
			var req sdk.RestoreContext
			if err := json.Unmarshal(params, &req); err != nil {
				return nil, err
			}
			merged := map[string]any{}
			maps.Copy(merged, req.Configuration)
			if manifest.ID == "minecraft-java" {
				port := req.Port
				if port <= 0 {
					if targetPort, ok := req.TargetConfiguration["port"].(float64); ok && targetPort > 0 {
						port = int(targetPort)
					}
				}
				if port > 0 {
					merged["port"] = port
					_ = updateServerPropertiesPort(filepath.Join(req.Directory, "server.properties"), port)
				}
			} else if manifest.ID == "minecraft-bedrock" {
				for _, key := range []string{"server-port", "server-udp-ports", "server-ip"} {
					if val, ok := req.TargetConfiguration[key]; ok {
						merged[key] = val
					}
				}
			}
			return sdk.ProvisionResult{
				Version:       req.Version,
				Configuration: merged,
			}, nil
		case sdk.MethodPrepareOnlineBackup:
			if manifest.ID == "minecraft-bedrock" {
				return nil, fmt.Errorf("bedrock server must be STOPPED before backup")
			}
			return nil, &sdk.RPCError{Code: -32601, Message: "method not found"}
		}
		return nil, &sdk.RPCError{Code: -32601, Message: "method not found"}
	}, nil)
	<-peer.Done()
}

func updateServerPropertiesPort(path string, port int) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(line, "server-port=") {
			lines[i] = fmt.Sprintf("server-port=%d", port)
			replaced = true
		}
	}
	if !replaced {
		lines = append(lines, fmt.Sprintf("server-port=%d", port))
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0600)
}
