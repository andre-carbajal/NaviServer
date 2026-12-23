package handlers

import (
	"net/http"

	"naviserver/internal/addons"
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
	AddonsManager *addons.Manager
	Scheduler     *scheduler.Scheduler
	Webhooks      *webhooks.Dispatcher
	SFTPServer    *sftp.Server
	TunnelManager *tunnel.Manager
	Config        *config.Config
	Audit         *audit.Logger
}

func NewBaseHandler(
	manager *server.Manager,
	supervisor *runner.Supervisor,
	store *storage.GormStore,
	hubManager *ws.HubManager,
	backupManager *backup.Manager,
	addonsManager *addons.Manager,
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
		AddonsManager: addonsManager,
		Config:        cfg,
		Audit:         auditLogger,
	}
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
		if claims, ok := r.Context().Value(domain.UserContextKey).(map[string]string); ok {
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
	userCtx := r.Context().Value(domain.UserContextKey)
	if userCtx == nil {
		return false
	}
	claims := userCtx.(map[string]string)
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
