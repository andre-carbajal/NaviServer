package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"naviserver/internal/domain"
	"naviserver/internal/logging"
	"naviserver/internal/operations"
	"naviserver/internal/plugins"
	gamerecipes "naviserver/internal/recipes"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

type PluginHandler struct{ *BaseHandler }

func (h *PluginHandler) OfficialCatalog(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		h.writeError(w, http.StatusServiceUnavailable, "plugin platform unavailable")
		return
	}
	h.writeJSON(w, http.StatusOK, h.Manager.Plugins.OfficialCatalog())
}

func (h *PluginHandler) CheckUpdates(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		h.writeError(w, http.StatusServiceUnavailable, "plugin platform unavailable")
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	refresh := r.Method == http.MethodPost || strings.EqualFold(r.URL.Query().Get("refresh"), "true")
	if refresh {
		statuses, err := h.Manager.Plugins.CheckUpdates(r.Context(), id)
		if err != nil {
			h.writeError(w, http.StatusNotFound, err.Error())
			return
		}
		h.writeJSON(w, http.StatusOK, statuses)
		return
	}
	statuses := h.Manager.Plugins.CachedUpdateStatuses()
	if id != "" {
		filtered := make([]plugins.PluginUpdateStatus, 0, 1)
		for _, s := range statuses {
			if s.PluginID == id {
				filtered = append(filtered, s)
			}
		}
		statuses = filtered
	}
	h.writeJSON(w, http.StatusOK, statuses)
}

func (h *PluginHandler) Management(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		h.writeError(w, http.StatusServiceUnavailable, "plugin platform unavailable")
		return
	}
	manager := h.Manager.Plugins
	id := r.PathValue("id")
	switch {
	case r.URL.Path == "/plugins/github-credentials":
		switch r.Method {
		case "GET":
			h.writeJSON(w, http.StatusOK, map[string]bool{"configured": manager.HasGitHubToken()})
		case "PUT":
			var body struct {
				Token string `json:"token"`
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				h.writeError(w, http.StatusBadRequest, "invalid request")
				return
			}
			if err := manager.SetGitHubToken(body.Token); err != nil {
				h.writeError(w, http.StatusConflict, err.Error())
				return
			}
			h.writeJSON(w, http.StatusOK, map[string]bool{"configured": manager.HasGitHubToken()})
		case "DELETE":
			if err := manager.SetGitHubToken(""); err != nil {
				h.writeError(w, http.StatusConflict, err.Error())
				return
			}
			h.writeJSON(w, http.StatusOK, map[string]bool{"configured": false})
		}
	case r.Method == "GET":
		h.writeJSON(w, http.StatusOK, manager.List())
	case r.Method == "DELETE":
		if err := manager.Remove(id); err != nil {
			h.writeError(w, http.StatusConflict, err.Error())
			return
		}
		h.recordAudit(r, "plugin.uninstall", "plugin", id, "", nil)
		w.WriteHeader(204)
	case r.Method == "PUT":
		var body struct {
			Auto          bool `json:"auto"`
			IntervalHours int  `json:"intervalHours"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			h.writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		if err := manager.SetPolicy(id, body.Auto, body.IntervalHours); err != nil {
			h.writeError(w, http.StatusConflict, err.Error())
			return
		}
		h.writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
	case r.Method == "POST":
		var body struct {
			Repository, Version string
			Async               bool `json:"async"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			h.writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		async := body.Async || strings.EqualFold(r.URL.Query().Get("async"), "true") || r.URL.Query().Get("async") == "1"
		if async && h.Manager.Jobs != nil {
			claims, _ := h.userClaims(r)
			ownerID := claims["id"]
			kind := "plugin-install"
			targetID := strings.TrimSpace(body.Repository)
			if id != "" {
				kind = "plugin-update"
				targetID = id
			}
			auditReq := r.Clone(context.Background())
			job, err := h.Manager.Jobs.Start(kind, targetID, ownerID, func(ctx context.Context, opID string) (any, error) {
				progress := func(percent float64, message string) {
					h.Manager.Jobs.Progress(sdk.Progress{OperationID: opID, Percent: percent, Message: message})
				}
				if id == "" {
					record, installErr := manager.InstallWithProgress(ctx, body.Repository, body.Version, progress)
					if installErr != nil {
						return nil, installErr
					}
					h.recordAudit(auditReq, "plugin.install", "plugin", record.Manifest.ID, "", map[string]any{
						"repository": body.Repository,
						"version":    record.Version,
					})
					return record, nil
				}
				record, updateErr := manager.UpdateWithProgress(ctx, id, body.Version, progress)
				if updateErr != nil {
					return nil, updateErr
				}
				h.recordAudit(auditReq, "plugin.update", "plugin", record.Manifest.ID, "", map[string]any{
					"version": record.Version,
				})
				h.emitWebhook(domain.WebhookEventPluginUpdated, "", map[string]any{
					"plugin_id": record.Manifest.ID,
					"version":   record.Version,
				})
				return record, nil
			})
			if err != nil {
				h.writeError(w, http.StatusConflict, err.Error())
				return
			}
			h.writeJSON(w, http.StatusAccepted, map[string]string{"id": job.ID, "status": job.State})
			return
		}
		if id == "" {
			record, err := manager.Install(r.Context(), body.Repository, body.Version)
			if err != nil {
				h.writeError(w, http.StatusConflict, err.Error())
				return
			}
			h.recordAudit(r, "plugin.install", "plugin", record.Manifest.ID, "", map[string]any{
				"repository": body.Repository,
				"version":    record.Version,
			})
			h.writeJSON(w, http.StatusOK, record)
		} else {
			record, err := manager.Update(r.Context(), id, body.Version)
			if err != nil {
				h.writeError(w, http.StatusConflict, err.Error())
				return
			}
			h.recordAudit(r, "plugin.update", "plugin", record.Manifest.ID, "", map[string]any{
				"version": record.Version,
			})
			h.emitWebhook(domain.WebhookEventPluginUpdated, "", map[string]any{
				"plugin_id": record.Manifest.ID,
				"version":   record.Version,
			})
			h.writeJSON(w, http.StatusOK, record)
		}
	}
}
func (h *PluginHandler) Types(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		h.writeJSON(w, http.StatusOK, []any{})
		return
	}
	result, err := h.Manager.Plugins.ServerTypes()
	if err != nil {
		h.writeError(w, http.StatusServiceUnavailable, "server type registry unavailable")
		return
	}
	h.writeJSON(w, http.StatusOK, result)
}

// Recipes imports and lists administrator-reviewed local recipe documents.
func (h *PluginHandler) Recipes(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		h.writeError(w, http.StatusServiceUnavailable, "recipe registry unavailable")
		return
	}
	if r.Method == http.MethodGet {
		revisions, err := h.Manager.Plugins.RecipeRevisions()
		if err != nil {
			h.writeError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		h.writeJSON(w, http.StatusOK, revisions)
		return
	}
	if r.Method != http.MethodPost {
		h.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, gamerecipes.MaxDocument+1))
	if err != nil || len(raw) > gamerecipes.MaxDocument {
		h.writeError(w, http.StatusRequestEntityTooLarge, "recipe document too large or unreadable")
		return
	}
	revision, err := h.Manager.Plugins.ImportRecipe(raw)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "immutable") || strings.Contains(err.Error(), "already owned") {
			status = http.StatusConflict
		}
		h.writeError(w, status, err.Error())
		return
	}
	h.writeJSON(w, http.StatusCreated, revision)
}

func (h *PluginHandler) RecipeTerms(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		h.writeError(w, http.StatusServiceUnavailable, "recipe registry unavailable")
		return
	}
	ref := gamerecipes.Ref{ID: r.PathValue("id"), Version: r.PathValue("version"), Digest: r.URL.Query().Get("digest")}
	revision, err := h.Manager.Plugins.ResolveRecipe(ref)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h.writeJSON(w, http.StatusOK, revision.Document.Terms)
}
func (h *PluginHandler) Contributions(w http.ResponseWriter, r *http.Request) {
	result := []map[string]any{}
	if h.Manager.Plugins != nil {
		for _, record := range h.Manager.Plugins.List() {
			if len(record.UI) == 0 {
				continue
			}
			result = append(result, map[string]any{"pluginId": record.Manifest.ID, "version": record.Version, "ui": record.UI})
		}
	}
	h.writeJSON(w, http.StatusOK, result)
}
func (h *PluginHandler) Provision(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		server.ProvisionRequest
		ImportPath json.RawMessage `json:"importPath"`
	}
	if json.NewDecoder(r.Body).Decode(&payload) != nil {
		h.writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if payload.ImportPath != nil {
		h.writeError(w, http.StatusBadRequest, "importPath is not supported for server creation")
		return
	}
	request := payload.ProvisionRequest
	claims, _ := h.userClaims(r)
	request.ActorID = claims["id"]
	request.RequestID = strings.TrimSpace(request.RequestID)
	for i := range request.Consent {
		request.Consent[i].UserID = claims["id"]
		request.Consent[i].AcceptedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if request.PluginID != gamerecipes.ProviderID {
		if h.Manager == nil || h.Manager.Plugins == nil {
			h.writeError(w, http.StatusServiceUnavailable, "plugin registry unavailable")
			return
		}
		host, err := h.Manager.Plugins.Get(request.PluginID)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		creationAvailable := false
		for _, contribution := range host.Manifest.UI {
			if contribution.Scope == "create" && contribution.TypeID == request.TypeID {
				creationAvailable = true
				break
			}
		}
		if !creationAvailable {
			h.writeError(w, http.StatusBadRequest, "server type is not available for plugin-based creation")
			return
		}
	}
	if h.Manager.Jobs == nil {
		h.writeError(w, http.StatusServiceUnavailable, "operation registry unavailable")
		return
	}
	if request.PluginID == gamerecipes.ProviderID && strings.TrimSpace(request.RequestID) == "" {
		h.writeError(w, http.StatusBadRequest, "recipe provisioning requires a requestId for safe retries")
		return
	}
	run := func(ctx context.Context, id string) (any, error) {
		request.OperationID = id
		return h.Manager.Provision(ctx, request)
	}
	var operationID string
	if request.RequestID == "" {
		job, err := h.Manager.Jobs.Start("provision", request.PluginID, claims["id"], run)
		if err != nil {
			h.writeError(w, http.StatusServiceUnavailable, "operation could not be persisted")
			return
		}
		operationID = job.ID
	} else {
		fingerprint, err := provisionFingerprint(request)
		if err != nil {
			h.writeError(w, http.StatusBadRequest, "invalid provision request")
			return
		}
		job, err := h.Manager.Jobs.StartIdempotent("provision", request.PluginID, claims["id"], request.RequestID, fingerprint, run)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, operations.ErrIdempotencyConflict) {
				status = http.StatusConflict
			}
			h.writeError(w, status, err.Error())
			return
		}
		operationID = job.ID
	}
	h.writeJSON(w, http.StatusAccepted, map[string]string{"id": operationID, "status": "running"})

}

func provisionFingerprint(request server.ProvisionRequest) (string, error) {
	type receipt struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	}
	receipts := make([]receipt, 0, len(request.Consent))
	for _, item := range request.Consent {
		receipts = append(receipts, receipt{ID: item.ID, Version: item.Version})
	}
	sort.Slice(receipts, func(i, j int) bool { return receipts[i].ID < receipts[j].ID })
	canonical, err := json.Marshal(struct {
		Name          string           `json:"name"`
		PluginID      string           `json:"pluginId"`
		TypeID        string           `json:"typeId"`
		Version       string           `json:"version"`
		Configuration map[string]any   `json:"configuration"`
		Consent       []receipt        `json:"consent"`
		Recipe        *gamerecipes.Ref `json:"recipe,omitempty"`
	}{request.Name, request.PluginID, request.TypeID, request.Version, request.Configuration, receipts, request.Recipe})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(canonical)
	return hex.EncodeToString(digest[:]), nil
}
func (h *PluginHandler) Consent(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		h.writeError(w, http.StatusServiceUnavailable, "plugin platform unavailable")
		return
	}
	host, err := h.Manager.Plugins.Get(r.PathValue("id"))
	if err != nil {
		h.writeError(w, http.StatusConflict, err.Error())
		return
	}
	var requirements []sdk.ConsentRequirement
	err = host.Call(r.Context(), "consent.requirements", sdk.ServerContext{TypeID: r.URL.Query().Get("typeId")}, &requirements)
	if err != nil {
		h.writeError(w, http.StatusConflict, err.Error())
		return
	}
	h.writeJSON(w, http.StatusOK, requirements)
}

func (h *PluginHandler) PluginConfiguration(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil || h.Store == nil {
		h.writeError(w, http.StatusServiceUnavailable, "plugin configuration unavailable")
		return
	}
	id := r.PathValue("id")
	host, err := h.Manager.Plugins.Get(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if host.Manifest.PluginConfiguration == nil {
		http.NotFound(w, r)
		return
	}
	schema := *host.Manifest.PluginConfiguration
	load := func() (map[string]any, uint64, error) {
		raw, revision, err := h.Store.GetPluginConfiguration(id)
		if err != nil {
			return nil, 0, err
		}
		configuration := map[string]any{}
		if err = json.Unmarshal(raw, &configuration); err != nil || configuration == nil {
			return nil, 0, fmt.Errorf("invalid stored plugin configuration")
		}
		return sdk.ApplyDefaults(schema, configuration), revision, nil
	}
	configuration, revision, err := load()
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "plugin configuration unavailable")
		return
	}
	if r.Method == http.MethodGet {
		h.writeJSON(w, http.StatusOK, map[string]any{"schema": schema, "revision": revision, "configuration": sdk.RedactConfiguration(schema, configuration)})
		return
	}
	var body struct {
		Revision      uint64         `json:"revision"`
		Configuration map[string]any `json:"configuration"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || body.Configuration == nil {
		h.writeError(w, http.StatusBadRequest, "configuration object required")
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		h.writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if body.Revision != revision {
		h.writeError(w, http.StatusConflict, "configuration changed; reload before saving")
		return
	}
	body.Configuration = preserveSecrets(schema, configuration, body.Configuration)
	configuration = sdk.ApplyDefaults(schema, body.Configuration)
	if err = sdk.ValidateConfiguration(schema, configuration); err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	encoded, err := json.Marshal(configuration)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid configuration")
		return
	}
	if err = h.Store.UpdatePluginGlobalConfiguration(id, revision, encoded); err != nil {
		if errors.Is(err, storage.ErrStalePluginConfiguration) {
			h.writeError(w, http.StatusConflict, "configuration changed; reload before saving")
		} else {
			h.writeError(w, http.StatusInternalServerError, "plugin configuration could not be saved")
		}
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]any{"updated": true, "revision": revision + 1})
}

func (h *PluginHandler) Configuration(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil || h.Store == nil {
		h.writeError(w, http.StatusServiceUnavailable, "plugin configuration unavailable")
		return
	}
	id := r.PathValue("id")
	record, err := h.Store.GetServerByID(id)
	if err != nil || record == nil {
		h.writeError(w, http.StatusNotFound, "server not found")
		return
	}
	if record.PluginID == gamerecipes.ProviderID {
		h.writeError(w, http.StatusConflict, "recipe configuration is immutable after creation")
		return
	}
	host, err := h.Manager.Plugins.Get(record.PluginID)
	if err != nil {
		h.writeError(w, http.StatusConflict, err.Error())
		return
	}
	var serverType *sdk.ServerType
	for _, item := range host.Manifest.Types {
		if item.ID == record.TypeID {
			copy := item
			serverType = &copy
		}
	}
	if serverType == nil {
		h.writeError(w, http.StatusConflict, "server type unavailable")
		return
	}
	schema := serverType.Configuration
	var configuration map[string]any
	_ = json.Unmarshal(record.Configuration, &configuration)
	if r.Method == "GET" {
		if configuration == nil {
			configuration = map[string]any{}
		}
		clonedProps := make(map[string]sdk.Schema, len(schema.Properties))
		for k, v := range schema.Properties {
			clonedProps[k] = v
		}
		schema.Properties = clonedProps
		if h.Supervisor != nil {
			var live map[string]any
			if err := host.Call(r.Context(), "configuration.read", h.Supervisor.Context(record), &live); err == nil {
				for key, value := range live {
					if key == "_schemaOverrides" {
						applySchemaOverrides(schema.Properties, value)
						continue
					}
					if _, declared := schema.Properties[key]; declared {
						configuration[key] = value
					}
				}
			}
		}
		withDefaults := sdk.ApplyDefaults(schema, configuration)
		h.writeJSON(w, http.StatusOK, map[string]any{"schema": schema, "revision": record.ConfigurationRevision, "configuration": sdk.RedactConfiguration(schema, withDefaults), "portAllocations": serverType.PortAllocations})
		return
	}
	release, err := h.Supervisor.AcquireStopped(id)
	if err != nil {
		h.writeError(w, http.StatusConflict, err.Error())
		return
	}
	defer release()
	var body struct {
		Revision      uint64         `json:"revision"`
		Configuration map[string]any `json:"configuration"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		h.writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	latest, err := h.Store.GetServerByID(id)
	if err != nil || latest == nil {
		h.writeError(w, http.StatusNotFound, "server not found")
		return
	}
	if latest.ConfigurationRevision != body.Revision {
		h.writeError(w, http.StatusConflict, "configuration changed; reload before saving")
		return
	}
	if body.Configuration == nil {
		h.writeError(w, http.StatusBadRequest, "configuration object required")
		return
	}
	_ = json.Unmarshal(latest.Configuration, &configuration)
	body.Configuration = preserveSecrets(schema, configuration, body.Configuration)

	configuration = sdk.ApplyDefaults(schema, body.Configuration)
	assignedEndpoints := latest.Endpoints
	oldPort := latest.Port
	primaryPort := latest.Port
	var releasePorts func()
	if serverType.PortAllocations != nil {
		configuration, assignedEndpoints, primaryPort, releasePorts, err = server.PortAllocatorFor(h.Store).Prepare(*serverType, configuration, latest.Endpoints, latest.ID)
		if err != nil {
			h.writeError(w, http.StatusConflict, err.Error())
			return
		}
		defer releasePorts()
		if err = sdk.ValidateConfiguration(schema, configuration); err != nil {
			h.writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	} else if err = sdk.ValidateConfiguration(schema, configuration); err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	input := h.Supervisor.Context(latest)
	input.Configuration = configuration
	input.Port = primaryPort
	input.Endpoints = assignedEndpoints
	var output any
	if err = host.Call(r.Context(), "configuration.apply", input, &output); err != nil {
		h.writeError(w, http.StatusConflict, err.Error())
		return
	}
	raw, _ := json.Marshal(configuration)
	if serverType.PortAllocations != nil {
		err = h.Store.UpdatePluginConfigurationAndEndpoints(id, raw, assignedEndpoints, primaryPort)
	} else {
		err = h.Store.UpdatePluginConfiguration(id, raw)
	}
	if err != nil {
		h.writeError(w, http.StatusConflict, err.Error())
		return
	}
	latest.Port = primaryPort
	latest.Endpoints = assignedEndpoints
	latest.Configuration = raw
	if h.TunnelManager != nil {
		h.TunnelManager.SyncServerForActiveTunnel(latest)
		if primaryPort != oldPort {
			if syncErr := h.TunnelManager.SyncServerPort(r.Context(), latest); syncErr != nil {
				logging.Component("api").Warn("failed to sync Playit tunnel port after server configuration update", "server_id", id, "port", primaryPort, "error", syncErr)
			}
		}
	}
	h.writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}
func (h *PluginHandler) Assets(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		http.NotFound(w, r)
		return
	}
	host, err := h.Manager.Plugins.Get(r.PathValue("id"))
	if err != nil || host.Manifest.Version != r.PathValue("version") {
		http.NotFound(w, r)
		return
	}
	relative := r.PathValue("path")
	if relative == "" || path.IsAbs(relative) || filepath.IsAbs(relative) || strings.ContainsAny(relative, "\\:") {
		http.NotFound(w, r)
		return
	}
	manifestPath := path.Clean(relative)
	if manifestPath == "." || manifestPath == ".." || strings.HasPrefix(manifestPath, "../") {
		http.NotFound(w, r)
		return
	}
	clean := filepath.FromSlash(manifestPath)
	root, _ := filepath.EvalSymlinks(host.Directory)
	file, err := filepath.EvalSymlinks(filepath.Join(root, clean))
	if err != nil || !strings.HasPrefix(file, root+string(os.PathSeparator)) {
		http.NotFound(w, r)
		return
	}
	icon := manifestPath == host.Manifest.Icon
	for _, serverType := range host.Manifest.Types {
		icon = icon || manifestPath == serverType.Icon
	}
	allowed := icon
	for _, item := range host.Manifest.UI {
		if manifestPath == item.Path {
			allowed = true
		}
		for _, resource := range item.Resources {
			if manifestPath == resource {
				allowed = true
			}
		}
	}
	if manifestPath == host.Manifest.EntryPoint || path.Base(manifestPath) == "manifest.json" || strings.HasPrefix(path.Base(manifestPath), ".") {
		allowed = false
	}
	if !allowed {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if icon {
		w.Header().Set("Content-Type", "image/png")
	}
	handle, err := os.Open(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer handle.Close()
	info, err := handle.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if icon && plugins.ValidateIconFile(handle) != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), handle)
}
func (h *PluginHandler) Operations(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		h.writeError(w, http.StatusServiceUnavailable, "plugin platform unavailable")
		return
	}
	var body struct {
		ContributionID, ServerID, Method string
		PluginVersion                    string           `json:"pluginVersion"`
		ResourcePath                     string           `json:"resourcePath"`
		Recipe                           *gamerecipes.Ref `json:"recipe,omitempty"`
		Params                           json.RawMessage
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		h.writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	release := h.Manager.Plugins.Acquire(r.PathValue("id"))
	defer release()
	host, err := h.Manager.Plugins.Get(r.PathValue("id"))
	if err != nil {
		h.writeError(w, http.StatusConflict, err.Error())
		return
	}
	if body.PluginVersion == "" || body.PluginVersion != host.Manifest.Version {
		h.writeError(w, http.StatusConflict, "stale plugin contribution")
		return
	}
	var contribution *sdk.UIContribution
	for _, item := range host.Manifest.UI {
		if item.ID == body.ContributionID {
			copy := item
			contribution = &copy
		}
	}
	if contribution == nil || body.ResourcePath == "" || body.ResourcePath != contribution.Path {
		h.writeError(w, http.StatusConflict, "stale plugin contribution resource")
		return
	}
	allowed := false
	if contribution != nil {
		for _, method := range contribution.Operations {
			if method == body.Method {
				allowed = true
			}
		}
	}
	var operation *sdk.OperationDescriptor
	for _, item := range host.Manifest.Operations {
		if item.Method == body.Method {
			copy := item
			operation = &copy
		}
	}
	if !allowed || operation == nil {
		h.writeError(w, http.StatusForbidden, "operation not declared for contribution")
		return
	}
	claims, _ := h.userClaims(r)
	var serverRecord *domain.Server
	if operation.Scope == "create" {
		if claims["role"] != "admin" || operation.Permission != "admin" || contribution.Scope != "create" || contribution.TypeID == "" || body.ServerID != "" {
			h.writeError(w, http.StatusForbidden, "Forbidden")
			return
		}
		if strings.HasPrefix(contribution.TypeID, "recipe.") {
			if body.Recipe == nil {
				h.writeError(w, http.StatusForbidden, "recipe revision pin required")
				return
			}
			provider, providerErr := h.Manager.Plugins.ResolveRecipeProvider(*body.Recipe)
			serverType, typeErr := h.Manager.Plugins.ResolveType(gamerecipes.ProviderID, contribution.TypeID, body.Recipe)
			if providerErr != nil || provider == nil || provider.Record.Manifest.ID != host.Manifest.ID || typeErr != nil || !contributionHasCapabilities(*contribution, serverType.Capabilities) {
				h.writeError(w, http.StatusForbidden, "incompatible recipe provider contribution")
				return
			}
		} else if body.Recipe != nil {
			h.writeError(w, http.StatusBadRequest, "unexpected recipe revision pin")
			return
		}
	} else if operation.Scope == "global" {
		if claims["role"] != "admin" || contribution.Scope != "global" {
			h.writeError(w, http.StatusForbidden, "Forbidden")
			return
		}
	} else {
		record, err := h.Store.GetServerByID(body.ServerID)
		if err != nil || record == nil || contribution.Scope != "server" || (contribution.TypeID != "" && record.TypeID != contribution.TypeID) {
			h.writeError(w, http.StatusForbidden, "Forbidden")
			return
		}
		var capabilities sdk.Capabilities
		if record.PluginID == gamerecipes.ProviderID {
			ref := gamerecipes.Ref{ID: record.RecipeID, Version: record.RecipeVersion, Digest: record.RecipeDigest}
			provider, providerErr := h.Manager.Plugins.ResolveRecipeProvider(ref)
			serverType, typeErr := h.Manager.Plugins.ResolveType(gamerecipes.ProviderID, record.TypeID, &ref)
			if body.Recipe == nil || *body.Recipe != ref || contribution.TypeID != record.TypeID || providerErr != nil || provider == nil || provider.Record.Manifest.ID != host.Manifest.ID || typeErr != nil {
				h.writeError(w, http.StatusForbidden, "incompatible or stale recipe provider contribution")
				return
			}
			capabilities = serverType.Capabilities
		} else {
			if record.PluginID != host.Manifest.ID || body.Recipe != nil {
				h.writeError(w, http.StatusForbidden, "Forbidden")
				return
			}
			for _, item := range host.Manifest.Types {
				if item.ID == record.TypeID {
					capabilities = item.Capabilities
				}
			}
		}
		if !contributionHasCapabilities(*contribution, capabilities) {
			h.writeError(w, http.StatusForbidden, "contribution capability unavailable")
			return
		}
		if !h.checkPermission(r, body.ServerID, func(p *domain.Permission) bool {
			if operation.Permission == "power" {
				return p.CanControlPower
			}
			return p.CanViewConsole
		}) {
			h.writeError(w, http.StatusForbidden, "Forbidden")
			return
		}
		serverRecord = record
	}
	if reservedContext(body.Params) {
		h.writeError(w, http.StatusBadRequest, "operation params cannot override server context")
		return
	}
	secretValues := []string{}
	if schema := host.Manifest.PluginConfiguration; schema != nil {
		if h.Store == nil {
			h.writeError(w, http.StatusServiceUnavailable, "plugin configuration unavailable")
			return
		}
		raw, _, err := h.Store.GetPluginConfiguration(host.Manifest.ID)
		if err != nil {
			h.writeError(w, http.StatusInternalServerError, "plugin configuration unavailable")
			return
		}
		configuration := map[string]any{}
		if err = json.Unmarshal(raw, &configuration); err != nil || configuration == nil {
			h.writeError(w, http.StatusInternalServerError, "plugin configuration unavailable")
			return
		}
		secretValues = schemaSecretStrings(*schema, configuration)
	}
	secretValues = append(secretValues, serverSecretValues(host.Manifest, serverRecord)...)
	var result any
	input := h.operationInput(r, operation.Scope, contribution.TypeID, body.ServerID, serverRecord, body.Params)
	if err = host.Call(r.Context(), body.Method, input, &result); err != nil {
		h.writeError(w, http.StatusConflict, "extension operation failed")
		return
	}
	h.writeJSON(w, http.StatusOK, redactPluginSecrets(result, secretValues))
}

func (h *PluginHandler) operationInput(r *http.Request, scope, typeID, serverID string, record *domain.Server, params json.RawMessage) map[string]any {
	if scope == "create" {
		return map[string]any{"typeId": typeID, "params": params}
	}
	input := map[string]any{"serverId": serverID, "params": params}
	if scope != "server" {
		return input
	}
	if h.Supervisor != nil && record != nil {
		if encoded, err := json.Marshal(h.Supervisor.Context(record)); err == nil {
			_ = json.Unmarshal(encoded, &input)
		}
	}
	input["serverId"] = serverID
	input["params"] = params
	input["permissions"] = map[string]any{
		"canWriteConsole": h.hasPermission(r, serverID, domain.PermConsoleWrite),
	}
	return input
}

func serverSecretValues(manifest sdk.Manifest, record *domain.Server) []string {
	if record == nil || len(record.Configuration) == 0 {
		return nil
	}
	var configSchema *sdk.Schema
	for i := range manifest.Types {
		if manifest.Types[i].ID == record.TypeID {
			configSchema = &manifest.Types[i].Configuration
			break
		}
	}
	if configSchema == nil {
		return nil
	}
	values := map[string]any{}
	if json.Unmarshal(record.Configuration, &values) != nil || len(values) == 0 {
		return nil
	}
	return schemaSecretStrings(*configSchema, values)
}

func applySchemaOverrides(props map[string]sdk.Schema, raw any) {
	overrides, ok := raw.(map[string]any)
	if !ok || len(props) == 0 {
		return
	}
	for fieldName, entry := range overrides {
		fieldSchema, exists := props[fieldName]
		if !exists {
			continue
		}
		spec, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if hidden, _ := spec["hidden"].(bool); hidden {
			delete(props, fieldName)
			continue
		}
		if labelsRaw, ok := spec["enumLabels"].(map[string]any); ok {
			nextLabels := make(map[string]string, len(labelsRaw))
			for k, v := range labelsRaw {
				if text, ok := v.(string); ok {
					nextLabels[k] = text
				}
			}
			fieldSchema.EnumLabels = nextLabels
			props[fieldName] = fieldSchema
		}
	}
}

func contributionHasCapabilities(contribution sdk.UIContribution, capabilities sdk.Capabilities) bool {
	for _, capability := range contribution.RequiresCapabilities {
		if !sdk.SupportsCapability(capabilities, capability) {
			return false
		}
	}
	return true
}

func preserveSecrets(schema sdk.Schema, old, next map[string]any) map[string]any {
	for name, property := range schema.Properties {
		value, exists := next[name]
		if property.Secret && (!exists || value == "[REDACTED]") {
			next[name] = old[name]
			continue
		}
		if property.Type == "object" {
			prior, _ := old[name].(map[string]any)
			updated, ok := value.(map[string]any)
			if ok {
				next[name] = preserveSecrets(property, prior, updated)
			}
		}
		if property.Type == "array" && property.Items != nil {
			prior, _ := old[name].([]any)
			updated, _ := value.([]any)
			for i, item := range updated {
				obj, ok := item.(map[string]any)
				if ok {
					var previous map[string]any
					if i < len(prior) {
						previous, _ = prior[i].(map[string]any)
					}
					updated[i] = preserveSecrets(*property.Items, previous, obj)
				}
			}
		}
	}
	return next
}

func schemaSecretStrings(schema sdk.Schema, value any) []string {
	secrets := map[string]struct{}{}
	var collect func(sdk.Schema, any)
	collect = func(current sdk.Schema, item any) {
		if current.Secret {
			if secret, ok := item.(string); ok && secret != "" {
				secrets[secret] = struct{}{}
			}
			return
		}
		switch object := item.(type) {
		case map[string]any:
			for key, nested := range object {
				if property, ok := current.Properties[key]; ok {
					collect(property, nested)
				}
			}
		case []any:
			if current.Items != nil {
				for _, nested := range object {
					collect(*current.Items, nested)
				}
			}
		}
	}
	collect(schema, value)
	result := make([]string, 0, len(secrets))
	for secret := range secrets {
		result = append(result, secret)
	}
	return result
}

// shortcut: redact exact configured-string values only; transformed credentials require a plugin-owned output schema.
func redactPluginSecrets(value any, secrets []string) any {
	switch item := value.(type) {
	case string:
		if slices.Contains(secrets, item) {
			return "[REDACTED]"
		}
		return item
	case map[string]any:
		redacted := make(map[string]any, len(item))
		for key, nested := range item {
			redactedKey := key
			if slices.Contains(secrets, redactedKey) {
				redactedKey = "[REDACTED]"
			}
			redacted[redactedKey] = redactPluginSecrets(nested, secrets)
		}
		return redacted
	case []any:
		redacted := make([]any, len(item))
		for i, nested := range item {
			redacted[i] = redactPluginSecrets(nested, secrets)
		}
		return redacted
	default:
		return value
	}
}

func reservedContext(raw json.RawMessage) bool {
	var input any
	if len(raw) == 0 {
		return false
	}
	if json.Unmarshal(raw, &input) != nil {
		return true
	}
	var walk func(any) bool
	walk = func(value any) bool {
		switch item := value.(type) {
		case map[string]any:
			for key, nested := range item {
				switch key {
				case "serverId", "pluginId", "typeId", "directory", "runtimesPath", "consent", "status", "pluginConfiguration", "permissions", "canWriteConsole":
					return true
				}
				if walk(nested) {
					return true
				}
			}
		case []any:
			if slices.ContainsFunc(item, walk) {
				return true
			}
		}
		return false
	}
	return walk(input)
}

func (h *PluginHandler) Job(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Jobs == nil {
		http.NotFound(w, r)
		return
	}
	job, exists := h.Manager.Jobs.Get(r.PathValue("id"))
	if !exists {
		http.NotFound(w, r)
		return
	}
	claims, _ := h.userClaims(r)
	if claims["role"] != "admin" && claims["id"] != job.OwnerID {
		h.writeError(w, http.StatusForbidden, "Forbidden")
		return
	}
	if r.Method == "DELETE" {
		if !h.Manager.Jobs.Cancel(job.ID) {
			h.writeError(w, http.StatusConflict, "operation is not running")
			return
		}
		w.WriteHeader(202)
		return
	}
	h.writeJSON(w, http.StatusOK, job)
}
