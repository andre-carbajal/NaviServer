package tunnel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"naviserver/internal/domain"
)

func TestSyncBedrockServerPropertiesForPlayitNetherNet(t *testing.T) {
	dataDir := t.TempDir()
	srvDir := filepath.Join(dataDir, "servers", "bedrock-test")
	if err := os.MkdirAll(srvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	propsPath := filepath.Join(srvDir, "server.properties")
	initial := "server-port=25565\nserver-udp-ports=25565-25574\ntransport=nethernet\n"
	if err := os.WriteFile(propsPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(nil, 23008)
	mgr.SetDataDir(dataDir)
	srv := &domain.Server{
		ID:            "srv-bds",
		FolderName:    "bedrock-test",
		PluginID:      "minecraft-bedrock",
		Port:          25565,
		Configuration: json.RawMessage(`{"transport":"nethernet","server-udp-ports":"25565-25574"}`),
	}

	mgr.SyncBedrockServerProperties(srv, "lotion-reciprocal.tun.ply.gg:19132")
	gotBytes, err := os.ReadFile(propsPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(gotBytes)
	if !strings.Contains(got, "server-public-ip=\n") && !strings.HasSuffix(got, "server-public-ip=") {
		t.Fatalf("expected empty server-public-ip for Playit NetherNet, got:\n%s", got)
	}
	if !strings.Contains(got, "server-udp-ports=25565\n") && !strings.HasSuffix(got, "server-udp-ports=25565") {
		t.Fatalf("expected single-port server-udp-ports=25565 for Playit NetherNet, got:\n%s", got)
	}

	mgr.SyncBedrockServerProperties(srv, "")
	restoredBytes, err := os.ReadFile(propsPath)
	if err != nil {
		t.Fatal(err)
	}
	restored := string(restoredBytes)
	if !strings.Contains(restored, "server-public-ip=") || !strings.Contains(restored, "server-udp-ports=25565-25574") {
		t.Fatalf("expected local Bedrock properties restored on disable, got:\n%s", restored)
	}
}
