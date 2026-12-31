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
		populateServerMetadata(&servers[i])
	}

	if claims, ok := h.userClaims(r); ok {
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
	populateServerMetadata(srv)

	if claims, ok := h.userClaims(r); ok {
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
	if _, hasUser := h.userClaims(r); hasUser && !h.hasPermission(r, id, domain.PermSettingsEdit) {
		http.Error(w, errForbidden, http.StatusForbidden)
		return
	}

	var req struct {
		Name *string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if err := h.Manager.UpdateServer(id, req.Name); err != nil {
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
	if _, hasUser := h.userClaims(r); hasUser && !h.hasPermission(r, id, domain.PermSettingsEdit) {
		http.Error(w, errForbidden, http.StatusForbidden)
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
	if _, hasUser := h.userClaims(r); hasUser && !h.hasPermission(r, id, domain.PermSettingsEdit) {
		http.Error(w, errForbidden, http.StatusForbidden)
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
	if _, hasUser := h.userClaims(r); hasUser && !h.hasPermission(r, id, domain.PermSettingsEdit) {
		http.Error(w, errForbidden, http.StatusForbidden)
		return
	}

	var req map[string]any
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

	details, err := h.Manager.GetVersionOptionsFor(id, r.URL.Query().Get("version"))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(details)
}

func (h *ServerHandler) HandleUpdateServerVersion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}
	var req struct {
		Version             string `json:"version"`
		LoaderVersion       string `json:"loaderVersion,omitempty"`
		BuildVersion        string `json:"buildVersion,omitempty"`
		InstallerVersion    string `json:"installerVersion,omitempty"`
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

	srv, target, err := h.Manager.ValidateServerVersionTarget(id, server.VersionUpdateTarget{
		Version:          req.Version,
		LoaderVersion:    req.LoaderVersion,
		BuildVersion:     req.BuildVersion,
		InstallerVersion: req.InstallerVersion,
	})
	if err != nil {
		h.writeVersionUpdateError(w, err)
		return
	}
	if h.BackupManager == nil {
		http.Error(w, "Backup manager is not configured", http.StatusServiceUnavailable)
		return
	}

	userID := "system"
	if claims, ok := h.userClaims(r); ok && claims["id"] != "" {
		userID = claims["id"]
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
			LoaderVersion       string `json:"loaderVersion,omitempty"`
			BuildVersion        string `json:"buildVersion,omitempty"`
			InstallerVersion    string `json:"installerVersion,omitempty"`
			IncludeDependencies bool   `json:"includeDependencies"`
		}{id, srv.PluginID, target.Version, target.LoaderVersion, target.BuildVersion, target.InstallerVersion, includeDependencies})
		if err != nil {
			http.Error(w, "invalid update request", http.StatusBadRequest)
			return
		}
		digest := sha256.Sum256(fingerprint)
		claims, _ := h.userClaims(r)
		job, err := h.Manager.Jobs.StartIdempotentForServer("server-version-update", srv.PluginID, id, userID, req.RequestID, hex.EncodeToString(digest[:]), func(ctx context.Context, operationID string) (any, error) {
			if claims != nil {
				ctx = context.WithValue(ctx, domain.UserContextKey, claims)
			}
			return h.runPluginServerVersionUpdate(ctx, r, srv, target, includeDependencies, userID, operationID)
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

	backupLabel := fmt.Sprintf("pre-update-%s-%s-to-%s", srv.Name, srv.Version, target.Version)
	backupPath, err := h.BackupManager.CreateBackup(r.Context(), id, backupLabel, userID, nil)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to create pre-update backup: %v", err), http.StatusInternalServerError)
		return
	}
	backupName := filepath.Base(backupPath)

	resolvedVersion, err := h.Manager.ApplyServerVersionUpdateTarget(r.Context(), id, target, "")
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
	if srv.Capabilities != nil && srv.Capabilities.Addons {
		bridge := &AddonsHandler{BaseHandler: h.BaseHandler}
		pluginResult, handled, addonErr := bridge.callAddonPlugin(r, id, "addons.update-server-version", map[string]any{"includeDependencies": includeDependencies}, true)
		if handled {
			if addonErr != nil {
				addonsResult = map[string]any{"updated": []string{}, "disabled": []string{}, "failed": []map[string]string{{"id": "addons", "reason": addonErr.Error()}}}
			} else {
				addonsResult = pluginResult
			}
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

func populateServerMetadata(srv *domain.Server) {
	if srv == nil || len(srv.Configuration) == 0 {
		return
	}
	var conf map[string]any
	if json.Unmarshal(srv.Configuration, &conf) != nil || conf == nil {
		return
	}
	meta := domain.ServerMetadata{}
	if v, ok := conf["loader"].(string); ok {
		meta.Loader = strings.TrimSpace(v)
	}
	if v, ok := conf["loaderVersion"].(string); ok {
		meta.LoaderVersion = strings.TrimSpace(v)
	}
	if v, ok := conf["buildVersion"].(string); ok {
		meta.BuildVersion = strings.TrimSpace(v)
	}
	if v, ok := conf["installerVersion"].(string); ok {
		meta.InstallerVersion = strings.TrimSpace(v)
	}
	if meta.Loader != "" || meta.LoaderVersion != "" || meta.BuildVersion != "" || meta.InstallerVersion != "" {
		srv.Metadata = &meta
	}
}

func (h *ServerHandler) runPluginServerVersionUpdate(ctx context.Context, request *http.Request, record *domain.Server, target server.VersionUpdateTarget, includeDependencies bool, userID, operationID string) (any, error) {
	progress := func(percent float64) {
		if h.Manager.Jobs != nil {
			h.Manager.Jobs.Progress(sdk.Progress{OperationID: operationID, Percent: percent, Message: "Updating game server"})
		}
	}
	progress(1)
	backupLabel := fmt.Sprintf("pre-update-%s-%s-to-%s", record.Name, record.Version, target.Version)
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
	resolvedVersion, err := h.Manager.ApplyServerVersionUpdateTarget(ctx, record.ID, target, operationID)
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
	if record.Capabilities != nil && record.Capabilities.Addons {
		bridge := &AddonsHandler{BaseHandler: h.BaseHandler}
		pluginResult, handled, addonErr := bridge.callAddonPlugin(request.Clone(ctx), record.ID, "addons.update-server-version", map[string]any{"includeDependencies": includeDependencies}, true)
		if handled {
			if addonErr != nil {
				addonsResult = map[string]any{"updated": []string{}, "disabled": []string{}, "failed": []map[string]string{{"id": "addons", "reason": addonErr.Error()}}}
			} else {
				addonsResult = pluginResult
			}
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
		h.Supervisor.DeleteServer(id)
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
	if err := h.Supervisor.StartServer(id); err != nil {
		writeServerStartError(w, fmt.Sprintf("Error starting: %v", err), err)
		return
	}

	h.recordAudit(r, "server.start", "server", id, id, nil)

	w.Write([]byte(`{"status": "started"}`))
}

func (h *ServerHandler) HandleAcceptConsent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}
	var request struct {
		Accepted bool `json:"accepted"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || !request.Accepted {
		http.Error(w, "Explicit consent acceptance is required", http.StatusBadRequest)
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
	claims, _ := h.userClaims(r)
	receipts, err := h.Manager.AcceptServerConsent(r.Context(), id, claims["id"])
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			status = http.StatusNotFound
		}
		http.Error(w, err.Error(), status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"accepted": true, "consent": receipts})
}

func writeServerStartError(w http.ResponseWriter, message string, err error) {
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "eula") || strings.Contains(lower, "consent") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "consent_required", "message": err.Error()})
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
		http.Error(w, errMissingID, http.StatusBadRequest)
		return
	}

	if !h.hasAnyPermission(r, id, domain.PermConsoleRead, domain.PermPowerControl) {
		http.Error(w, errForbidden, http.StatusForbidden)
		return
	}

	stats, err := h.Supervisor.GetServerStats(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	json.NewEncoder(w).Encode(stats)
}

func (h *ServerHandler) HandleGetServerStatsHistory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, errMissingID, http.StatusBadRequest)
		return
	}

	if !h.hasAnyPermission(r, id, domain.PermConsoleRead, domain.PermPowerControl) {
		http.Error(w, errForbidden, http.StatusForbidden)
		return
	}

	samples := []domain.ServerStatsSample{}
	if h.Supervisor != nil {
		samples = h.Supervisor.GetServerStatsHistory(id)
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"samples": samples,
	})
}

func (h *ServerHandler) HandleGetAllServerStats(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}
	if claims["role"] == "admin" && !h.hasAPIKeyScope(r, domain.PermConsoleRead) && !h.hasAPIKeyScope(r, domain.PermPowerControl) {
		http.Error(w, errForbidden, http.StatusForbidden)
		return
	}

	stats, err := h.Supervisor.GetAllServerStats()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	filtered := make(map[string]domain.ServerStats, len(stats))
	for serverID, serverStats := range stats {
		if h.hasAnyPermission(r, serverID, domain.PermConsoleRead, domain.PermPowerControl) {
			filtered[serverID] = serverStats
		}
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	json.NewEncoder(w).Encode(filtered)
}

func (h *ServerHandler) HandleGetServerIcon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	w.Header().Set("Cache-Control", "no-cache")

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
		if errors.Is(err, server.ErrUnsupportedServerIcon) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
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
		if errors.Is(err, server.ErrUnsupportedServerIcon) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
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

	userID := ""
	if claims, ok := h.userClaims(r); ok {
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
		if h.HubManager != nil {
			h.HubManager.ScheduleRemoveProgressHub(userID, hubID, 30*time.Second)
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
