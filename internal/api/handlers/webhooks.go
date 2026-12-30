package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"naviserver/internal/domain"
	"naviserver/internal/recipes"
	"naviserver/internal/webhooks"
)

type WebhooksHandler struct {
	*BaseHandler
}

type webhookRequest struct {
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Format  string   `json:"format"`
	Events  []string `json:"events"`
	Enabled *bool    `json:"enabled,omitempty"`
	Secret  *string  `json:"secret,omitempty"`
}

func (h *WebhooksHandler) validateWebhookRequest(ctx context.Context, req *webhookRequest) string {
	req.Name = strings.TrimSpace(req.Name)
	req.URL = strings.TrimSpace(req.URL)
	req.Format = strings.TrimSpace(strings.ToLower(req.Format))
	if req.Format == "" {
		req.Format = domain.WebhookFormatJSON
	}
	if req.Name == "" {
		return "name is required"
	}
	if req.URL == "" {
		return "url is required"
	}
	var resolver recipes.IPResolver
	if h != nil && h.Webhooks != nil {
		resolver = h.Webhooks.EffectiveResolver()
	}
	if err := recipes.ValidateWebhookURL(ctx, resolver, req.URL); err != nil {
		return err.Error()
	}
	if !domain.IsValidWebhookFormat(req.Format) {
		return "format must be json or discord"
	}
	if len(req.Events) == 0 {
		return "at least one event is required"
	}
	seen := make(map[string]struct{}, len(req.Events))
	deduped := make([]string, 0, len(req.Events))
	for _, ev := range req.Events {
		ev = strings.TrimSpace(ev)
		if !domain.IsValidWebhookEvent(ev) {
			return "unsupported webhook event: " + ev
		}
		if _, ok := seen[ev]; !ok {
			seen[ev] = struct{}{}
			deduped = append(deduped, ev)
		}
	}
	req.Events = deduped
	return ""
}

// --- Global (admin-only) routes ---

func (h *WebhooksHandler) HandleListGlobalWebhooks(w http.ResponseWriter, r *http.Request) {
	list, err := h.Store.ListWebhooks(nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if list == nil {
		list = []domain.Webhook{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"webhooks": list})
}

func (h *WebhooksHandler) HandleCreateGlobalWebhook(w http.ResponseWriter, r *http.Request) {
	h.createWebhook(w, r, nil)
}

func (h *WebhooksHandler) HandleUpdateGlobalWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing webhook ID", http.StatusBadRequest)
		return
	}
	h.updateWebhook(w, r, id, nil)
}

func (h *WebhooksHandler) HandleDeleteGlobalWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing webhook ID", http.StatusBadRequest)
		return
	}
	h.deleteWebhook(w, r, id, nil)
}

func (h *WebhooksHandler) HandleTestGlobalWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing webhook ID", http.StatusBadRequest)
		return
	}
	h.testWebhook(w, r, id, nil)
}

func (h *WebhooksHandler) HandleListGlobalDeliveries(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing webhook ID", http.StatusBadRequest)
		return
	}
	h.listDeliveries(w, r, id, nil)
}

// --- Server-scoped routes (admin or settings.edit) ---

func (h *WebhooksHandler) HandleListServerWebhooks(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	if serverID == "" {
		http.Error(w, "Missing server ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	list, err := h.Store.ListWebhooks(&serverID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if list == nil {
		list = []domain.Webhook{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"webhooks": list})
}

func (h *WebhooksHandler) HandleCreateServerWebhook(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	if serverID == "" {
		http.Error(w, "Missing server ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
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
	h.createWebhook(w, r, &serverID)
}

func (h *WebhooksHandler) HandleUpdateServerWebhook(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	webhookID := r.PathValue("webhookId")
	if serverID == "" || webhookID == "" {
		http.Error(w, "Missing server or webhook ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	h.updateWebhook(w, r, webhookID, &serverID)
}

func (h *WebhooksHandler) HandleDeleteServerWebhook(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	webhookID := r.PathValue("webhookId")
	if serverID == "" || webhookID == "" {
		http.Error(w, "Missing server or webhook ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	h.deleteWebhook(w, r, webhookID, &serverID)
}

func (h *WebhooksHandler) HandleTestServerWebhook(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	webhookID := r.PathValue("webhookId")
	if serverID == "" || webhookID == "" {
		http.Error(w, "Missing server or webhook ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	h.testWebhook(w, r, webhookID, &serverID)
}

func (h *WebhooksHandler) HandleListServerDeliveries(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	webhookID := r.PathValue("webhookId")
	if serverID == "" || webhookID == "" {
		http.Error(w, "Missing server or webhook ID", http.StatusBadRequest)
		return
	}
	if !h.hasPermission(r, serverID, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	h.listDeliveries(w, r, webhookID, &serverID)
}

// --- Shared implementation ---

func webhookMatchesScope(existing *domain.Webhook, serverID *string) bool {
	if existing == nil {
		return false
	}
	if serverID == nil {
		return existing.ServerID == nil
	}
	return existing.ServerID != nil && *existing.ServerID == *serverID
}

func (h *WebhooksHandler) createWebhook(w http.ResponseWriter, r *http.Request, serverID *string) {
	var req webhookRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if errMsg := h.validateWebhookRequest(r.Context(), &req); errMsg != "" {
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	secret := ""
	if req.Secret != nil {
		secret = strings.TrimSpace(*req.Secret)
	}

	hook := &domain.Webhook{
		ServerID: serverID,
		Name:     req.Name,
		URL:      req.URL,
		Format:   req.Format,
		Events:   req.Events,
		Enabled:  enabled,
		Secret:   secret,
	}
	if err := h.Store.CreateWebhook(hook); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	auditServerID := ""
	if serverID != nil {
		auditServerID = *serverID
	}
	h.recordAudit(r, "webhook.create", "webhook", hook.ID, auditServerID, map[string]any{
		"name":   hook.Name,
		"format": hook.Format,
		"events": hook.Events,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"webhook": hook})
}

func (h *WebhooksHandler) updateWebhook(w http.ResponseWriter, r *http.Request, id string, serverID *string) {
	existing, err := h.Store.GetWebhook(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !webhookMatchesScope(existing, serverID) {
		http.Error(w, "Webhook not found", http.StatusNotFound)
		return
	}

	var req webhookRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if errMsg := h.validateWebhookRequest(r.Context(), &req); errMsg != "" {
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}

	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	updateSecret := false
	if req.Secret != nil && strings.TrimSpace(*req.Secret) != "" {
		existing.Secret = strings.TrimSpace(*req.Secret)
		updateSecret = true
	}

	existing.Name = req.Name
	existing.URL = req.URL
	existing.Format = req.Format
	existing.Events = req.Events
	existing.Enabled = enabled

	if err := h.Store.UpdateWebhook(existing, updateSecret); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	auditServerID := ""
	if serverID != nil {
		auditServerID = *serverID
	}
	h.recordAudit(r, "webhook.update", "webhook", existing.ID, auditServerID, map[string]any{
		"name":    existing.Name,
		"enabled": existing.Enabled,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"webhook": existing})
}

func (h *WebhooksHandler) deleteWebhook(w http.ResponseWriter, r *http.Request, id string, serverID *string) {
	existing, err := h.Store.GetWebhook(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !webhookMatchesScope(existing, serverID) {
		http.Error(w, "Webhook not found", http.StatusNotFound)
		return
	}

	if err := h.Store.DeleteWebhook(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	auditServerID := ""
	if serverID != nil {
		auditServerID = *serverID
	}
	h.recordAudit(r, "webhook.delete", "webhook", id, auditServerID, map[string]any{
		"name": existing.Name,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"deleted": true})
}

func (h *WebhooksHandler) testWebhook(w http.ResponseWriter, r *http.Request, id string, serverID *string) {
	existing, err := h.Store.GetWebhook(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !webhookMatchesScope(existing, serverID) {
		http.Error(w, "Webhook not found", http.StatusNotFound)
		return
	}

	dispatcher := h.Webhooks
	if dispatcher == nil {
		dispatcher = webhooks.NewDispatcher(h.Store)
	}

	delivery, err := dispatcher.SendTest(r.Context(), existing)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"delivery": delivery})
}

func (h *WebhooksHandler) listDeliveries(w http.ResponseWriter, r *http.Request, id string, serverID *string) {
	existing, err := h.Store.GetWebhook(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !webhookMatchesScope(existing, serverID) {
		http.Error(w, "Webhook not found", http.StatusNotFound)
		return
	}

	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}

	deliveries, err := h.Store.ListWebhookDeliveries(id, limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if deliveries == nil {
		deliveries = []domain.WebhookDelivery{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"deliveries": deliveries})
}
