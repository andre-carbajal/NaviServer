package audit

import (
	"net"
	"net/http"
	"strings"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/logging"

	"github.com/google/uuid"
)

type ActivityLog struct {
	ID            string         `json:"id"`
	Timestamp     time.Time      `json:"timestamp"`
	ActorUserID   string         `json:"actor_user_id"`
	ActorUsername string         `json:"actor_username"`
	ActorIP       string         `json:"actor_ip"`
	Action        string         `json:"action"`
	ResourceType  string         `json:"resource_type"`
	ResourceID    string         `json:"resource_id"`
	ServerID      string         `json:"server_id"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

type Filter struct {
	Limit    int
	Offset   int
	Action   string
	Actor    string
	ServerID string
}

type Store interface {
	CreateActivityLog(entry *ActivityLog) error
	ListActivityLogs(filter Filter) ([]ActivityLog, int64, error)
}

type Logger struct {
	store      Store
	trustProxy bool
}

func NewLogger(store Store, trustProxy bool) *Logger {
	return &Logger{
		store:      store,
		trustProxy: trustProxy,
	}
}

func (l *Logger) Record(r *http.Request, action, resourceType, resourceID, serverID string, metadata map[string]any) {
	if l == nil || l.store == nil {
		return
	}
	var userID, username, ip string
	if r != nil {
		ip = ClientIP(r, l.trustProxy)
		if claims, ok := r.Context().Value(domain.UserContextKey).(map[string]string); ok {
			userID = claims["id"]
			username = claims["username"]
			if username == "" {
				username = userID
			}
		}
	}
	l.RecordWithActor(userID, username, ip, action, resourceType, resourceID, serverID, metadata)
}

func (l *Logger) RecordWithActor(userID, username, ip, action, resourceType, resourceID, serverID string, metadata map[string]any) {
	if l == nil || l.store == nil {
		return
	}
	entry := &ActivityLog{
		ID:            uuid.NewString(),
		Timestamp:     time.Now().UTC(),
		ActorUserID:   userID,
		ActorUsername: username,
		ActorIP:       ip,
		Action:        action,
		ResourceType:  resourceType,
		ResourceID:    resourceID,
		ServerID:      serverID,
		Metadata:      metadata,
	}
	if err := l.store.CreateActivityLog(entry); err != nil {
		logging.Component("daemon").Warn("failed to persist activity log", "action", action, "error", err)
	}
}

func ClientIP(r *http.Request, trustProxy bool) string {
	if r == nil {
		return ""
	}
	if trustProxy {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if first != "" {
				return first
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
