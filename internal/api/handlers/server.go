package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	// Register the JPEG decoder for image.Decode.
	_ "image/jpeg"
	// Register the PNG decoder for image.Decode.
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	_ "image/png"
	"naviserver/internal/domain"
	"naviserver/internal/loader"
	"naviserver/internal/operations"
	"naviserver/internal/server"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ServerHandler struct {
	*BaseHandler
}

func (h *ServerHandler) HandleListServers(w http.ResponseWriter, r *http.Request) {
	servers, err := h.Manager.ListServers()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	for i := range servers {
		h.applyRuntimeStatus(&servers[i])
	}

	userCtx := r.Context().Value(domain.UserContextKey)
	if userCtx != nil {
		claims := userCtx.(map[string]string)
		role := claims["role"]
		userID := claims["id"]

		if role != "admin" {
			perms, err := h.Store.GetPermissions(userID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			allowed := make(map[string]bool)
			permsMap := make(map[string]domain.Permission)
			for _, p := range perms {
				if p.HasAny() {
					allowed[p.ServerID] = true
					permsMap[p.ServerID] = p
				}
			}

			var filtered []domain.Server
			for _, s := range servers {
				if allowed[s.ID] {
					p := permsMap[s.ID]
					s.Permissions = &p
					filtered = append(filtered, s)
				}
			}
			servers = filtered
		} else {
			for i := range servers {
				adminPerm := domain.AdminPermission(userID, servers[i].ID)
				servers[i].Permissions = &adminPerm
			}
		}
	}
	if servers == nil {
		servers = []domain.Server{}
	}

	json.NewEncoder(w).Encode(servers)
}

func (h *ServerHandler) HandleCreateServer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Consent       []sdk.ConsentReceipt `json:"consent,omitempty"`
		Name          string               `json:"name"`
		Version       string               `json:"version"`
		Loader        string               `json:"loader"`
		LoaderOptions loader.LoaderOptions `json:"loaderOptions"`
		RAM           int                  `json:"ram"`
		RequestID     string               `json:"requestId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	progressChan := make(chan domain.ProgressEvent)
	hubID := "progress"
	if req.RequestID != "" {
		hubID = req.RequestID
	}
	claims, _ := r.Context().Value(domain.UserContextKey).(map[string]string)
	ownerID := claims["id"]
	hub := h.HubManager.GetProgressHub(ownerID, hubID)

	go func() {
		for event := range progressChan {
			if event.ServerID == "" {
				event.ServerID = "new-server"
			}
			jsonBytes, _ := json.Marshal(event)
			hub.Broadcast(jsonBytes)
		}
	}()

	if req.LoaderOptions.MCVersion == "" && req.Version != "" {
		req.LoaderOptions.MCVersion = req.Version
	}
	if h.Manager.Plugins != nil {
		for i := range req.Consent {
			req.Consent[i].UserID = ownerID
			req.Consent[i].AcceptedAt = time.Now().UTC().Format(time.RFC3339)
		}
		go func() {
			defer close(progressChan)
			record, err := h.Manager.Provision(context.Background(), server.ProvisionRequest{Name: req.Name, PluginID: "minecraft-java", TypeID: "minecraft-java", Version: req.Version, Consent: req.Consent, Configuration: map[string]any{"loader": req.Loader, "version": req.Version, "ram": req.RAM, "buildVersion": req.LoaderOptions.BuildVersion, "loaderVersion": req.LoaderOptions.LoaderVersion, "installerVersion": req.LoaderOptions.InstallerVersion, "includeSnapshots": req.LoaderOptions.IncludeSnapshots, "includeUnstable": req.LoaderOptions.IncludeUnstable}})
			if err != nil {
				progressChan <- domain.ProgressEvent{ServerID: "error", Message: "Server preparation failed: " + err.Error()}
				return
			}
			progressChan <- domain.ProgressEvent{ServerID: record.ID, Progress: 100, Message: "Server created successfully"}
		}()
	} else {
		h.Manager.StartCreateServerJob(req.Name, req.Loader, req.LoaderOptions, req.Version, req.RAM, progressChan)
	}

	h.recordAudit(r, "server.create", "server", req.RequestID, "", map[string]any{
		"name":    req.Name,
		"loader":  req.Loader,
		"version": req.Version,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)

	response := map[string]string{
		"status": "creating",
		"id":     req.RequestID,
	}
	json.NewEncoder(w).Encode(response)
}

func (h *ServerHandler) HandleGetServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	srv, err := h.Manager.GetServer(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if srv == nil {
		http.Error(w, "Server not found", http.StatusNotFound)
		return
	}
	h.applyRuntimeStatus(srv)

	userCtx := r.Context().Value(domain.UserContextKey)
	if userCtx != nil {
		claims := userCtx.(map[string]string)
		role := claims["role"]
		userID := claims["id"]

		if role == "admin" {
			adminPerm := domain.AdminPermission(userID, srv.ID)
			srv.Permissions = &adminPerm
		} else {
			perms, err := h.Store.GetPermissions(userID)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			var userPerm *domain.Permission
			for _, p := range perms {
				if p.ServerID == srv.ID {
					cp := p
					userPerm = &cp
					break
				}
			}

			if userPerm == nil || !userPerm.HasAny() {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			srv.Permissions = userPerm
		}
	}

	json.NewEncoder(w).Encode(srv)
}

func (h *ServerHandler) HandleUpdateServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}
	if r.Context().Value(domain.UserContextKey) != nil && !h.hasPermission(r, id, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	var req struct {
		Name       *string `json:"name"`
		RAM        *int    `json:"ram"`
		CustomArgs *string `json:"customArgs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if err := h.Manager.UpdateServer(id, req.Name, req.RAM, req.CustomArgs, nil); err != nil {
		writeServerUpdateError(w, err)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func writeServerUpdateError(w http.ResponseWriter, err error) {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "not found"):
		http.Error(w, err.Error(), http.StatusNotFound)
	case strings.Contains(msg, "must be stopped"), strings.Contains(msg, "already exists"):
		http.Error(w, err.Error(), http.StatusConflict)
	case strings.Contains(msg, "invalid"), strings.Contains(msg, "must be"), strings.Contains(msg, "required"):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *ServerHandler) HandleUpdateServerAutoBackup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}
	if r.Context().Value(domain.UserContextKey) != nil && !h.hasPermission(r, id, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	var req struct {
		Enabled       bool   `json:"enabled"`
		IntervalValue int    `json:"intervalValue"`
		IntervalUnit  string `json:"intervalUnit"`
		MaxBackups    int    `json:"maxBackups"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if err := h.BackupManager.UpdateAutoBackupConfig(
		id,
		req.Enabled,
		req.IntervalValue,
		req.IntervalUnit,
		req.MaxBackups,
	); err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "not found") {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if strings.Contains(msg, "invalid") ||
			strings.Contains(msg, "must be") ||
			strings.Contains(msg, "at least") ||
			strings.Contains(msg, "cannot exceed") {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	updatedServer, err := h.Manager.GetServer(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if updatedServer == nil {
		http.Error(w, "Server not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(updatedServer)
}

func (h *ServerHandler) HandleGetServerSettings(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}
	if r.Context().Value(domain.UserContextKey) != nil && !h.hasPermission(r, id, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	settings, err := h.Manager.GetServerSettings(id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(settings)
}

func (h *ServerHandler) HandleUpdateServerSettings(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}
	if r.Context().Value(domain.UserContextKey) != nil && !h.hasPermission(r, id, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	var req server.ServerSettings
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if err := h.Manager.UpdateServerSettings(id, req); err != nil {
		writeServerUpdateError(w, err)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *ServerHandler) HandleGetVersionOptions(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	versions, err := h.Manager.GetVersionOptions(id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string][]string{
		"versions": versions,
	})
}

func (h *ServerHandler) HandleUpdateServerVersion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}
	var req struct {
		Version             string `json:"version"`
		IncludeDependencies *bool  `json:"includeDependencies,omitempty"`
		RequestID           string `json:"requestId,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	includeDependencies := true
	if req.IncludeDependencies != nil {
		includeDependencies = *req.IncludeDependencies
	}

	srv, version, err := h.Manager.ValidateServerVersionUpdate(id, req.Version)
	if err != nil {
		h.writeVersionUpdateError(w, err)
		return
	}
	if h.BackupManager == nil {
		http.Error(w, "Backup manager is not configured", http.StatusServiceUnavailable)
		return
	}

	userID := "system"
	if userCtx := r.Context().Value(domain.UserContextKey); userCtx != nil {
		claims := userCtx.(map[string]string)
		if claims["id"] != "" {
			userID = claims["id"]
		}
	}
	if srv.PluginID != "" {
		if h.Manager.Jobs == nil {
			http.Error(w, "operation registry unavailable", http.StatusServiceUnavailable)
			return
		}
		if strings.TrimSpace(req.RequestID) == "" {
			http.Error(w, "requestId is required for plugin version updates", http.StatusBadRequest)
			return
		}
		fingerprint, err := json.Marshal(struct {
			ServerID            string `json:"serverId"`
			PluginID            string `json:"pluginId"`
			Version             string `json:"version"`
			IncludeDependencies bool   `json:"includeDependencies"`
		}{id, srv.PluginID, version, includeDependencies})
		if err != nil {
			http.Error(w, "invalid update request", http.StatusBadRequest)
			return
		}
		digest := sha256.Sum256(fingerprint)
		claims, _ := r.Context().Value(domain.UserContextKey).(map[string]string)
		job, err := h.Manager.Jobs.StartIdempotentForServer("server-version-update", srv.PluginID, id, userID, req.RequestID, hex.EncodeToString(digest[:]), func(ctx context.Context, operationID string) (any, error) {
			if claims != nil {
				ctx = context.WithValue(ctx, domain.UserContextKey, claims)
			}
			return h.runPluginServerVersionUpdate(ctx, r, srv, version, includeDependencies, userID, operationID)
		})
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, operations.ErrIdempotencyConflict) {
				status = http.StatusConflict
			}
			http.Error(w, err.Error(), status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]string{"id": job.ID, "status": job.State})
		return
	}

	backupLabel := fmt.Sprintf("pre-update-%s-%s-to-%s", srv.Name, srv.Version, version)
	backupPath, err := h.BackupManager.CreateBackup(r.Context(), id, backupLabel, userID, nil)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to create pre-update backup: %v", err), http.StatusInternalServerError)
		return
	}
	backupName := filepath.Base(backupPath)

	resolvedVersion, err := h.Manager.ApplyServerVersionUpdate(id, version)
	if err != nil {
		restoreErr := h.BackupManager.RestoreBackup(backupName, id, "", 0, "", "")
		if restoreErr != nil {
			http.Error(
				w,
				fmt.Sprintf("version update failed: %v; backup %s restore failed: %v", err, backupName, restoreErr),
				http.StatusInternalServerError,
			)
			return
		}
		http.Error(
			w,
			fmt.Sprintf("version update failed: %v; restored backup %s", err, backupName),
			http.StatusInternalServerError,
		)
		return
	}

	var addonsResult any
	bridge := &AddonsHandler{BaseHandler: h.BaseHandler}
	pluginResult, handled, addonErr := bridge.callAddonPlugin(r, id, "addons.update-server-version", map[string]any{"includeDependencies": includeDependencies}, true)
	if handled {
		if addonErr != nil {
			addonsResult = map[string]any{"updated": []string{}, "disabled": []string{}, "failed": []map[string]string{{"id": "addons", "reason": addonErr.Error()}}}
		} else {
			addonsResult = pluginResult
		}
	} else if h.AddonsManager != nil {
		result, err := h.AddonsManager.UpdateAddonsForServerVersion(r.Context(), id, includeDependencies)
		if err != nil {
			addonsResult = map[string]any{"updated": []string{}, "disabled": []string{}, "failed": []map[string]string{{"id": "addons", "reason": err.Error()}}}
		} else {
			addonsResult = result
		}
	}

	response := map[string]any{
		"backupName":    backupName,
		"restored":      false,
		"serverUpdated": true,
		"version":       resolvedVersion,
		"addons":        addonsResult,
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

func (h *ServerHandler) runPluginServerVersionUpdate(ctx context.Context, request *http.Request, record *domain.Server, version string, includeDependencies bool, userID, operationID string) (any, error) {
	progress := func(percent float64) {
		if h.Manager.Jobs != nil {
			h.Manager.Jobs.Progress(sdk.Progress{OperationID: operationID, Percent: percent, Message: "Updating game server"})
		}
	}
	progress(1)
	backupLabel := fmt.Sprintf("pre-update-%s-%s-to-%s", record.Name, record.Version, version)
	backupEvents := make(chan domain.ProgressEvent, 16)
	progressDone := make(chan struct{})
	go func() {
		defer close(progressDone)
		for event := range backupEvents {
			if event.Progress > 0 {
				progress(event.Progress * 0.2)
			}
		}
	}()
	backupPath, err := h.BackupManager.CreateBackup(ctx, record.ID, backupLabel, userID, backupEvents)
	close(backupEvents)
	<-progressDone
	if err != nil {
		return nil, err
	}
	backupName := filepath.Base(backupPath)
	result := map[string]any{"backupName": backupName, "restored": false, "serverUpdated": false, "version": record.Version}
	progress(25)
	resolvedVersion, err := h.Manager.ApplyServerVersionUpdateContext(ctx, record.ID, version, operationID)
	if err != nil {
		if errors.Is(err, sdk.ErrCancelUnacknowledged) {
			result["reconciliationRequired"] = true
			return result, fmt.Errorf("%w: provider may still be writing; backup was not restored", operations.ErrReconciliationRequired)
		}
		restoreErr := h.BackupManager.RestoreBackup(backupName, record.ID, "", 0, "", "")
		if restoreErr != nil {
			result["reconciliationRequired"] = true
			return result, fmt.Errorf("%w: pre-update backup could not be restored", operations.ErrReconciliationRequired)
		}
		result["restored"] = true
		return result, err
	}
	result["serverUpdated"] = true
	result["version"] = resolvedVersion
	progress(85)

	var addonsResult any
	bridge := &AddonsHandler{BaseHandler: h.BaseHandler}
	pluginResult, handled, addonErr := bridge.callAddonPlugin(request.Clone(ctx), record.ID, "addons.update-server-version", map[string]any{"includeDependencies": includeDependencies}, true)
	if handled {
		if addonErr != nil {
			addonsResult = map[string]any{"updated": []string{}, "disabled": []string{}, "failed": []map[string]string{{"id": "addons", "reason": addonErr.Error()}}}
		} else {
			addonsResult = pluginResult
		}
	} else if h.AddonsManager != nil {
		addonsResult, err = h.AddonsManager.UpdateAddonsForServerVersion(ctx, record.ID, includeDependencies)
		if err != nil {
			addonsResult = map[string]any{"updated": []string{}, "disabled": []string{}, "failed": []map[string]string{{"id": "addons", "reason": err.Error()}}}
		}
	}
	result["addons"] = addonsResult
	progress(100)
	return result, nil
}

func (h *ServerHandler) writeVersionUpdateError(w http.ResponseWriter, err error) {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "recipe version update") {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if strings.Contains(msg, "not found") {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if strings.Contains(msg, "must be stopped") {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if strings.Contains(msg, "version") && (strings.Contains(msg, "required") ||
		strings.Contains(msg, "not available") ||
		strings.Contains(msg, "must be greater") ||
		strings.Contains(msg, "unable to compare")) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

func (h *ServerHandler) HandleDeleteServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	if h.Supervisor != nil && h.Supervisor.IsRunning(id) {
		http.Error(w, "server must be stopped before deletion", http.StatusConflict)
		return
	}

	srv, err := h.Manager.GetServer(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if srv == nil {
		http.Error(w, "server not found", http.StatusNotFound)
		return
	}
	if srv.Status != "" && srv.Status != "STOPPED" {
		http.Error(w, "server must be stopped before deletion", http.StatusConflict)
		return
	}

	if h.TunnelManager != nil {
		h.TunnelManager.DeleteForServer(id)
	}

	if err := h.Manager.DeleteServer(id); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "must be stopped") {
			http.Error(w, err.Error(), http.StatusConflict)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	if h.HubManager != nil {
		h.HubManager.RemoveHub(id)
	}
	if h.Supervisor != nil {
		h.Supervisor.ClearServerStatsHistory(id)
	}

	h.recordAudit(r, "server.delete", "server", id, id, map[string]any{
		"name": srv.Name,
	})

	w.WriteHeader(http.StatusNoContent)
}

func (h *ServerHandler) applyRuntimeStatus(srv *domain.Server) {
	if srv != nil && h.Supervisor != nil && h.Supervisor.IsRunning(srv.ID) {
		srv.Status = "RUNNING"
	}
}

func (h *ServerHandler) HandleStartServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, id, domain.PermPowerControl) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if h.TunnelManager != nil && h.Manager != nil {
		if srv, err := h.Manager.GetServer(id); err == nil && srv != nil {
			h.TunnelManager.SyncBedrockServerForActiveTunnel(srv)
		}
	}
	if err := h.Supervisor.StartServer(id); err != nil {
		writeServerStartError(w, fmt.Sprintf("Error starting: %v", err), err)
		return
	}

	h.recordAudit(r, "server.start", "server", id, id, nil)

	w.Write([]byte(`{"status": "started"}`))
}

func (h *ServerHandler) HandleAcceptJavaEULA(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}
	var request struct {
		Accepted bool `json:"accepted"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || !request.Accepted {
		http.Error(w, "Explicit EULA acceptance is required", http.StatusBadRequest)
		return
	}
	if !h.hasAnyPermission(r, id, domain.PermConsoleWrite, domain.PermSettingsEdit) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if h.Supervisor == nil || h.Manager == nil {
		http.Error(w, "Server lifecycle is unavailable", http.StatusInternalServerError)
		return
	}
	release, err := h.Supervisor.AcquireStopped(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	defer release()
	claims, _ := r.Context().Value(domain.UserContextKey).(map[string]string)
	if err = h.Manager.AcceptJavaEULA(id, claims["id"]); err != nil {
		status := http.StatusBadRequest
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			status = http.StatusNotFound
		}
		http.Error(w, err.Error(), status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"accepted":true}`))
}

func writeServerStartError(w http.ResponseWriter, message string, err error) {
	if errors.Is(err, server.ErrJavaEULARequired) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "java_eula_required", "message": server.ErrJavaEULARequired.Error()})
		return
	}
	http.Error(w, message, http.StatusBadRequest)
}

func (h *ServerHandler) HandleStopServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, id, domain.PermPowerControl) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if err := h.Supervisor.StopServer(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.recordAudit(r, "server.stop", "server", id, id, nil)
	w.Write([]byte(`{"status": "stopping"}`))
}

func (h *ServerHandler) HandleRestartServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, id, domain.PermPowerControl) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := h.Supervisor.RestartServer(id); err != nil {
		writeServerStartError(w, err.Error(), err)
		return
	}

	h.recordAudit(r, "server.restart", "server", id, id, nil)

	w.Write([]byte(`{"status": "restarting"}`))
}

func (h *ServerHandler) HandleKillServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, id, domain.PermPowerControl) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := h.Supervisor.KillServer(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "server.kill", "server", id, id, nil)

	w.Write([]byte(`{"status": "killed"}`))
}

func (h *ServerHandler) HandleGetServerStats(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	stats, err := h.Supervisor.GetServerStats(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (h *ServerHandler) HandleGetServerStatsHistory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	if !h.hasAnyPermission(r, id, domain.PermConsoleRead, domain.PermPowerControl) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	samples := []domain.ServerStatsSample{}
	if h.Supervisor != nil {
		samples = h.Supervisor.GetServerStatsHistory(id)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"samples": samples,
	})
}

func (h *ServerHandler) HandleGetAllServerStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.Supervisor.GetAllServerStats()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (h *ServerHandler) HandleGetServerIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")

	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	iconPath, err := h.Manager.GetServerIconPath(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	http.ServeFile(w, r, iconPath)
}

func (h *ServerHandler) HandleUploadServerIcon(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		http.Error(w, "File too large", http.StatusBadRequest)
		return
	}

	file, _, err := r.FormFile("icon")
	if err != nil {
		http.Error(w, "Invalid file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		http.Error(w, "Invalid image format", http.StatusBadRequest)
		return
	}

	if err := h.Manager.SaveServerIcon(id, img); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *ServerHandler) HandleDeleteServerIcon(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	if err := h.Manager.DeleteServerIcon(id); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "server.icon_delete", "server", id, id, nil)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"deleted": true})
}

func (h *ServerHandler) HandleBackupServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, id, domain.PermBackupsManage) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	var req struct {
		Name      string `json:"name,omitempty"`
		RequestID string `json:"requestId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	userCtx := r.Context().Value(domain.UserContextKey)
	var userID string
	if userCtx != nil {
		claims := userCtx.(map[string]string)
		userID = claims["id"]
	}
	srv, err := h.Store.GetServerByID(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if srv == nil {
		http.Error(w, "Server not found", http.StatusNotFound)
		return
	}
	if req.RequestID == "" {
		req.RequestID = uuid.NewString()
	}

	progressChan := make(chan domain.ProgressEvent)
	hubID := req.RequestID
	if hubID == "" {
		hubID = "backup-" + id
	}
	var broadcast func([]byte)
	if h.HubManager != nil {
		hub := h.HubManager.GetProgressHub(userID, hubID)
		broadcast = hub.Broadcast
	}

	go func() {
		for event := range progressChan {
			if event.ServerID == "" {
				event.ServerID = id
			}
			if broadcast != nil {
				jsonBytes, _ := json.Marshal(event)
				broadcast(jsonBytes)
			}
		}
	}()

	h.BackupManager.StartBackupJob(id, req.Name, req.RequestID, userID, progressChan)

	h.recordAudit(r, "backup.create", "backup", req.Name, id, map[string]any{
		"request_id": req.RequestID,
	})

	response := map[string]string{
		"status": "creating",
		"id":     req.RequestID,
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(response)
}
