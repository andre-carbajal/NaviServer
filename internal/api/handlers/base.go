package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"naviserver/internal/audit"
	"naviserver/internal/backup"
	"naviserver/internal/config"
	"naviserver/internal/domain"
	"naviserver/internal/runner"
	"naviserver/internal/scheduler"
	"naviserver/internal/server"
	"naviserver/internal/sftp"
	"naviserver/internal/storage"
	"naviserver/internal/tunnel"
	"naviserver/internal/webhooks"
	"naviserver/internal/ws"
)

type BaseHandler struct {
	Manager       *server.Manager
	Supervisor    *runner.Supervisor
	Store         *storage.GormStore
	HubManager    *ws.HubManager
	BackupManager *backup.Manager
	Scheduler     *scheduler.Scheduler
	Webhooks      *webhooks.Dispatcher
	SFTPServer    *sftp.Server
	TunnelManager *tunnel.Manager
	Config        *config.Config
	Audit         *audit.Logger
	OnRestart     func()
}

func NewBaseHandler(
	manager *server.Manager,
	supervisor *runner.Supervisor,
	store *storage.GormStore,
	hubManager *ws.HubManager,
	backupManager *backup.Manager,
	cfg *config.Config,
) *BaseHandler {
	trustProxy := cfg != nil && cfg.API.TrustProxy
	var auditLogger *audit.Logger
	if store != nil {
		auditLogger = audit.NewLogger(store, trustProxy)
	}
	return &BaseHandler{
		Manager:       manager,
		Supervisor:    supervisor,
		Store:         store,
		HubManager:    hubManager,
		BackupManager: backupManager,
		Config:        cfg,
		Audit:         auditLogger,
	}
}

const (
	headerContentType = "Content-Type"
	contentTypeJSON   = "application/json"
	errMissingID      = "Missing ID"
	errForbidden      = "Forbidden"
	errUnauthorized   = "Unauthorized"
	errInvalidJSON    = "Invalid JSON"
	errServerNotFound = "Server not found"
)

func attachmentContentDisposition(filename string) string {
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, filepath.Base(filename))
	if clean == "" || clean == "." || clean == ".." {
		clean = "download"
	}
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(clean)
	return fmt.Sprintf(`attachment; filename="%s"`, escaped)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set(headerContentType, contentTypeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	http.Error(w, msg, status)
}

func userClaims(r *http.Request) (map[string]string, bool) {
	if r == nil {
		return nil, false
	}
	claims, ok := r.Context().Value(domain.UserContextKey).(map[string]string)
	if !ok || claims == nil {
		return nil, false
	}
	return claims, true
}

func (h *BaseHandler) writeJSON(w http.ResponseWriter, status int, payload any) {
	writeJSON(w, status, payload)
}

func (h *BaseHandler) writeError(w http.ResponseWriter, status int, msg string) {
	writeError(w, status, msg)
}

func (h *BaseHandler) userClaims(r *http.Request) (map[string]string, bool) {
	return userClaims(r)
}

func (h *BaseHandler) emitWebhook(event, serverID string, data map[string]any) {
	if h != nil && h.Webhooks != nil {
		h.Webhooks.Emit(event, serverID, data)
	}
}

func (h *BaseHandler) trustProxy() bool {
	return h != nil && h.Config != nil && h.Config.API.TrustProxy
}

func (h *BaseHandler) auditLogger() *audit.Logger {
	if h == nil {
		return nil
	}
	if h.Audit != nil {
		return h.Audit
	}
	if h.Store != nil {
		return audit.NewLogger(h.Store, h.trustProxy())
	}
	return nil
}

func (h *BaseHandler) recordAudit(r *http.Request, action, resourceType, resourceID, serverID string, metadata map[string]any) {
	logger := h.auditLogger()
	if logger == nil {
		return
	}
	var userID, username, ip string
	if r != nil {
		ip = audit.ClientIP(r, h.trustProxy())
		if claims, ok := h.userClaims(r); ok {
			userID = claims["id"]
			username = claims["username"]
			if username == "" && userID != "" && h.Store != nil {
				if u, err := h.Store.GetUserByID(userID); err == nil && u != nil {
					username = u.Username
				}
			}
			if username == "" {
				username = userID
			}
		}
	}
	logger.RecordWithActor(userID, username, ip, action, resourceType, resourceID, serverID, metadata)
}

func (h *BaseHandler) recordAuditWithActor(r *http.Request, userID, username, action, resourceType, resourceID, serverID string, metadata map[string]any) {
	logger := h.auditLogger()
	if logger == nil {
		return
	}
	ip := audit.ClientIP(r, h.trustProxy())
	logger.RecordWithActor(userID, username, ip, action, resourceType, resourceID, serverID, metadata)
}

func (h *BaseHandler) hasAPIKeyScope(r *http.Request, perm string) bool {
	if r == nil {
		return true
	}
	scopesVal := r.Context().Value(domain.APIKeyScopesContextKey)
	if scopesVal == nil {
		return true
	}
	scopes, ok := scopesVal.([]string)
	if !ok {
		return false
	}
	for _, s := range scopes {
		if s == "*" || s == "admin" || s == perm {
			return true
		}
	}
	return false
}

func (h *BaseHandler) hasPermission(r *http.Request, serverID string, perm string) bool {
	if !h.hasAPIKeyScope(r, perm) {
		return false
	}
	return h.checkPermission(r, serverID, func(p *domain.Permission) bool {
		return p.Has(perm)
	})
}

func (h *BaseHandler) hasAnyPermission(r *http.Request, serverID string, perms ...string) bool {
	for _, perm := range perms {
		if h.hasPermission(r, serverID, perm) {
			return true
		}
	}
	return false
}

func (h *BaseHandler) checkPermission(r *http.Request, serverID string, check func(*domain.Permission) bool) bool {
	claims, ok := h.userClaims(r)
	if !ok {
		return false
	}
	role := claims["role"]
	if role == "admin" {
		return true
	}

	userID := claims["id"]
	if h.Store == nil {
		return false
	}
	perms, err := h.Store.GetPermissions(userID)
	if err != nil {
		return false
	}

	for _, p := range perms {
		if p.ServerID == serverID {
			return check(&p)
		}
	}
	return false
}
