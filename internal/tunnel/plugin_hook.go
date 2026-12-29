package tunnel

import (
	"context"
	"errors"
	"strings"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/domain"
	"naviserver/internal/logging"
)

// ErrTunnelsUnsupported is returned when a server's plugin declares that external
// tunnels are not supported for its server type.
var ErrTunnelsUnsupported = errors.New("tunnels are not supported for this server type")

// PluginTunnelHook lets the tunnel manager query game-specific tunnel metadata
// and notify plugins when tunnels are attached, updated, or detached without
// embedding game logic or mutating game files in the core.
type PluginTunnelHook interface {
	DescribeServerTunnel(ctx context.Context, srv *domain.Server) (sdk.TunnelDescriptor, bool)
	SyncServerTunnel(ctx context.Context, srv *domain.Server, provider string, active bool, publicAddr string, localPort int) error
}

// SetPluginHook registers the plugin tunnel hook used for capability checks and syncs.
func (m *Manager) SetPluginHook(hook PluginTunnelHook) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.pluginHook = hook
	m.mu.Unlock()
}

func (m *Manager) getPluginHook() PluginTunnelHook {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	hook := m.pluginHook
	m.mu.RUnlock()
	return hook
}

// IsServerTunnelSupported reports whether srv is eligible for external tunnels.
func (m *Manager) IsServerTunnelSupported(ctx context.Context, srv *domain.Server) bool {
	if srv == nil {
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if hook := m.getPluginHook(); hook != nil {
		if desc, ok := hook.DescribeServerTunnel(ctx, srv); ok {
			return desc.Supported
		}
	}
	return true
}

// ProtocolForServer returns the tunnel protocol ("tcp", "udp", or "both") for srv.
func (m *Manager) ProtocolForServer(ctx context.Context, srv *domain.Server) string {
	if srv == nil {
		return "tcp"
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if hook := m.getPluginHook(); hook != nil {
		if desc, ok := hook.DescribeServerTunnel(ctx, srv); ok && strings.TrimSpace(desc.Protocol) != "" {
			return strings.ToLower(strings.TrimSpace(desc.Protocol))
		}
	}
	if len(srv.Endpoints) > 0 {
		proto := strings.ToLower(strings.TrimSpace(srv.Endpoints[0].Protocol))
		if proto == "tcp" || proto == "udp" || proto == "both" {
			return proto
		}
	}
	return "tcp"
}

// LocalIPForServer returns the local IP address that a tunnel agent should forward to.
func (m *Manager) LocalIPForServer(ctx context.Context, srv *domain.Server) string {
	if srv == nil {
		return "127.0.0.1"
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if hook := m.getPluginHook(); hook != nil {
		if desc, ok := hook.DescribeServerTunnel(ctx, srv); ok && strings.TrimSpace(desc.LocalIP) != "" {
			return normalizePlayitLocalIP(desc.LocalIP)
		}
	}
	if len(srv.Endpoints) > 0 && strings.TrimSpace(srv.Endpoints[0].Host) != "" {
		return normalizePlayitLocalIP(srv.Endpoints[0].Host)
	}
	return "127.0.0.1"
}

// PlayitTunnelTypeForServer returns the Playit tunnel-type hint declared by srv's
// plugin (via TunnelDescriptor.ProviderHints["playit.tunnelType"]), if any.
func (m *Manager) PlayitTunnelTypeForServer(ctx context.Context, srv *domain.Server) string {
	if srv == nil {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if hook := m.getPluginHook(); hook != nil {
		if desc, ok := hook.DescribeServerTunnel(ctx, srv); ok && desc.ProviderHints != nil {
			if hint := strings.TrimSpace(desc.ProviderHints["playit.tunnelType"]); hint != "" {
				return hint
			}
		}
	}
	return ""
}

// SyncServerTunnel notifies the server's plugin about a tunnel state change.
func (m *Manager) SyncServerTunnel(ctx context.Context, srv *domain.Server, provider string, active bool, publicAddr string, localPort int) {
	if m == nil || srv == nil {
		return
	}
	hook := m.getPluginHook()
	if hook == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := hook.SyncServerTunnel(ctx, srv, provider, active, publicAddr, localPort); err != nil {
		logging.Component("tunnel").Warn("plugin tunnel.sync failed", "server_id", srv.ID, "provider", provider, "active", active, "error", err)
	}
}

// SyncServerForActiveTunnel notifies the server's plugin if srv currently has an enabled Playit tunnel.
func (m *Manager) SyncServerForActiveTunnel(srv *domain.Server) {
	if m == nil || m.store == nil || srv == nil {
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
		activeAddr := strings.TrimSpace(t.Hostname)
		if activeAddr == "" {
			activeAddr = "playit"
		}
		localPort := t.LocalPort
		if localPort <= 0 {
			localPort = srv.Port
		}
		m.SyncServerTunnel(context.Background(), srv, domain.TunnelProviderPlayit, true, activeAddr, localPort)
		return
	}
}
