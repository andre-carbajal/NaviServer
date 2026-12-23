package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/storage"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
)

type SSHKeysHandler struct {
	*BaseHandler
}

func (h *SSHKeysHandler) HandleListSSHKeys(w http.ResponseWriter, r *http.Request) {
	ctxData, ok := r.Context().Value(domain.UserContextKey).(map[string]string)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	keys, err := h.Store.ListUserSSHKeys(ctxData["id"])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if keys == nil {
		keys = []domain.UserSSHKey{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ssh_keys": keys,
	})
}

func (h *SSHKeysHandler) HandleCreateSSHKey(w http.ResponseWriter, r *http.Request) {
	ctxData, ok := r.Context().Value(domain.UserContextKey).(map[string]string)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		Name      string `json:"name"`
		PublicKey string `json:"public_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		http.Error(w, "SSH key name is required", http.StatusBadRequest)
		return
	}

	rawPubKey := strings.TrimSpace(req.PublicKey)
	if rawPubKey == "" {
		http.Error(w, "public_key is required", http.StatusBadRequest)
		return
	}

	parsedKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(rawPubKey))
	if err != nil {
		http.Error(w, "Invalid SSH public key", http.StatusBadRequest)
		return
	}

	fingerprint := ssh.FingerprintSHA256(parsedKey)

	key := &domain.UserSSHKey{
		ID:          uuid.NewString(),
		UserID:      ctxData["id"],
		Name:        name,
		PublicKey:   rawPubKey,
		Fingerprint: fingerprint,
		CreatedAt:   time.Now().UTC(),
	}

	if err := h.Store.CreateUserSSHKey(key); err != nil {
		if errors.Is(err, storage.ErrDuplicateSSHKey) {
			http.Error(w, "SSH key already exists", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "ssh_key.create", "ssh_key", key.ID, "", map[string]any{
		"name":        key.Name,
		"fingerprint": key.Fingerprint,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ssh_key": key,
	})
}

func (h *SSHKeysHandler) HandleDeleteSSHKey(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing SSH key ID", http.StatusBadRequest)
		return
	}

	ctxData, ok := r.Context().Value(domain.UserContextKey).(map[string]string)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	key, err := h.Store.GetUserSSHKeyByID(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if key == nil {
		http.Error(w, "SSH key not found", http.StatusNotFound)
		return
	}
	if key.UserID != ctxData["id"] {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	if err := h.Store.DeleteUserSSHKey(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "ssh_key.delete", "ssh_key", key.ID, "", map[string]any{
		"name":        key.Name,
		"fingerprint": key.Fingerprint,
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{
		"deleted": true,
	})
}
