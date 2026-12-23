package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"naviserver/internal/audit"
	"naviserver/internal/domain"
)

type AuditHandler struct {
	*BaseHandler
}

func parseAuditFilter(r *http.Request) audit.Filter {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			limit = v
		}
	}
	if limit > 200 {
		limit = 200
	}

	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			offset = v
		}
	}

	return audit.Filter{
		Limit:    limit,
		Offset:   offset,
		Action:   r.URL.Query().Get("action"),
		Actor:    r.URL.Query().Get("actor"),
		ServerID: r.URL.Query().Get("server_id"),
	}
}

func (h *AuditHandler) HandleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	if h.Store == nil {
		http.Error(w, "Audit log store unavailable", http.StatusServiceUnavailable)
		return
	}

	filter := parseAuditFilter(r)
	logs, total, err := h.Store.ListActivityLogs(filter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"logs":   logs,
		"total":  total,
		"limit":  filter.Limit,
		"offset": filter.Offset,
	})
}

func (h *AuditHandler) HandleListServerAuditLogs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing server ID", http.StatusBadRequest)
		return
	}

	if !h.hasAnyPermission(r, id, domain.PermConsoleRead, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if h.Store == nil {
		http.Error(w, "Audit log store unavailable", http.StatusServiceUnavailable)
		return
	}

	filter := parseAuditFilter(r)
	filter.ServerID = id

	logs, total, err := h.Store.ListActivityLogs(filter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"logs":   logs,
		"total":  total,
		"limit":  filter.Limit,
		"offset": filter.Offset,
	})
}
