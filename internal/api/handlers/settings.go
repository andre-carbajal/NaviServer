package handlers

import (
	"encoding/json"
	"errors"
	"io"
	backupstorage "naviserver/internal/backup/storage"
	"naviserver/internal/config"
	"naviserver/internal/domain"
	"naviserver/internal/sftp"
	"net"
	"net/http"
	"strconv"
	"strings"
)

type SettingsHandler struct {
	*BaseHandler
}

func (h *SettingsHandler) HandleGetPortRange(w http.ResponseWriter, r *http.Request) {
	start, end, err := h.Store.GetPortRange()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	response := map[string]int{
		"start": start,
		"end":   end,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *SettingsHandler) HandleSetPortRange(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Start int `json:"start"`
		End   int `json:"end"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if err := h.Store.SetPortRange(req.Start, req.End); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status": "updated"}`))
}

func (h *SettingsHandler) HandleGetLogBufferSize(w http.ResponseWriter, r *http.Request) {
	val, err := h.Store.GetSetting("log_buffer_size")
	if err != nil {
		response := map[string]int{"log_buffer_size": config.DefaultLogBufferSize}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
		return
	}
	n, err := strconv.Atoi(val)
	if err != nil {
		http.Error(w, "invalid stored value for log_buffer_size", http.StatusInternalServerError)
		return
	}
	response := map[string]int{"log_buffer_size": n}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *SettingsHandler) HandleSetLogBufferSize(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LogBufferSize int `json:"log_buffer_size"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if req.LogBufferSize < 0 {
		http.Error(w, "log_buffer_size must be >= 0", http.StatusBadRequest)
		return
	}
	if err := h.Store.SetLogBufferSize(req.LogBufferSize); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if h.HubManager != nil {
		h.HubManager.SetDefaultHistorySize(req.LogBufferSize)
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"updated"}`))
}

func (h *SettingsHandler) HandleGetPublicIP(w http.ResponseWriter, r *http.Request) {
	val, err := h.Store.GetSetting("public_ip")
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"public_ip": "localhost"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"public_ip": val})
}

func (h *SettingsHandler) HandleSetPublicIP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PublicIP string `json:"public_ip"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if req.PublicIP == "" {
		http.Error(w, "public_ip cannot be empty", http.StatusBadRequest)
		return
	}

	if err := h.Store.SetSetting("public_ip", req.PublicIP); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"updated"}`))
}

func (h *SettingsHandler) HandleGetBackupStorage(w http.ResponseWriter, r *http.Request) {
	if h.BackupManager == nil {
		http.Error(w, "Backup manager unavailable", http.StatusServiceUnavailable)
		return
	}
	cfg, err := h.BackupManager.GetStorageConfig()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg.ToPublic())
}

func (h *SettingsHandler) HandleSetBackupStorage(w http.ResponseWriter, r *http.Request) {
	if h.BackupManager == nil {
		http.Error(w, "Backup manager unavailable", http.StatusServiceUnavailable)
		return
	}
	var req backupstorage.Config
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if err := h.BackupManager.SetStorageConfig(req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cfg, err := h.BackupManager.GetStorageConfig()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.recordAudit(r, "settings.backup_storage.update", "setting", "backup_storage_config", "", map[string]any{
		"provider": cfg.Provider,
		"bucket":   cfg.Bucket,
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cfg.ToPublic())
}

func (h *SettingsHandler) HandleTestBackupStorage(w http.ResponseWriter, r *http.Request) {
	if h.BackupManager == nil {
		http.Error(w, "Backup manager unavailable", http.StatusServiceUnavailable)
		return
	}

	var req backupstorage.Config
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
	}

	var testErr error
	if req.Provider != "" {
		testErr = h.BackupManager.TestStorageConfig(r.Context(), req)
	} else {
		testErr = h.BackupManager.TestStorageConnectivity(r.Context())
	}

	if testErr != nil {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":      false,
			"message": testErr.Error(),
		})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":      true,
		"message": "Connection succeeded",
	})
}

func (h *SettingsHandler) HandleGetSFTPSettings(w http.ResponseWriter, r *http.Request) {
	if h.SFTPServer == nil {
		http.Error(w, "SFTP server unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(h.SFTPServer.Status())
}

func (h *SettingsHandler) HandleSetSFTPSettings(w http.ResponseWriter, r *http.Request) {
	if h.SFTPServer == nil {
		http.Error(w, "SFTP server unavailable", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		Enabled     bool   `json:"enabled"`
		BindAddress string `json:"bind_address"`
		Port        int    `json:"port"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	bindAddr := strings.TrimSpace(req.BindAddress)
	if bindAddr == "" {
		bindAddr = sftp.DefaultBindAddress
	}
	port := req.Port
	if port == 0 {
		port = sftp.DefaultPort
	}
	if port < 1 || port > 65535 {
		http.Error(w, "port must be between 1 and 65535", http.StatusBadRequest)
		return
	}

	cfg := sftp.Config{
		Enabled:     req.Enabled,
		BindAddress: bindAddr,
		Port:        port,
	}

	if err := h.SFTPServer.ApplyConfig(cfg); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := h.SFTPServer.SaveConfig(cfg); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "settings.sftp.update", "setting", "sftp", "", map[string]any{
		"enabled":      cfg.Enabled,
		"bind_address": cfg.BindAddress,
		"port":         cfg.Port,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(h.SFTPServer.Status())
}

func (h *SettingsHandler) HandleGetServerSFTPInfo(w http.ResponseWriter, r *http.Request) {
	serverID := r.PathValue("id")
	if serverID == "" {
		http.Error(w, "Missing server ID", http.StatusBadRequest)
		return
	}

	if !h.hasPermission(r, serverID, domain.PermFilesRead) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if h.Store != nil {
		srv, err := h.Store.GetServerByID(serverID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if srv == nil {
			http.Error(w, "Server not found", http.StatusNotFound)
			return
		}
	}

	username := ""
	if claims, ok := r.Context().Value(domain.UserContextKey).(map[string]string); ok {
		username = claims["username"]
		if username == "" && claims["id"] != "" && h.Store != nil {
			if u, err := h.Store.GetUserByID(claims["id"]); err == nil && u != nil {
				username = u.Username
			}
		}
	}

	status := sftp.Status{
		Enabled:     false,
		BindAddress: sftp.DefaultBindAddress,
		Port:        sftp.DefaultPort,
	}
	if h.SFTPServer != nil {
		status = h.SFTPServer.Status()
	}

	host := ""
	if h.Store != nil {
		if pubIP, err := h.Store.GetSetting("public_ip"); err == nil && strings.TrimSpace(pubIP) != "" {
			host = strings.TrimSpace(pubIP)
		}
	}
	if host == "" {
		if status.BindAddress != "" && status.BindAddress != "0.0.0.0" && status.BindAddress != "::" {
			host = status.BindAddress
		} else if r.Host != "" {
			if parsedHost, _, err := net.SplitHostPort(r.Host); err == nil && parsedHost != "" {
				host = parsedHost
			} else {
				host = r.Host
			}
		} else {
			host = "localhost"
		}
	}

	canWrite := h.hasPermission(r, serverID, domain.PermFilesWrite)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"enabled":          status.Enabled,
		"host":             host,
		"port":             status.Port,
		"username":         username + "." + serverID,
		"can_write":        canWrite,
		"host_fingerprint": status.HostFingerprint,
	})
}

func (h *SettingsHandler) HandleGetPluginUpdateSettings(w http.ResponseWriter, r *http.Request) {
	enabled := true
	intervalHours := 24
	if h.Store != nil {
		if raw, err := h.Store.GetSetting("plugin_update_check_enabled"); err == nil {
			enabled = !strings.EqualFold(strings.TrimSpace(raw), "false")
		}
		if raw, err := h.Store.GetSetting("plugin_update_check_interval_hours"); err == nil {
			if parsed, convErr := strconv.Atoi(strings.TrimSpace(raw)); convErr == nil && parsed >= 1 && parsed <= 8760 {
				intervalHours = parsed
			}
		}
	} else if h.Manager != nil && h.Manager.Plugins != nil {
		enabled, intervalHours = h.Manager.Plugins.GetUpdateCheckConfig()
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"enabled":        enabled,
		"interval_hours": intervalHours,
	})
}

func (h *SettingsHandler) HandleSetPluginUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled       bool `json:"enabled"`
		IntervalHours int  `json:"interval_hours"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if req.IntervalHours < 1 || req.IntervalHours > 8760 {
		http.Error(w, "interval_hours must be between 1 and 8760", http.StatusBadRequest)
		return
	}
	if h.Store != nil {
		enabledVal := "false"
		if req.Enabled {
			enabledVal = "true"
		}
		if err := h.Store.SetSetting("plugin_update_check_enabled", enabledVal); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := h.Store.SetSetting("plugin_update_check_interval_hours", strconv.Itoa(req.IntervalHours)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if h.Manager != nil && h.Manager.Plugins != nil {
		h.Manager.Plugins.SetUpdateCheckConfig(req.Enabled, req.IntervalHours)
	}
	h.recordAudit(r, "settings.plugin_updates.update", "setting", "plugin_updates", "", map[string]any{
		"enabled":        req.Enabled,
		"interval_hours": req.IntervalHours,
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"enabled":        req.Enabled,
		"interval_hours": req.IntervalHours,
	})
}
