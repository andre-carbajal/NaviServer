package tunnel

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/logging"
)

// PlayitProtocolForServer returns the Playit tunnel protocol required for srv.
// Modern Minecraft Bedrock Dedicated Server (NetherNet) requires both TCP
// (HTTP signaling on server-port) and UDP (gameplay on server-udp-ports)
// forwarded to the same local port, whereas legacy RakNet uses UDP only and
// Java uses TCP.
func PlayitProtocolForServer(srv *domain.Server) string {
	if srv == nil {
		return "tcp"
	}
	if !strings.Contains(strings.ToLower(srv.PluginID+srv.Loader), "bedrock") {
		return "tcp"
	}
	if len(srv.Configuration) > 0 {
		var conf map[string]any
		if json.Unmarshal(srv.Configuration, &conf) == nil {
			if transport, ok := conf["transport"].(string); ok && strings.EqualFold(strings.TrimSpace(transport), "raknet") {
				return "udp"
			}
		}
	}
	return "both"
}

// SyncBedrockServerForActiveTunnel reapplies the Playit NetherNet single-port
// UDP setting to server.properties if srv currently has an enabled Playit tunnel.
func (m *Manager) SyncBedrockServerForActiveTunnel(srv *domain.Server) {
	if m == nil || m.store == nil || srv == nil || PlayitProtocolForServer(srv) != "both" {
		return
	}
	tunnels, err := m.store.ListTunnelsByServerID(srv.ID)
	if err != nil {
		return
	}
	for _, t := range tunnels {
		if !t.Enabled || t.Provider != domain.TunnelProviderPlayit {
			continue
		}
		if t.AgentID != nil && strings.TrimSpace(*t.AgentID) != "" {
			if agent, err := m.store.GetPlayitAgent(*t.AgentID); err == nil && agent != nil && strings.TrimSpace(agent.Secret) != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				rd, rdErr := m.Playit().GetRunData(ctx, agent.Secret)
				cancel()
				if rdErr == nil && rd != nil {
					for i := range rd.Tunnels {
						pt := &rd.Tunnels[i]
						if (t.PlayitTunnelID != "" && pt.ID == t.PlayitTunnelID) || (t.LocalPort > 0 && pt.LocalPort == t.LocalPort) {
							if pub := strings.TrimSpace(pt.PublicAddress()); pub != "" && pub != strings.TrimSpace(t.Hostname) {
								t.Hostname = pub
								_ = m.store.UpdateTunnel(&t, false)
							}
							break
						}
					}
				}
			}
		}
		if strings.TrimSpace(t.Hostname) != "" {
			m.SyncBedrockServerProperties(srv, strings.TrimSpace(t.Hostname))
			return
		}
	}
}

// SyncBedrockServerProperties configures server-udp-ports and server-public-ip
// in a Bedrock NetherNet server's server.properties for Playit.gg's
// nethernet-with-signaling tunnel. Per Playit's specification, the tunnel
// carries TCP signaling and UDP gameplay on a single port and Playit's edge
// signaling proxy rewrites the public endpoint, so BDS must bind UDP to the
// local game port alone (server-udp-ports=<localPort>) with server-public-ip
// left empty. Passing an empty publicAddr restores the configured local
// server-udp-ports value.
func (m *Manager) SyncBedrockServerProperties(srv *domain.Server, publicAddr string) {
	if m == nil || srv == nil || PlayitProtocolForServer(srv) != "both" {
		return
	}
	m.mu.RLock()
	dataDir := m.dataDir
	m.mu.RUnlock()
	if strings.TrimSpace(dataDir) == "" || strings.TrimSpace(srv.FolderName) == "" {
		return
	}
	propsPath := filepath.Join(dataDir, "servers", srv.FolderName, "server.properties")
	raw, err := os.ReadFile(propsPath)
	if err != nil {
		return
	}

	localPort := srv.Port
	if localPort <= 0 {
		localPort = 19132
	}
	updates := map[string]string{
		"server-public-ip": "",
	}
	if strings.TrimSpace(publicAddr) != "" {
		updates["server-udp-ports"] = strconv.Itoa(localPort)
	} else {
		restoredUDP := strconv.Itoa(localPort)
		if len(srv.Configuration) > 0 {
			var conf map[string]any
			if json.Unmarshal(srv.Configuration, &conf) == nil {
				if v, ok := conf["server-udp-ports"].(string); ok && strings.TrimSpace(v) != "" {
					restoredUDP = strings.TrimSpace(v)
				}
			}
		}
		updates["server-udp-ports"] = restoredUDP
	}

	if err := patchPropertiesFile(propsPath, raw, updates); err != nil {
		logging.Component("tunnel").Warn("failed to update Bedrock server.properties for Playit tunnel", "server_id", srv.ID, "error", err)
		return
	}
	logging.Component("tunnel").Info("updated Bedrock NetherNet server.properties for Playit tunnel", "server_id", srv.ID, "server_public_ip", updates["server-public-ip"], "server_udp_ports", updates["server-udp-ports"])
}

func patchPropertiesFile(path string, raw []byte, updates map[string]string) error {
	lines := strings.Split(string(raw), "\n")
	seen := make(map[string]bool, len(updates))
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, _, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if val, exists := updates[key]; exists {
			lines[i] = fmt.Sprintf("%s=%s", key, val)
			seen[key] = true
		}
	}
	for key, val := range updates {
		if !seen[key] {
			lines = append(lines, fmt.Sprintf("%s=%s", key, val))
		}
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".properties-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(strings.Join(lines, "\n")); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
