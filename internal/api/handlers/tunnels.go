package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"naviserver/internal/domain"
	"naviserver/internal/tunnel"
)

type TunnelsHandler struct {
	*BaseHandler
}

type tunnelRequest struct {
	Name       string   `json:"name"`
	Provider   string   `json:"provider"`
	ServerID   *string  `json:"server_id"`
	BinaryPath string   `json:"binary_path"`
	LocalPort  int      `json:"local_port"`
	Hostname   string   `json:"hostname"`
	Args       []string `json:"args"`
	Enabled    *bool    `json:"enabled"`
	AutoStart  *bool    `json:"auto_start"`
	Secret     *string  `json:"secret"`
}

func (h *TunnelsHandler) normalizeTunnelRequest(req tunnelRequest, isUpdate bool, existing *domain.Tunnel) (*domain.Tunnel, bool, string) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, false, "Tunnel name is required"
	}

	provider := strings.TrimSpace(req.Provider)
	if provider == "" {
		provider = domain.TunnelProviderPlayit
	}
	if !domain.IsValidTunnelProvider(provider) {
		return nil, false, "Invalid tunnel provider (supported: playit)"
	}

	if req.LocalPort < 0 || req.LocalPort > 65535 {
		return nil, false, "local_port must be between 0 and 65535"
	}

	var serverID *string
	if req.ServerID != nil {
		trimmed := strings.TrimSpace(*req.ServerID)
		if trimmed != "" {
			if h.Store != nil {
				srv, err := h.Store.GetServerByID(trimmed)
				if err != nil || srv == nil {
					return nil, false, "Referenced server not found"
				}
			}
			serverID = &trimmed
		}
	}

	enabled := true
	if isUpdate && existing != nil {
		enabled = existing.Enabled
	}
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	autoStart := false
	if isUpdate && existing != nil {
		autoStart = existing.AutoStart
	}
	if req.AutoStart != nil {
		autoStart = *req.AutoStart
	}

	args := req.Args
	if args == nil {
		args = []string{}
	}

	updateSecret := false
	secret := ""
	if req.Secret != nil && strings.TrimSpace(*req.Secret) != "" {
		secret = strings.TrimSpace(*req.Secret)
		updateSecret = true
	}

	t := &domain.Tunnel{
		Name:       name,
		Provider:   provider,
		ServerID:   serverID,
		BinaryPath: strings.TrimSpace(req.BinaryPath),
		LocalPort:  req.LocalPort,
		Hostname:   strings.TrimSpace(req.Hostname),
		Args:       args,
		Enabled:    enabled,
		AutoStart:  autoStart,
		Secret:     secret,
	}
	if isUpdate && existing != nil {
		t.ID = existing.ID
		t.CreatedAt = existing.CreatedAt
	}
	return t, updateSecret, ""
}

func (h *TunnelsHandler) HandleListTunnels(w http.ResponseWriter, r *http.Request) {
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	views, err := h.TunnelManager.ListViews()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if views == nil {
		views = []domain.TunnelView{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tunnels": views,
	})
}

func (h *TunnelsHandler) HandleListServerTunnels(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	if serverID == "" {
		http.Error(w, "Missing server ID", http.StatusBadRequest)
		return
	}

	if !h.hasAnyPermission(r, serverID, domain.PermConsoleRead, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	views, err := h.TunnelManager.ListServerViews(serverID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if views == nil {
		views = []domain.TunnelView{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tunnels": views,
	})
}

func (h *TunnelsHandler) HandleCreateTunnel(w http.ResponseWriter, r *http.Request) {
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	var req tunnelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	t, _, errMsg := h.normalizeTunnelRequest(req, false, nil)
	if errMsg != "" {
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}

	if err := h.Store.CreateTunnel(t); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if t.Enabled && t.ServerID != nil && *t.ServerID != "" && t.HasSecret && h.Supervisor != nil && h.Supervisor.IsRunning(*t.ServerID) {
		_, _ = h.TunnelManager.Start(t.ID)
	}

	view, err := h.TunnelManager.GetView(t.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	srvID := ""
	if t.ServerID != nil {
		srvID = *t.ServerID
	}
	h.recordAudit(r, "tunnel.create", "tunnel", t.ID, srvID, map[string]any{
		"name":     t.Name,
		"provider": t.Provider,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tunnel": view,
	})
}

func (h *TunnelsHandler) HandleUpdateTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing tunnel ID", http.StatusBadRequest)
		return
	}
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	existing, err := h.Store.GetTunnel(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing == nil {
		http.Error(w, "Tunnel not found", http.StatusNotFound)
		return
	}

	var req tunnelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	t, updateSecret, errMsg := h.normalizeTunnelRequest(req, true, existing)
	if errMsg != "" {
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}

	if err := h.Store.UpdateTunnel(t, updateSecret); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if !t.Enabled {
		_, _ = h.TunnelManager.Stop(t.ID)
	} else if t.ServerID != nil && *t.ServerID != "" && t.HasSecret && h.Supervisor != nil && h.Supervisor.IsRunning(*t.ServerID) {
		_, _ = h.TunnelManager.Start(t.ID)
	}

	view, err := h.TunnelManager.GetView(t.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	srvID := ""
	if t.ServerID != nil {
		srvID = *t.ServerID
	}
	h.recordAudit(r, "tunnel.update", "tunnel", t.ID, srvID, map[string]any{
		"name":     t.Name,
		"provider": t.Provider,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tunnel": view,
	})
}

func (h *TunnelsHandler) HandleDeleteTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing tunnel ID", http.StatusBadRequest)
		return
	}
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	existing, err := h.Store.GetTunnel(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing == nil {
		http.Error(w, "Tunnel not found", http.StatusNotFound)
		return
	}

	h.TunnelManager.DeleteRuntime(id)
	if err := h.Store.DeleteTunnel(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	srvID := ""
	if existing.ServerID != nil {
		srvID = *existing.ServerID
	}
	h.recordAudit(r, "tunnel.delete", "tunnel", existing.ID, srvID, map[string]any{
		"name":     existing.Name,
		"provider": existing.Provider,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{
		"deleted": true,
	})
}

func (h *TunnelsHandler) HandleStartTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing tunnel ID", http.StatusBadRequest)
		return
	}
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	existing, err := h.Store.GetTunnel(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing == nil {
		http.Error(w, "Tunnel not found", http.StatusNotFound)
		return
	}

	view, err := h.TunnelManager.Start(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	srvID := ""
	if existing.ServerID != nil {
		srvID = *existing.ServerID
	}
	h.recordAudit(r, "tunnel.start", "tunnel", existing.ID, srvID, map[string]any{
		"name":     existing.Name,
		"provider": existing.Provider,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tunnel": view,
	})
}

func (h *TunnelsHandler) HandleStopTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing tunnel ID", http.StatusBadRequest)
		return
	}
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	existing, err := h.Store.GetTunnel(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing == nil {
		http.Error(w, "Tunnel not found", http.StatusNotFound)
		return
	}

	view, err := h.TunnelManager.Stop(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	srvID := ""
	if existing.ServerID != nil {
		srvID = *existing.ServerID
	}
	h.recordAudit(r, "tunnel.stop", "tunnel", existing.ID, srvID, map[string]any{
		"name":     existing.Name,
		"provider": existing.Provider,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tunnel": view,
	})
}

func (h *TunnelsHandler) HandleGetTunnelLogs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing tunnel ID", http.StatusBadRequest)
		return
	}
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	existing, err := h.Store.GetTunnel(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing == nil {
		http.Error(w, "Tunnel not found", http.StatusNotFound)
		return
	}

	logs := h.TunnelManager.Logs(id)
	if logs == nil {
		logs = []string{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"logs": logs,
	})
}

type playitClaimPollRequest struct {
	Code             string  `json:"code"`
	TunnelID         string  `json:"tunnel_id"`
	Name             string  `json:"name"`
	ServerID         *string `json:"server_id"`
	LocalPort        int     `json:"local_port"`
	AutoCreateTunnel bool    `json:"auto_create_tunnel"`
	Protocol         string  `json:"protocol"`
}

// HandlePlayitStatus reports whether a playitd/playit binary is installed on this host.
func (h *TunnelsHandler) HandlePlayitStatus(w http.ResponseWriter, r *http.Request) {
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}
	status := tunnel.DetectPlayitBinary("", h.TunnelManager.DataDir())
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(status)
}

// HandleInstallPlayitBinary downloads the official playitd executable for this host.
func (h *TunnelsHandler) HandleInstallPlayitBinary(w http.ResponseWriter, r *http.Request) {
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}
	binPath, err := h.TunnelManager.Playit().InstallPlayitBinary(r.Context(), h.TunnelManager.DataDir())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	h.recordAudit(r, "tunnel.playit_install", "tunnel", "playit", "", map[string]any{
		"binary_path": binPath,
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"installed":   true,
		"binary_path": binPath,
	})
}

// HandleStartPlayitClaim starts a browser claim session against api.playit.gg.
func (h *TunnelsHandler) HandleStartPlayitClaim(w http.ResponseWriter, r *http.Request) {
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}
	session, err := h.TunnelManager.Playit().StartClaim(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(session)
}

// HandlePollPlayitClaim checks claim approval and exchanges accepted sessions for an agent secret key.
func (h *TunnelsHandler) HandlePollPlayitClaim(w http.ResponseWriter, r *http.Request) {
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}
	var req playitClaimPollRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		http.Error(w, "Claim code is required", http.StatusBadRequest)
		return
	}

	client := h.TunnelManager.Playit()
	status, err := client.SetupClaim(r.Context(), code)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if status != tunnel.PlayitClaimUserAccepted {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": status,
			"linked": false,
		})
		return
	}

	secretKey, err := client.ExchangeClaim(r.Context(), code)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	var existing *domain.Tunnel
	if tid := strings.TrimSpace(req.TunnelID); tid != "" {
		existing, err = h.Store.GetTunnel(tid)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if existing == nil {
			http.Error(w, "Tunnel not found", http.StatusNotFound)
			return
		}
	}

	var serverID *string
	if req.ServerID != nil && strings.TrimSpace(*req.ServerID) != "" {
		trimmed := strings.TrimSpace(*req.ServerID)
		serverID = &trimmed
	} else if existing != nil && existing.ServerID != nil {
		serverID = existing.ServerID
	}

	localPort := req.LocalPort
	if localPort <= 0 && existing != nil {
		localPort = existing.LocalPort
	}
	proto := strings.TrimSpace(req.Protocol)
	if serverID != nil && h.Store != nil {
		if srv, srvErr := h.Store.GetServerByID(*serverID); srvErr == nil && srv != nil {
			if localPort <= 0 && srv.Port > 0 {
				localPort = srv.Port
			}
			if proto == "" && strings.Contains(strings.ToLower(srv.PluginID), "bedrock") {
				proto = "udp"
			}
		}
	}
	if localPort <= 0 {
		localPort = 25565
	}
	if proto == "" {
		proto = "tcp"
	}

	tunnelName := strings.TrimSpace(req.Name)
	if tunnelName == "" && existing != nil {
		tunnelName = existing.Name
	}
	if tunnelName == "" {
		tunnelName = "Playit.gg Tunnel"
	}

	var assignedAddr string
	var warning string
	if ensured, ensureErr := client.EnsureTunnel(r.Context(), secretKey, localPort, proto, tunnelName); ensureErr != nil {
		warning = ensureErr.Error()
	} else if ensured != nil {
		assignedAddr = ensured.PublicAddress()
	}

	var view *domain.TunnelView
	if existing != nil {
		existing.Secret = secretKey
		if strings.TrimSpace(existing.Hostname) == "" && assignedAddr != "" {
			existing.Hostname = assignedAddr
		}
		if err := h.Store.UpdateTunnel(existing, true); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if existing.Enabled && existing.ServerID != nil && *existing.ServerID != "" && h.Supervisor != nil && h.Supervisor.IsRunning(*existing.ServerID) {
			_, _ = h.TunnelManager.Start(existing.ID)
		}
		view, err = h.TunnelManager.GetView(existing.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else if req.AutoCreateTunnel || strings.TrimSpace(req.Name) != "" {
		newTunnel := &domain.Tunnel{
			Name:      tunnelName,
			Provider:  domain.TunnelProviderPlayit,
			ServerID:  serverID,
			LocalPort: localPort,
			Hostname:  assignedAddr,
			Args:      []string{},
			Enabled:   true,
			AutoStart: false,
			Secret:    secretKey,
		}
		if err := h.Store.CreateTunnel(newTunnel); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if newTunnel.Enabled && newTunnel.ServerID != nil && *newTunnel.ServerID != "" && h.Supervisor != nil && h.Supervisor.IsRunning(*newTunnel.ServerID) {
			_, _ = h.TunnelManager.Start(newTunnel.ID)
		}
		view, err = h.TunnelManager.GetView(newTunnel.ID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	auditID := "playit"
	srvID := ""
	if view != nil {
		auditID = view.ID
		if view.ServerID != nil {
			srvID = *view.ServerID
		}
	}
	h.recordAudit(r, "tunnel.playit_link", "tunnel", auditID, srvID, map[string]any{
		"public_address": assignedAddr,
		"auto_created":   existing == nil && view != nil,
	})

	resp := map[string]any{
		"status":         status,
		"linked":         true,
		"public_address": assignedAddr,
	}
	if view != nil {
		resp["tunnel"] = view
	}
	if warning != "" {
		resp["warning"] = warning
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// HandleListPlayitAgents returns all linked Playit.gg agents and their attached tunnels.
func (h *TunnelsHandler) HandleListPlayitAgents(w http.ResponseWriter, r *http.Request) {
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}
	agents, err := h.TunnelManager.ListAgents()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if agents == nil {
		agents = []domain.PlayitAgentView{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"agents": agents,
	})
}

// HandleStartPlayitAgentClaim starts a browser claim session for linking a shared Playit.gg agent.
func (h *TunnelsHandler) HandleStartPlayitAgentClaim(w http.ResponseWriter, r *http.Request) {
	h.HandleStartPlayitClaim(w, r)
}

type playitAgentClaimPollRequest struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// HandlePollPlayitAgentClaim polls claim approval and creates a PlayitAgent when UserAccepted.
func (h *TunnelsHandler) HandlePollPlayitAgentClaim(w http.ResponseWriter, r *http.Request) {
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}
	var req playitAgentClaimPollRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		http.Error(w, "Claim code is required", http.StatusBadRequest)
		return
	}

	client := h.TunnelManager.Playit()
	status, err := client.SetupClaim(r.Context(), code)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if status != tunnel.PlayitClaimUserAccepted {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": status,
			"linked": false,
		})
		return
	}

	secretKey, err := client.ExchangeClaim(r.Context(), code)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	playitAgentID := ""
	if runData, rdErr := client.GetRunData(r.Context(), secretKey); rdErr == nil && runData != nil {
		playitAgentID = strings.TrimSpace(runData.AgentID)
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Playit.gg Agent"
	}

	agentView, err := h.TunnelManager.CreateAgent(&domain.PlayitAgent{
		Name:          name,
		PlayitAgentID: playitAgentID,
		Secret:        secretKey,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "tunnel.playit_agent_create", "playit_agent", agentView.ID, "", map[string]any{
		"name":            agentView.Name,
		"playit_agent_id": agentView.PlayitAgentID,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": status,
		"linked": true,
		"agent":  agentView,
	})
}

// HandleGetPlayitAgentLogs returns the in-memory log buffer for a shared Playit.gg agent.
func (h *TunnelsHandler) HandleGetPlayitAgentLogs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing agent ID", http.StatusBadRequest)
		return
	}
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}
	agent, err := h.Store.GetPlayitAgent(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if agent == nil {
		http.Error(w, "Playit agent not found", http.StatusNotFound)
		return
	}

	logs := h.TunnelManager.LogsForAgent(id)
	if logs == nil {
		logs = []string{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"logs": logs,
	})
}

// HandleUpdatePlayitAgent renames a linked Playit.gg agent.
func (h *TunnelsHandler) HandleUpdatePlayitAgent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing agent ID", http.StatusBadRequest)
		return
	}
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}

	if err := h.Store.UpdatePlayitAgentName(id, name); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			http.Error(w, "Playit agent not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	view, err := h.TunnelManager.GetAgent(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "tunnel.playit_agent_update", "playit_agent", id, "", map[string]any{
		"name": name,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"agent": view,
	})
}

// HandleDeletePlayitAgent stops the agent, deletes its Playit tunnels, and removes it from DB.
func (h *TunnelsHandler) HandleDeletePlayitAgent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing agent ID", http.StatusBadRequest)
		return
	}
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}
	agent, err := h.Store.GetPlayitAgent(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if agent == nil {
		http.Error(w, "Playit agent not found", http.StatusNotFound)
		return
	}

	if err := h.TunnelManager.DeleteAgent(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "tunnel.playit_agent_delete", "playit_agent", agent.ID, "", map[string]any{
		"name":            agent.Name,
		"playit_agent_id": agent.PlayitAgentID,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{
		"deleted": true,
	})
}

type enableServerPlayitRequest struct {
	AgentID string `json:"agent_id"`
	Name    string `json:"name,omitempty"`
}

// HandleEnableServerPlayit binds a server to a shared Playit.gg agent and allocates a tunnel.
func (h *TunnelsHandler) HandleEnableServerPlayit(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	if serverID == "" {
		http.Error(w, "Missing server ID", http.StatusBadRequest)
		return
	}
	if !h.hasAnyPermission(r, serverID, domain.PermSettingsEdit, domain.PermPowerControl) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	var req enableServerPlayitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		http.Error(w, "agent_id is required", http.StatusBadRequest)
		return
	}

	srv, err := h.Store.GetServerByID(serverID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if srv == nil {
		http.Error(w, "Server not found", http.StatusNotFound)
		return
	}
	if h.Supervisor != nil && h.Supervisor.IsRunning(srv.ID) {
		srv.Status = "RUNNING"
	}

	view, err := h.TunnelManager.EnableForServer(r.Context(), srv, agentID, req.Name)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	h.recordAudit(r, "tunnel.server_playit_enable", "tunnel", view.ID, serverID, map[string]any{
		"agent_id":       agentID,
		"public_address": view.PublicAddress,
		"protocol":       view.Protocol,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tunnel": view,
	})
}

// HandleDisableServerPlayit unbinds Playit.gg from a server and frees its tunnel slot.
func (h *TunnelsHandler) HandleDisableServerPlayit(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	if serverID == "" {
		http.Error(w, "Missing server ID", http.StatusBadRequest)
		return
	}
	if !h.hasAnyPermission(r, serverID, domain.PermSettingsEdit, domain.PermPowerControl) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if h.TunnelManager == nil {
		http.Error(w, "Tunnel manager unavailable", http.StatusServiceUnavailable)
		return
	}

	srv, err := h.Store.GetServerByID(serverID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if srv == nil {
		http.Error(w, "Server not found", http.StatusNotFound)
		return
	}

	if err := h.TunnelManager.DisableForServer(r.Context(), serverID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "tunnel.server_playit_disable", "server", serverID, serverID, nil)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{
		"deleted": true,
	})
}
