package handlers

import (
	"naviserver/internal/domain"
	"net/http"
	"strings"
)

type WSHandler struct {
	*BaseHandler
}

func (h *WSHandler) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}
	claims, ok := r.Context().Value(domain.UserContextKey).(map[string]string)
	if !ok || claims["id"] == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	if strings.HasPrefix(r.URL.Path, "/ws/servers/") {
		if !h.hasPermission(r, id, domain.PermConsoleRead) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		canWrite := h.hasPermission(r, id, domain.PermConsoleWrite)
		h.HubManager.GetHub(id).ServeWsWithWritePermission(w, r, canWrite)
		return
	}
	h.HubManager.GetProgressHub(claims["id"], id).ServeWs(w, r)
}
