package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"naviserver/internal/domain"

	"github.com/google/uuid"
)

type LinksHandler struct {
	*BaseHandler
}

func (h *LinksHandler) HandleCreatePublicLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ServerID string `json:"serverId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if req.ServerID == "" {
		http.Error(w, "ServerID required", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, req.ServerID, domain.PermLinksManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	existing, err := h.Store.GetPublicLinkByServerID(req.ServerID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(existing)
		return
	}

	token := uuid.NewString()
	link := &domain.PublicLink{
		Token:    token,
		ServerID: req.ServerID,
		Action:   "control",
	}

	if err := h.Store.CreatePublicLink(link); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(link)
}

func (h *LinksHandler) HandleGetPublicLink(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	if serverID == "" {
		http.Error(w, "ServerID required", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, serverID, domain.PermLinksManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	link, err := h.Store.GetPublicLinkByServerID(serverID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if link == nil {
		http.Error(w, "No public link found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(link)
}

func (h *LinksHandler) HandleDeletePublicLink(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if token == "" {
		http.Error(w, "Missing Token", http.StatusBadRequest)
		return
	}

	link, err := h.Store.GetPublicLink(token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if link == nil {
		http.Error(w, "Link not found", http.StatusNotFound)
		return
	}

	if !h.hasPermission(r, link.ServerID, domain.PermLinksManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := h.Store.DeletePublicLink(token); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *LinksHandler) HandleGetPublicServerInfo(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if token == "" {
		http.Error(w, "Missing Token", http.StatusBadRequest)
		return
	}

	link, err := h.Store.GetPublicLink(token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if link == nil {
		http.Error(w, "Invalid or expired link", http.StatusNotFound)
		return
	}

	srv, err := h.Manager.GetServer(link.ServerID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if srv == nil {
		http.Error(w, "Server not found", http.StatusNotFound)
		return
	}
	(&ServerHandler{BaseHandler: h.BaseHandler}).applyRuntimeStatus(srv)

	status := srv.Status

	response := map[string]any{
		"name":          srv.Name,
		"pluginId":      srv.PluginID,
		"typeId":        srv.TypeID,
		"capabilities":  srv.Capabilities,
		"version":       srv.Version,
		"status":        status,
		"id":            srv.ID,
		"port":          srv.Port,
		"onlinePlayers": 0,
		"maxPlayers":    0,
	}

	if status == "RUNNING" {
		stats, err := h.Supervisor.GetServerStats(srv.ID)
		if err == nil && stats != nil {
			response["onlinePlayers"] = stats.OnlinePlayers
			response["maxPlayers"] = stats.MaxPlayers
		}
	}

	if h.TunnelManager != nil {
		if addr := h.TunnelManager.GetRunningPublicAddressForServer(srv.ID); addr != "" {
			response["tunnel_address"] = addr
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *LinksHandler) HandleAccessPublicLink(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if token == "" {
		http.Error(w, "Missing Token", http.StatusBadRequest)
		return
	}

	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	link, err := h.Store.GetPublicLink(token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if link == nil {
		http.Error(w, "Invalid or expired link", http.StatusNotFound)
		return
	}

	if link.Action == "control" {
		if req.Action == "start" {
			if err := h.Supervisor.StartServer(link.ServerID); err != nil {
				writePublicLinkStartError(w, err)
				return
			}
		} else if req.Action == "stop" {
			if err := h.Supervisor.StopServer(link.ServerID); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		} else {
			http.Error(w, "Unsupported action", http.StatusBadRequest)
			return
		}
	} else if link.Action == "start" {
		if req.Action == "start" {
			if err := h.Supervisor.StartServer(link.ServerID); err != nil {
				writePublicLinkStartError(w, err)
				return
			}
		} else {
			http.Error(w, "This link only allows starting", http.StatusForbidden)
			return
		}
	} else {
		http.Error(w, "Invalid link configuration", http.StatusForbidden)
		return
	}

	w.Write([]byte(`{"status": "executed"}`))
}

func writePublicLinkStartError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "eula") || strings.Contains(lower, "consent") {
		status = http.StatusConflict
	}
	http.Error(w, err.Error(), status)
}
