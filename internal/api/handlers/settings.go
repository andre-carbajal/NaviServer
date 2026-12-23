package handlers

import (
	"encoding/json"
	"errors"
	"io"
	backupstorage "naviserver/internal/backup/storage"
	"naviserver/internal/config"
	"net/http"
	"strconv"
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
