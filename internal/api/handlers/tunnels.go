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
	if !h.TunnelManager.IsServerTunnelSupported(r.Context(), srv) {
		http.Error(w, tunnel.ErrTunnelsUnsupported.Error(), http.StatusBadRequest)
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

	restartRequired := srv.Status == "RUNNING" && h.TunnelManager.ProtocolForServer(r.Context(), srv) == "both"

	h.recordAudit(r, "tunnel.server_playit_enable", "tunnel", view.ID, serverID, map[string]any{
		"agent_id":       agentID,
		"public_address": view.PublicAddress,
		"protocol":       view.Protocol,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tunnel":           view,
		"restart_required": restartRequired,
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
