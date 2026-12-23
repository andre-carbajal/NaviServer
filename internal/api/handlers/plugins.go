package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"io"
	"naviserver/internal/domain"
	"naviserver/internal/operations"
	"naviserver/internal/plugins"
	gamerecipes "naviserver/internal/recipes"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type PluginHandler struct{ *BaseHandler }

func pluginJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
func pluginError(w http.ResponseWriter, err error) { http.Error(w, err.Error(), http.StatusConflict) }
func (h *PluginHandler) Management(w http.ResponseWriter, r *http.Request) {
	manager := h.Manager.Plugins
	if manager == nil {
		http.Error(w, "plugin platform unavailable", http.StatusServiceUnavailable)
		return
	}
	id := r.PathValue("id")
	switch {
	case r.URL.Path == "/plugins/github-credentials":
		switch r.Method {
		case "GET":
			pluginJSON(w, map[string]bool{"configured": manager.HasGitHubToken()})
		case "PUT":
			var body struct {
				Token string `json:"token"`
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				http.Error(w, "invalid request", 400)
				return
			}
			if err := manager.SetGitHubToken(body.Token); err != nil {
				pluginError(w, err)
				return
			}
			pluginJSON(w, map[string]bool{"configured": manager.HasGitHubToken()})
		case "DELETE":
			if err := manager.SetGitHubToken(""); err != nil {
				pluginError(w, err)
				return
			}
			pluginJSON(w, map[string]bool{"configured": false})
		}
	case r.Method == "GET":
		pluginJSON(w, manager.List())
	case r.Method == "DELETE":
		if err := manager.Remove(id); err != nil {
			pluginError(w, err)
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
			http.Error(w, "invalid request", 400)
			return
		}
		if err := manager.SetPolicy(id, body.Auto, body.IntervalHours); err != nil {
			pluginError(w, err)
			return
		}
		pluginJSON(w, map[string]bool{"updated": true})
	case r.Method == "POST":
		var body struct{ Repository, Version string }
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		if id == "" {
			record, err := manager.Install(r.Context(), body.Repository, body.Version)
			if err != nil {
				pluginError(w, err)
				return
			}
			h.recordAudit(r, "plugin.install", "plugin", record.Manifest.ID, "", map[string]any{
				"repository": body.Repository,
				"version":    record.Version,
			})
			pluginJSON(w, record)
		} else {
			record, err := manager.Update(r.Context(), id, body.Version)
			if err != nil {
				pluginError(w, err)
				return
			}
			h.recordAudit(r, "plugin.update", "plugin", record.Manifest.ID, "", map[string]any{
				"version": record.Version,
			})
			h.emitWebhook(domain.WebhookEventPluginUpdated, "", map[string]any{
				"plugin_id": record.Manifest.ID,
				"version":   record.Version,
			})
			pluginJSON(w, record)
		}
	}
}
func (h *PluginHandler) Types(w http.ResponseWriter, r *http.Request) {
	if h.Manager.Plugins == nil {
		pluginJSON(w, []any{})
		return
	}
	result, err := h.Manager.Plugins.ServerTypes()
	if err != nil {
		http.Error(w, "server type registry unavailable", http.StatusServiceUnavailable)
		return
	}
	pluginJSON(w, result)
}

// Recipes imports and lists administrator-reviewed local recipe documents.
func (h *PluginHandler) Recipes(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		http.Error(w, "recipe registry unavailable", http.StatusServiceUnavailable)
		return
	}
	if r.Method == http.MethodGet {
		revisions, err := h.Manager.Plugins.RecipeRevisions()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		pluginJSON(w, revisions)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, gamerecipes.MaxDocument+1))
	if err != nil || len(raw) > gamerecipes.MaxDocument {
		http.Error(w, "recipe document too large or unreadable", http.StatusRequestEntityTooLarge)
		return
	}
	revision, err := h.Manager.Plugins.ImportRecipe(raw)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "immutable") || strings.Contains(err.Error(), "already owned") {
			status = http.StatusConflict
		}
		http.Error(w, err.Error(), status)
		return
	}
	w.WriteHeader(http.StatusCreated)
	pluginJSON(w, revision)
}

func (h *PluginHandler) RecipeTerms(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil {
		http.Error(w, "recipe registry unavailable", http.StatusServiceUnavailable)
		return
	}
	ref := gamerecipes.Ref{ID: r.PathValue("id"), Version: r.PathValue("version"), Digest: r.URL.Query().Get("digest")}
	revision, err := h.Manager.Plugins.ResolveRecipe(ref)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	pluginJSON(w, revision.Document.Terms)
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
	pluginJSON(w, result)
}
func (h *PluginHandler) Provision(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		server.ProvisionRequest
		ImportPath json.RawMessage `json:"importPath"`
	}
	if json.NewDecoder(r.Body).Decode(&payload) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	if payload.ImportPath != nil {
		http.Error(w, "importPath is not supported for server creation", http.StatusBadRequest)
		return
	}
	request := payload.ProvisionRequest
	claims, _ := r.Context().Value(domain.UserContextKey).(map[string]string)
	request.ActorID = claims["id"]
	request.RequestID = strings.TrimSpace(request.RequestID)
	for i := range request.Consent {
		request.Consent[i].UserID = claims["id"]
		request.Consent[i].AcceptedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if request.PluginID != gamerecipes.ProviderID {
		if h.Manager == nil || h.Manager.Plugins == nil {
			http.Error(w, "plugin registry unavailable", http.StatusServiceUnavailable)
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
			http.Error(w, "server type is not available for plugin-based creation", http.StatusBadRequest)
			return
		}
	}
	if h.Manager.Jobs == nil {
		http.Error(w, "operation registry unavailable", 503)
		return
	}
	if request.PluginID == gamerecipes.ProviderID && strings.TrimSpace(request.RequestID) == "" {
		http.Error(w, "recipe provisioning requires a requestId for safe retries", http.StatusBadRequest)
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
			http.Error(w, "operation could not be persisted", http.StatusServiceUnavailable)
			return
		}
		operationID = job.ID
	} else {
		fingerprint, err := provisionFingerprint(request)
		if err != nil {
			http.Error(w, "invalid provision request", http.StatusBadRequest)
			return
		}
		job, err := h.Manager.Jobs.StartIdempotent("provision", request.PluginID, claims["id"], request.RequestID, fingerprint, run)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, operations.ErrIdempotencyConflict) {
				status = http.StatusConflict
			}
			http.Error(w, err.Error(), status)
			return
		}
		operationID = job.ID
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(202)
	pluginJSON(w, map[string]string{"id": operationID, "status": "running"})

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
	host, err := h.Manager.Plugins.Get(r.PathValue("id"))
	if err != nil {
		pluginError(w, err)
		return
	}
	var requirements []sdk.ConsentRequirement
	err = host.Call(r.Context(), "consent.requirements", sdk.ServerContext{TypeID: r.URL.Query().Get("typeId")}, &requirements)
	if err != nil {
		pluginError(w, err)
		return
	}
	pluginJSON(w, requirements)
}

func (h *PluginHandler) PluginConfiguration(w http.ResponseWriter, r *http.Request) {
	if h.Manager == nil || h.Manager.Plugins == nil || h.Store == nil {
		http.Error(w, "plugin configuration unavailable", http.StatusServiceUnavailable)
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
		http.Error(w, "plugin configuration unavailable", http.StatusInternalServerError)
		return
	}
	if r.Method == http.MethodGet {
		pluginJSON(w, map[string]any{"schema": schema, "revision": revision, "configuration": sdk.RedactConfiguration(schema, configuration)})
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
		http.Error(w, "configuration object required", http.StatusBadRequest)
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if body.Revision != revision {
		http.Error(w, "configuration changed; reload before saving", http.StatusConflict)
		return
	}
	body.Configuration = preserveSecrets(schema, configuration, body.Configuration)
	configuration = sdk.ApplyDefaults(schema, body.Configuration)
	if err = sdk.ValidateConfiguration(schema, configuration); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	encoded, err := json.Marshal(configuration)
	if err != nil {
		http.Error(w, "invalid configuration", http.StatusBadRequest)
		return
	}
	if err = h.Store.UpdatePluginGlobalConfiguration(id, revision, encoded); err != nil {
		if errors.Is(err, storage.ErrStalePluginConfiguration) {
			http.Error(w, "configuration changed; reload before saving", http.StatusConflict)
		} else {
			http.Error(w, "plugin configuration could not be saved", http.StatusInternalServerError)
		}
		return
	}
	pluginJSON(w, map[string]any{"updated": true, "revision": revision + 1})
}

func (h *PluginHandler) Configuration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	record, err := h.Store.GetServerByID(id)
	if err != nil || record == nil {
		http.Error(w, "server not found", 404)
		return
	}
	if record.PluginID == gamerecipes.ProviderID {
		http.Error(w, "recipe configuration is immutable after creation", http.StatusConflict)
		return
	}
	host, err := h.Manager.Plugins.Get(record.PluginID)
	if err != nil {
		pluginError(w, err)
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
		http.Error(w, "server type unavailable", http.StatusConflict)
		return
	}
	schema := serverType.Configuration
	var configuration map[string]any
	_ = json.Unmarshal(record.Configuration, &configuration)
	if r.Method == "GET" {
		pluginJSON(w, map[string]any{"schema": schema, "revision": record.ConfigurationRevision, "configuration": sdk.RedactConfiguration(schema, configuration), "portAllocations": serverType.PortAllocations})
		return
	}
	release, err := h.Supervisor.AcquireStopped(id)
	if err != nil {
		pluginError(w, err)
		return
	}
	defer release()
	var body struct {
		Revision      uint64         `json:"revision"`
		Configuration map[string]any `json:"configuration"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	latest, err := h.Store.GetServerByID(id)
	if err != nil || latest == nil {
		http.Error(w, "server not found", 404)
		return
	}
	if latest.ConfigurationRevision != body.Revision {
		http.Error(w, "configuration changed; reload before saving", 409)
		return
	}
	if body.Configuration == nil {
		http.Error(w, "configuration object required", 400)
		return
	}
	_ = json.Unmarshal(latest.Configuration, &configuration)
	body.Configuration = preserveSecrets(schema, configuration, body.Configuration)

	configuration = sdk.ApplyDefaults(schema, body.Configuration)
	assignedEndpoints := latest.Endpoints
	primaryPort := latest.Port
	var releasePorts func()
	if serverType.PortAllocations != nil {
		configuration, assignedEndpoints, primaryPort, releasePorts, err = server.PortAllocatorFor(h.Store).Prepare(*serverType, configuration, latest.Endpoints, latest.ID)
		if err != nil {
			pluginError(w, err)
			return
		}
		defer releasePorts()
		if err = sdk.ValidateConfiguration(schema, configuration); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	} else if err = sdk.ValidateConfiguration(schema, configuration); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	input := h.Supervisor.Context(latest)
	input.Configuration = configuration
	input.Port = primaryPort
	input.Endpoints = assignedEndpoints
	var output any
	if err = host.Call(r.Context(), "configuration.apply", input, &output); err != nil {
		pluginError(w, err)
		return
	}
	raw, _ := json.Marshal(configuration)
	if serverType.PortAllocations != nil {
		err = h.Store.UpdatePluginConfigurationAndEndpoints(id, raw, assignedEndpoints, primaryPort)
	} else {
		err = h.Store.UpdatePluginConfiguration(id, raw)
	}
	if err != nil {
		pluginError(w, err)
		return
	}
	pluginJSON(w, map[string]bool{"updated": true})
}
func (h *PluginHandler) Assets(w http.ResponseWriter, r *http.Request) {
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
	var body struct {
		ContributionID, ServerID, Method string
		PluginVersion                    string           `json:"pluginVersion"`
		ResourcePath                     string           `json:"resourcePath"`
		Recipe                           *gamerecipes.Ref `json:"recipe,omitempty"`
		Params                           json.RawMessage
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	release := h.Manager.Plugins.Acquire(r.PathValue("id"))
	defer release()
	host, err := h.Manager.Plugins.Get(r.PathValue("id"))
	if err != nil {
		pluginError(w, err)
		return
	}
	if body.PluginVersion == "" || body.PluginVersion != host.Manifest.Version {
		http.Error(w, "stale plugin contribution", http.StatusConflict)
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
		http.Error(w, "stale plugin contribution resource", http.StatusConflict)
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
		http.Error(w, "operation not declared for contribution", 403)
		return
	}
	claims, _ := r.Context().Value(domain.UserContextKey).(map[string]string)
	if operation.Scope == "create" {
		if claims["role"] != "admin" || operation.Permission != "admin" || contribution.Scope != "create" || contribution.TypeID == "" || body.ServerID != "" {
			http.Error(w, "Forbidden", 403)
			return
		}
		if strings.HasPrefix(contribution.TypeID, "recipe.") {
			if body.Recipe == nil {
				http.Error(w, "recipe revision pin required", http.StatusForbidden)
				return
			}
			provider, providerErr := h.Manager.Plugins.ResolveRecipeProvider(*body.Recipe)
			serverType, typeErr := h.Manager.Plugins.ResolveType(gamerecipes.ProviderID, contribution.TypeID, body.Recipe)
			if providerErr != nil || provider == nil || provider.Record.Manifest.ID != host.Manifest.ID || typeErr != nil || !contributionHasCapabilities(*contribution, serverType.Capabilities) {
				http.Error(w, "incompatible recipe provider contribution", http.StatusForbidden)
				return
			}
		} else if body.Recipe != nil {
			http.Error(w, "unexpected recipe revision pin", http.StatusBadRequest)
			return
		}
	} else if operation.Scope == "global" {
		if claims["role"] != "admin" || contribution.Scope != "global" {
			http.Error(w, "Forbidden", 403)
			return
		}
	} else {
		record, err := h.Store.GetServerByID(body.ServerID)
		if err != nil || record == nil || contribution.Scope != "server" || (contribution.TypeID != "" && record.TypeID != contribution.TypeID) {
			http.Error(w, "Forbidden", 403)
			return
		}
		var capabilities sdk.Capabilities
		if record.PluginID == gamerecipes.ProviderID {
			ref := gamerecipes.Ref{ID: record.RecipeID, Version: record.RecipeVersion, Digest: record.RecipeDigest}
			provider, providerErr := h.Manager.Plugins.ResolveRecipeProvider(ref)
			serverType, typeErr := h.Manager.Plugins.ResolveType(gamerecipes.ProviderID, record.TypeID, &ref)
			if body.Recipe == nil || *body.Recipe != ref || contribution.TypeID != record.TypeID || providerErr != nil || provider == nil || provider.Record.Manifest.ID != host.Manifest.ID || typeErr != nil {
				http.Error(w, "incompatible or stale recipe provider contribution", http.StatusForbidden)
				return
			}
			capabilities = serverType.Capabilities
		} else {
			if record.PluginID != host.Manifest.ID || body.Recipe != nil {
				http.Error(w, "Forbidden", 403)
				return
			}
			for _, item := range host.Manifest.Types {
				if item.ID == record.TypeID {
					capabilities = item.Capabilities
				}
			}
		}
		if !contributionHasCapabilities(*contribution, capabilities) {
			http.Error(w, "contribution capability unavailable", http.StatusForbidden)
			return
		}
		if !h.checkPermission(r, body.ServerID, func(p *domain.Permission) bool {
			if operation.Permission == "power" {
				return p.CanControlPower
			}
			return p.CanViewConsole
		}) {
			http.Error(w, "Forbidden", 403)
			return
		}
	}
	if reservedContext(body.Params) {
		http.Error(w, "operation params cannot override server context", 400)
		return
	}
	secretValues := []string{}
	if schema := host.Manifest.PluginConfiguration; schema != nil {
		if h.Store == nil {
			http.Error(w, "plugin configuration unavailable", http.StatusServiceUnavailable)
			return
		}
		raw, _, err := h.Store.GetPluginConfiguration(host.Manifest.ID)
		if err != nil {
			http.Error(w, "plugin configuration unavailable", http.StatusInternalServerError)
			return
		}
		configuration := map[string]any{}
		if err = json.Unmarshal(raw, &configuration); err != nil || configuration == nil {
			http.Error(w, "plugin configuration unavailable", http.StatusInternalServerError)
			return
		}
		secretValues = schemaSecretStrings(*schema, configuration)
	}
	var result any
	input := map[string]any{"serverId": body.ServerID, "params": body.Params}
	if operation.Scope == "create" {
		input = map[string]any{"typeId": contribution.TypeID, "params": body.Params}
	}
	if err = host.Call(r.Context(), body.Method, input, &result); err != nil {
		pluginError(w, fmt.Errorf("extension operation failed"))
		return
	}
	pluginJSON(w, redactPluginSecrets(result, secretValues))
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
		for _, secret := range secrets {
			if item == secret {
				return "[REDACTED]"
			}
		}
		return item
	case map[string]any:
		redacted := make(map[string]any, len(item))
		for key, nested := range item {
			redactedKey := key
			for _, secret := range secrets {
				if redactedKey == secret {
					redactedKey = "[REDACTED]"
					break
				}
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
				case "serverId", "pluginId", "typeId", "directory", "runtimesPath", "consent", "status", "pluginConfiguration":
					return true
				}
				if walk(nested) {
					return true
				}
			}
		case []any:
			for _, nested := range item {
				if walk(nested) {
					return true
				}
			}
		}
		return false
	}
	return walk(input)
}

func (h *PluginHandler) Job(w http.ResponseWriter, r *http.Request) {
	if h.Manager.Jobs == nil {
		http.NotFound(w, r)
		return
	}
	job, exists := h.Manager.Jobs.Get(r.PathValue("id"))
	if !exists {
		http.NotFound(w, r)
		return
	}
	claims, _ := r.Context().Value(domain.UserContextKey).(map[string]string)
	if claims["role"] != "admin" && claims["id"] != job.OwnerID {
		http.Error(w, "Forbidden", 403)
		return
	}
	if r.Method == "DELETE" {
		if !h.Manager.Jobs.Cancel(job.ID) {
			http.Error(w, "operation is not running", 409)
			return
		}
		w.WriteHeader(202)
		return
	}
	pluginJSON(w, job)
}
