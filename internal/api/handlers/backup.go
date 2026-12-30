package handlers

import (
	"encoding/json"
	"io"
	backupstorage "naviserver/internal/backup/storage"
	"naviserver/internal/domain"
	"net/http"
	"strconv"
)

type BackupHandler struct {
	*BaseHandler
}

func (h *BackupHandler) HandleUploadBackup(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	file, handler, err := r.FormFile("backup")
	if err != nil {
		http.Error(w, "Error Retrieving the File", http.StatusBadRequest)
		return
	}
	defer file.Close()

	serverID := r.FormValue("serverId")

	claims, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}
	if serverID != "" {
		if !h.hasPermission(r, serverID, domain.PermBackupsManage) {
			http.Error(w, "Forbidden: No permission to manage backups for this server", http.StatusForbidden)
			return
		}
	} else if claims["role"] != "admin" || !h.hasAPIKeyScope(r, domain.PermBackupsManage) {
		http.Error(w, "Forbidden: Only administrators can upload unassigned backups", http.StatusForbidden)
		return
	}

	userID := claims["id"]

	if err := h.BackupManager.UploadBackup(file, handler.Filename, serverID, userID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "backup.create", "backup", handler.Filename, serverID, map[string]any{"upload": true})

	w.WriteHeader(http.StatusCreated)
}

func (h *BackupHandler) HandleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		http.Error(w, "Missing backup name", http.StatusBadRequest)
		return
	}
	var backup *domain.Backup
	if h.Store != nil {
		var err error
		backup, err = h.Store.GetBackupByName(name)
		if err != nil {
			http.Error(w, "Backup metadata is unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	if claims, ok := h.userClaims(r); ok {
		if claims["role"] != "admin" && backup == nil {
			http.Error(w, "Backup not found", http.StatusNotFound)
			return
		}
		role := claims["role"]

		if role != "admin" {
			if backup.ServerID == "" {
				http.Error(w, errForbidden, http.StatusForbidden)
				return
			}

			if !h.hasAnyPermission(r, backup.ServerID, domain.PermBackupsRead, domain.PermBackupsManage) {
				http.Error(w, "Forbidden: No permission to view backups for this server", http.StatusForbidden)
				return
			}
		} else if !h.hasAPIKeyScope(r, domain.PermBackupsRead) && !h.hasAPIKeyScope(r, domain.PermBackupsManage) {
			http.Error(w, errForbidden, http.StatusForbidden)
			return
		}
	}
	if backup != nil && backup.StorageBackend == backupstorage.ProviderS3 {
		rc, size, err := h.BackupManager.OpenBackup(r.Context(), name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		defer rc.Close()

		w.Header().Set("Content-Disposition", attachmentContentDisposition(name))
		w.Header().Set(headerContentType, "application/zip")
		if size > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		}
		_, _ = io.Copy(w, rc)
		return
	}

	path, err := h.BackupManager.GetBackupFilePath(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Disposition", attachmentContentDisposition(name))
	http.ServeFile(w, r, path)
}

func (h *BackupHandler) HandleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		http.Error(w, "Missing backup name", http.StatusBadRequest)
		return
	}
	var backup *domain.Backup
	if h.Store != nil {
		var err error
		backup, err = h.Store.GetBackupByName(name)
		if err != nil {
			http.Error(w, "Backup metadata is unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	if claims, ok := h.userClaims(r); ok {
		if claims["role"] != "admin" && backup == nil {
			http.Error(w, "Backup not found", http.StatusNotFound)
			return
		}
		role := claims["role"]

		if role != "admin" {
			if backup.ServerID == "" {
				http.Error(w, errForbidden, http.StatusForbidden)
				return
			}

			if !h.hasPermission(r, backup.ServerID, domain.PermBackupsManage) {
				http.Error(w, "Forbidden: No permission to manage backups for this server", http.StatusForbidden)
				return
			}
		} else if !h.hasAPIKeyScope(r, domain.PermBackupsManage) {
			http.Error(w, errForbidden, http.StatusForbidden)
			return
		}
	}
	if err := h.BackupManager.DeleteBackup(name); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	backupServerID := ""
	if backup != nil {
		backupServerID = backup.ServerID
	}
	h.recordAudit(r, "backup.delete", "backup", name, backupServerID, nil)

	w.WriteHeader(http.StatusNoContent)
}

func (h *BackupHandler) HandleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		http.Error(w, "Missing backup name", http.StatusBadRequest)
		return
	}

	var req struct {
		TargetServerID   string `json:"targetServerId"`
		NewServerName    string `json:"newServerName"`
		NewServerRAM     int    `json:"newServerRam"`
		NewServerLoader  string `json:"newServerLoader"`
		NewServerVersion string `json:"newServerVersion"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, errInvalidJSON, http.StatusBadRequest)
		return
	}

	if claims, ok := h.userClaims(r); ok {
		role := claims["role"]

		if role != "admin" {
			backup, err := h.Store.GetBackupByName(name)
			if err != nil || backup == nil {
				http.Error(w, "Backup not found", http.StatusNotFound)
				return
			}

			if backup.ServerID == "" {
				http.Error(w, errForbidden, http.StatusForbidden)
				return
			}

			if !h.hasPermission(r, backup.ServerID, domain.PermBackupsManage) {
				http.Error(w, "Forbidden: No permission for this backup", http.StatusForbidden)
				return
			}

			if req.TargetServerID != "" {
				if !h.hasPermission(r, req.TargetServerID, domain.PermBackupsManage) {
					http.Error(w, "Forbidden: No permission for target server", http.StatusForbidden)
					return
				}
			} else {
				http.Error(w, "Only administrators can create new servers from backups", http.StatusForbidden)
				return
			}
		} else if !h.hasAPIKeyScope(r, domain.PermBackupsManage) {
			http.Error(w, errForbidden, http.StatusForbidden)
			return
		}
	}
	if err := h.BackupManager.RestoreBackup(name, req.TargetServerID, req.NewServerName, req.NewServerRAM, req.NewServerLoader, req.NewServerVersion); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "backup.restore", "backup", name, req.TargetServerID, map[string]any{
		"target_server_id": req.TargetServerID,
		"new_server_name":  req.NewServerName,
	})

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status": "restored"}`))
}

func (h *BackupHandler) HandleListBackupsByServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, errMissingID, http.StatusBadRequest)
		return
	}

	userID := ""
	role := ""
	if claims, ok := h.userClaims(r); ok {
		role = claims["role"]
		userID = claims["id"]
	}
	if !h.hasAnyPermission(r, id, domain.PermBackupsRead, domain.PermBackupsManage) {
		http.Error(w, errForbidden, http.StatusForbidden)
		return
	}
	backups, err := h.BackupManager.ListBackups(id, userID, role)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	json.NewEncoder(w).Encode(backups)
}

func (h *BackupHandler) HandleListAllBackups(w http.ResponseWriter, r *http.Request) {
	userID := ""
	role := ""
	if claims, ok := h.userClaims(r); ok {
		role = claims["role"]
		userID = claims["id"]
	}

	backups, err := h.BackupManager.ListAllBackups(userID, role)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set(headerContentType, contentTypeJSON)
	json.NewEncoder(w).Encode(backups)
}

func (h *BackupHandler) HandleCancelBackup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, errMissingID, http.StatusBadRequest)
		return
	}

	claims, ok := h.userClaims(r)
	if !ok {
		http.Error(w, errUnauthorized, http.StatusUnauthorized)
		return
	}

	if claims["role"] == "admin" {
		if !h.hasAPIKeyScope(r, domain.PermBackupsManage) {
			http.Error(w, errForbidden, http.StatusForbidden)
			return
		}
	} else {
		serverID, found := h.BackupManager.GetActiveBackupServerID(id)
		if !found {
			http.Error(w, "Backup job not found", http.StatusNotFound)
			return
		}
		if serverID == "" || !h.hasPermission(r, serverID, domain.PermBackupsManage) {
			http.Error(w, errForbidden, http.StatusForbidden)
			return
		}
	}

	h.BackupManager.CancelBackup(id)

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status": "cancelled"}`))
}

func (h *BackupHandler) HandleUpdateBackup(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "" {
		http.Error(w, "Missing backup name", http.StatusBadRequest)
		return
	}

	var req struct {
		ServerID string `json:"serverId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if err := h.BackupManager.UpdateBackup(name, req.ServerID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status": "updated"}`))
}
