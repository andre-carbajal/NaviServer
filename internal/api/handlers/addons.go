package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"naviserver/internal/domain"
	gamerecipes "naviserver/internal/recipes"
)

type AddonsHandler struct {
	*BaseHandler
}

type addonSearchRequest struct {
	Query        string   `json:"query"`
	Source       string   `json:"source"`
	Offset       int      `json:"offset"`
	Limit        int      `json:"limit"`
	GameVersion  string   `json:"gameVersion,omitempty"`
	Categories   []string `json:"categories,omitempty"`
	ReleaseTypes []string `json:"releaseTypes,omitempty"`
}

func (h *AddonsHandler) ensureManager(w http.ResponseWriter) bool {
	if h.Manager != nil && h.Manager.Plugins != nil {
		return true
	}
	http.Error(w, "Addon manager is not configured", http.StatusServiceUnavailable)
	return false
}

func (h *AddonsHandler) canManageAddons(w http.ResponseWriter, r *http.Request, serverID string) bool {
	if !h.hasPermission(r, serverID, domain.PermAddonsManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return false
	}
	return true
}

func (h *AddonsHandler) HandleListAddons(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing server id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}
	h.pluginAddons(w, r, id, "addons.list", nil, http.StatusOK, false)
}

func (h *AddonsHandler) HandleSyncAddons(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing server id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}
	h.pluginAddons(w, r, id, "addons.sync", nil, http.StatusOK, false)
}

func (h *AddonsHandler) HandleListAddonCategories(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing server id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}

	source := strings.TrimSpace(r.URL.Query().Get("source"))
	h.pluginAddons(w, r, id, "addons.categories", map[string]any{"source": source}, http.StatusOK, false)
}

func (h *AddonsHandler) HandleSearchAddons(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing server id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}

	var req addonSearchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	h.pluginAddons(w, r, id, "addons.search", map[string]any{
		"query":        req.Query,
		"source":       req.Source,
		"offset":       req.Offset,
		"limit":        req.Limit,
		"gameVersion":  req.GameVersion,
		"categories":   req.Categories,
		"releaseTypes": req.ReleaseTypes,
	}, http.StatusOK, false)
}

func (h *AddonsHandler) HandleAddonVersions(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing server id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}

	var req json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	h.pluginAddons(w, r, id, "addons.versions", map[string]any{"request": req}, http.StatusOK, false)
}

func (h *AddonsHandler) HandleInstallAddon(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing server id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}

	var req json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	h.pluginAddons(w, r, id, "addons.install", map[string]any{"request": req}, http.StatusCreated, true)
}

func (h *AddonsHandler) HandleInstallPreview(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing server id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}

	var req json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	h.pluginAddons(w, r, id, "addons.preview", map[string]any{"request": req}, http.StatusOK, false)
}

func (h *AddonsHandler) HandleDeleteAddon(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	addonID := r.PathValue("addonId")
	if id == "" || addonID == "" {
		http.Error(w, "Missing id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}

	h.pluginAddons(w, r, id, "addons.delete", map[string]any{"addonId": addonID}, http.StatusNoContent, true)
}

func (h *AddonsHandler) HandleSetAddonDisabled(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	addonID := r.PathValue("addonId")
	if id == "" || addonID == "" {
		http.Error(w, "Missing id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}

	var body struct {
		Disabled bool `json:"disabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	h.pluginAddons(w, r, id, "addons.disable", map[string]any{"addonId": addonID, "disabled": body.Disabled}, http.StatusOK, true)
}

func (h *AddonsHandler) HandleUpdateAddon(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	addonID := r.PathValue("addonId")
	if id == "" || addonID == "" {
		http.Error(w, "Missing id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}

	var body struct {
		IncludeDependencies bool `json:"includeDependencies"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	h.pluginAddons(w, r, id, "addons.update", map[string]any{"addonId": addonID, "includeDependencies": body.IncludeDependencies}, http.StatusOK, true)
}

func (h *AddonsHandler) HandleUpdateAllAddons(w http.ResponseWriter, r *http.Request) {
	if !h.ensureManager(w) {
		return
	}
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing server id", http.StatusBadRequest)
		return
	}
	if !h.canManageAddons(w, r, id) {
		return
	}

	var body struct {
		IncludeDependencies bool `json:"includeDependencies"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	h.pluginAddons(w, r, id, "addons.update-all", map[string]any{"includeDependencies": body.IncludeDependencies}, http.StatusOK, true)
}

func (h *AddonsHandler) writeAddonError(w http.ResponseWriter, err error) {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "curseforge api key is not configured"):
		http.Error(w, err.Error(), http.StatusFailedDependency)
	case strings.Contains(msg, "plugin unavailable") || strings.Contains(msg, "supervision unavailable"):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	case strings.Contains(msg, "does not support addons"):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case strings.Contains(msg, "forbidden"):
		http.Error(w, err.Error(), http.StatusForbidden)
	case strings.Contains(msg, "not found"):
		http.Error(w, err.Error(), http.StatusNotFound)
	case strings.Contains(msg, "must be stopped"):
		http.Error(w, err.Error(), http.StatusConflict)
	case strings.Contains(msg, "invalid") || strings.Contains(msg, "required"):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		if _, ok := errors.AsType[*json.SyntaxError](err); ok {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *AddonsHandler) pluginAddons(w http.ResponseWriter, r *http.Request, id, method string, extra map[string]any, status int, mutation bool) bool {
	result, handled, err := h.callAddonPlugin(r, id, method, extra, mutation)
	if !handled {
		http.Error(w, "Addon manager is not configured", http.StatusServiceUnavailable)
		return false
	}
	if err != nil {
		h.writeAddonError(w, err)
		return true
	}
	if status == http.StatusCreated || status == http.StatusNoContent || method == "addons.disable" || method == "addons.update" {
		w.WriteHeader(status)
		return true
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if len(result) == 0 {
		result = json.RawMessage(`null`)
	}
	_, _ = w.Write(result)
	return true
}

// callAddonPlugin is also reused by the version-update workflow without writing HTTP.
func (h *AddonsHandler) callAddonPlugin(r *http.Request, id, method string, extra map[string]any, mutation bool) (json.RawMessage, bool, error) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		return nil, false, nil
	}
	if h.Supervisor == nil {
		return nil, true, fmt.Errorf("plugin supervision unavailable")
	}
	srv, err := h.Manager.GetServer(id)
	if err != nil {
		return nil, true, err
	}
	if srv == nil {
		return nil, true, fmt.Errorf("server not found")
	}
	if srv.PluginID == "" {
		return nil, true, fmt.Errorf("server has no plugin association")
	}
	pluginID := srv.PluginID
	recipeServer := srv.PluginID == gamerecipes.ProviderID
	if recipeServer {
		if srv.ProviderID == "" || srv.Capabilities == nil || !srv.Capabilities.Addons {
			return nil, true, fmt.Errorf("server type does not support addons")
		}
		pluginID = srv.ProviderID
		providerRelease := h.Manager.Plugins.Acquire(pluginID)
		defer providerRelease()
	}
	release := func() {}
	if mutation {
		release, err = h.Supervisor.AcquireStopped(id)
		if err != nil {
			return nil, true, err
		}
	} else if !recipeServer {
		release = h.Manager.Plugins.Acquire(pluginID)
	}
	defer release()
	srv, err = h.Manager.GetServer(id)
	if err != nil {
		return nil, true, err
	}
	if srv == nil {
		return nil, true, fmt.Errorf("server not found")
	}
	if recipeServer && srv.ProviderID != pluginID {
		return nil, true, fmt.Errorf("recipe provider binding changed")
	}
	host, err := h.Manager.Plugins.Get(pluginID)
	if err != nil {
		return nil, true, fmt.Errorf("server plugin unavailable: %w", err)
	}
	supported := srv.Capabilities != nil && srv.Capabilities.Addons
	if !recipeServer && !supported {
		for _, t := range host.Manifest.Types {
			if t.ID == srv.TypeID && t.Capabilities.Addons && srv.Capabilities == nil {
				supported = true
			}
		}
	}
	if !supported {
		return nil, true, fmt.Errorf("server type does not support addons")
	}
	raw, err := json.Marshal(h.Supervisor.Context(srv))
	if err != nil {
		return nil, true, err
	}
	params := map[string]any{}
	if err = json.Unmarshal(raw, &params); err != nil {
		return nil, true, err
	}
	for key, value := range extra {
		switch key {
		case "query", "source", "offset", "limit", "gameVersion", "categories", "releaseTypes", "request", "addonId", "disabled", "includeDependencies":
			params[key] = value
		}
	}
	var result json.RawMessage
	if mutation {
		err = host.CallOperation(r.Context(), method, params, &result)
	} else {
		err = host.Call(r.Context(), method, params, &result)
	}
	return result, true, err
}
