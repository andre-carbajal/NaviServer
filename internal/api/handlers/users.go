package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"naviserver/internal/domain"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type UsersHandler struct {
	*BaseHandler
}

func (h *UsersHandler) HandleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.Store.ListUsers()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(users)
}

func (h *UsersHandler) HandleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if req.Username == "" || req.Password == "" {
		http.Error(w, "Username and password required", http.StatusBadRequest)
		return
	}

	if strings.Contains(req.Username, " ") {
		http.Error(w, "Username cannot contain spaces", http.StatusBadRequest)
		return
	}

	existing, err := h.Store.GetUserByUsername(req.Username)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if existing != nil {
		http.Error(w, "User already exists", http.StatusConflict)
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Error hashing password", http.StatusInternalServerError)
		return
	}

	newUser := &domain.User{
		ID:       uuid.NewString(),
		Username: req.Username,
		Password: string(hashedPassword),
		Role:     "user",
	}

	if err := h.Store.CreateUser(newUser); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "user.created", "user", newUser.ID, "", map[string]any{
		"username": newUser.Username,
		"role":     newUser.Role,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(newUser)
}

func (h *UsersHandler) HandleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	userCtx := r.Context().Value(domain.UserContextKey)
	if userCtx != nil {
		claims := userCtx.(map[string]string)
		if claims["id"] == id {
			http.Error(w, "Cannot delete your own account", http.StatusBadRequest)
			return
		}
	}

	if err := h.Store.DeleteUser(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "user.deleted", "user", id, "", nil)

	w.WriteHeader(http.StatusNoContent)
}

func (h *UsersHandler) HandleUpdatePermissions(w http.ResponseWriter, r *http.Request) {
	var req []domain.Permission
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	pathUserID := r.PathValue("id")
	targetUserID := pathUserID
	for i := range req {
		if req[i].UserID == "" && pathUserID != "" {
			req[i].UserID = pathUserID
		}
		if targetUserID == "" && req[i].UserID != "" {
			targetUserID = req[i].UserID
		}
		req[i].Normalize()
	}

	var err error
	if targetUserID != "" {
		err = h.Store.SetUserPermissions(targetUserID, req)
	} else {
		err = h.Store.SetPermissions(req)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "user.permissions_updated", "user", targetUserID, "", map[string]any{
		"servers_count": len(req),
	})

	w.WriteHeader(http.StatusOK)
}

func (h *UsersHandler) HandleGetPermissions(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	perms, err := h.Store.GetPermissions(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(perms)
}

func (h *UsersHandler) HandleUpdatePassword(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Missing ID", http.StatusBadRequest)
		return
	}

	userCtx := r.Context().Value(domain.UserContextKey)
	if userCtx == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	claims := userCtx.(map[string]string)
	if claims["role"] != "admin" && claims["id"] != id {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if req.Password == "" {
		http.Error(w, "Password cannot be empty", http.StatusBadRequest)
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Error hashing password", http.StatusInternalServerError)
		return
	}

	if err := h.Store.UpdatePassword(id, string(hashedPassword)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	h.recordAudit(r, "user.password_updated", "user", id, "", nil)

	w.WriteHeader(http.StatusOK)
}
