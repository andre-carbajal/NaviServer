package tunnel

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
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

// SyncBedrockServerForActiveTunnel reapplies the Playit NetherNet public IP/port
// mapping to server.properties if srv currently has an enabled Playit tunnel.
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
		allocatedAddr := strings.TrimSpace(t.Hostname)
		if t.AgentID != nil && strings.TrimSpace(*t.AgentID) != "" {
			if agent, err := m.store.GetPlayitAgent(*t.AgentID); err == nil && agent != nil && strings.TrimSpace(agent.Secret) != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				rd, rdErr := m.Playit().GetRunData(ctx, agent.Secret)
				cancel()
				if rdErr == nil && rd != nil {
					for i := range rd.Tunnels {
						pt := &rd.Tunnels[i]
						if (t.PlayitTunnelID != "" && pt.ID == t.PlayitTunnelID) || (t.LocalPort > 0 && pt.LocalPort == t.LocalPort) {
							if alloc := strings.TrimSpace(pt.AllocatedAddress()); alloc != "" {
								allocatedAddr = alloc
							}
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
		if allocatedAddr != "" {
			m.SyncBedrockServerProperties(srv, allocatedAddr)
			return
		}
	}
}

// SyncBedrockServerProperties configures server-public-ip and server-udp-ports
// in a Bedrock NetherNet server's server.properties so BDS advertises the
// Playit public endpoint and shares a single local UDP port matching server-port.
// Passing an empty publicAddr clears server-public-ip and restores the local
// server-udp-ports value from srv.Configuration.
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
	updates := map[string]string{}
	publicAddr = strings.TrimSpace(publicAddr)
	if publicAddr != "" {
		host, portStr, splitErr := net.SplitHostPort(publicAddr)
		if splitErr != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(portStr) == "" {
			return
		}
		publicPort, convErr := strconv.Atoi(portStr)
		if convErr != nil || publicPort < 1 || publicPort > 65535 {
			return
		}
		publicIP := resolveIPv4OrHost(host)
		if publicIP == "" {
			logging.Component("tunnel").Warn("could not resolve Playit public IP for Bedrock NetherNet mapping", "server_id", srv.ID, "host", host)
			return
		}
		updates["server-public-ip"] = publicIP
		updates["server-udp-ports"] = fmt.Sprintf("%d:%d", publicPort, localPort)
	} else {
		updates["server-public-ip"] = ""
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

func resolveIPv4OrHost(host string) string {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
		return ip.String()
	}
	if ips, err := net.LookupIP(host); err == nil && len(ips) > 0 {
		if ip := pickIPv4OrFirst(ips); ip != "" {
			return ip
		}
	}
	// Local DNS resolvers (e.g. systemd-resolved / AdGuard) can negatively cache
	// brand-new Playit hostnames right after creation. Fall back to public DNS.
	for _, server := range []string{"1.1.1.1:53", "8.8.8.8:53"} {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		resolver := &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "udp", server)
			},
		}
		ips, err := resolver.LookupIP(ctx, "ip4", host)
		cancel()
		if err == nil && len(ips) > 0 {
			if ip := pickIPv4OrFirst(ips); ip != "" {
				return ip
			}
		}
	}
	return ""
}

func pickIPv4OrFirst(ips []net.IP) string {
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
	}
	if len(ips) > 0 {
		return ips[0].String()
	}
	return ""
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
