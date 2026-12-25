package api

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	openapispec "naviserver/api"
	"naviserver/internal/addons"
	"naviserver/internal/api/handlers"
	"naviserver/internal/audit"
	"naviserver/internal/backup"
	"naviserver/internal/config"
	"naviserver/internal/logging"
	"naviserver/internal/runner"
	"naviserver/internal/scheduler"
	"naviserver/internal/server"
	"naviserver/internal/sftp"
	"naviserver/internal/storage"
	"naviserver/internal/tunnel"
	"naviserver/internal/upload"
	"naviserver/internal/webhooks"
	"naviserver/internal/ws"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
)

type Server struct {
	Manager         *server.Manager
	Supervisor      *runner.Supervisor
	Store           *storage.GormStore
	HubManager      *ws.HubManager
	BackupManager   *backup.Manager
	AddonsManager   *addons.Manager
	UploadManager   *upload.Manager
	Scheduler       *scheduler.Scheduler
	Webhooks        *webhooks.Dispatcher
	SFTPServer      *sftp.Server
	TunnelManager   *tunnel.Manager
	Config          *config.Config
	RateLimiter     *RateLimiter
	RateLimitConfig *RateLimitConfig
}

func NewAPIServer(
	manager *server.Manager,
	supervisor *runner.Supervisor,
	store *storage.GormStore,
	hubManager *ws.HubManager,
	backupManager *backup.Manager,
	addonsManager *addons.Manager,
	uploadManager *upload.Manager,
	cfg *config.Config,
) *Server {
	return &Server{
		Manager:       manager,
		Supervisor:    supervisor,
		Store:         store,
		HubManager:    hubManager,
		BackupManager: backupManager,
		AddonsManager: addonsManager,
		UploadManager: uploadManager,
		Config:        cfg,
	}
}

func (api *Server) CreateHTTPServer(listenAddr string) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /api/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(openapispec.OpenAPISpec)
	})
	mux.HandleFunc("GET /api/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		payload, err := getOpenAPISpecJSON()
		if err != nil {
			http.Error(w, "Failed to render OpenAPI JSON", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	})
	mux.HandleFunc("GET /api/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(openAPIDocsHTML))
	})

	ex, err := os.Executable()
	var webDistPath string
	if err == nil {
		exPath := filepath.Dir(ex)

		path1 := filepath.Join(exPath, "web_dist")
		if _, err := os.Stat(path1); err == nil {
			webDistPath = path1
		} else {
			path2 := filepath.Join(filepath.Dir(exPath), "Resources", "web_dist")
			if _, err := os.Stat(path2); err == nil {
				webDistPath = path2
			} else {
				webDistPath = "web_dist"
			}
		}
	} else {
		webDistPath = "web_dist"
	}

	fileServer := http.FileServer(http.Dir(webDistPath))
	serveWebApp := func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(webDistPath, "index.html"))
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := filepath.Join(webDistPath, r.URL.Path)
		_, err := os.Stat(path)
		if os.IsNotExist(err) {
			serveWebApp(w, r)
			return
		}
		fileServer.ServeHTTP(w, r)
	})

	baseHandler := handlers.NewBaseHandler(api.Manager, api.Supervisor, api.Store, api.HubManager, api.BackupManager, api.AddonsManager, api.Config)
	baseHandler.Scheduler = api.Scheduler
	baseHandler.Webhooks = api.Webhooks
	baseHandler.SFTPServer = api.SFTPServer
	baseHandler.TunnelManager = api.TunnelManager

	authHandler := &handlers.AuthHandler{BaseHandler: baseHandler}
	sshKeysHandler := &handlers.SSHKeysHandler{BaseHandler: baseHandler}
	tunnelsHandler := &handlers.TunnelsHandler{BaseHandler: baseHandler}
	auditHandler := &handlers.AuditHandler{BaseHandler: baseHandler}
	serverHandler := &handlers.ServerHandler{BaseHandler: baseHandler}
	filesHandler := &handlers.FilesHandler{BaseHandler: baseHandler}
	backupHandler := &handlers.BackupHandler{BaseHandler: baseHandler}
	settingsHandler := &handlers.SettingsHandler{BaseHandler: baseHandler}
	systemHandler := &handlers.SystemHandler{BaseHandler: baseHandler}
	usersHandler := &handlers.UsersHandler{BaseHandler: baseHandler}
	linksHandler := &handlers.LinksHandler{BaseHandler: baseHandler}
	wsHandler := &handlers.WSHandler{BaseHandler: baseHandler}
	loadersHandler := &handlers.LoadersHandler{BaseHandler: baseHandler}
	addonsHandler := &handlers.AddonsHandler{BaseHandler: baseHandler}
	schedulesHandler := &handlers.SchedulesHandler{BaseHandler: baseHandler}
	webhooksHandler := &handlers.WebhooksHandler{BaseHandler: baseHandler}
	uploadHandler := &handlers.UploadHandler{
		BaseHandler:   baseHandler,
		UploadManager: api.UploadManager,
	}

	rl := api.RateLimiter
	if rl == nil {
		rl = NewRateLimiter()
	}
	rlCfg := DefaultRateLimitConfig()
	if api.RateLimitConfig != nil {
		rlCfg = *api.RateLimitConfig
	}
	trustProxy := api.Config != nil && api.Config.API.TrustProxy
	rateLimitAuth := func(bucket string, h http.HandlerFunc) http.Handler {
		return rl.Middleware(bucket, rlCfg.Auth, trustProxy, h)
	}
	rateLimitPublic := func(bucket string, h http.HandlerFunc) http.Handler {
		return rl.Middleware(bucket, rlCfg.Public, trustProxy, h)
	}

	mux.Handle("POST /auth/login", rateLimitAuth("auth:login", authHandler.HandleLogin))
	mux.HandleFunc("POST /auth/logout", authHandler.HandleLogout)
	mux.Handle("POST /auth/setup", rateLimitAuth("auth:setup", authHandler.HandleSetup))
	mux.HandleFunc("GET /auth/setup", authHandler.HandleCheckSetup)
	mux.Handle("POST /auth/2fa/verify", rateLimitAuth("auth:2fa:verify", authHandler.Handle2FAVerify))
	mux.Handle("POST /public-links/{token}/access", rateLimitPublic("public:access", linksHandler.HandleAccessPublicLink))
	mux.Handle("GET /public-links/{token}", rateLimitPublic("public:info", linksHandler.HandleGetPublicServerInfo))

	protect := func(h http.HandlerFunc, role string) http.Handler {
		return api.AuthMiddleware(h, role, api.Config.JWTSecret)
	}

	pluginHandler := &handlers.PluginHandler{BaseHandler: baseHandler}
	for _, route := range []string{"POST /plugins", "DELETE /plugins/{id}", "POST /plugins/{id}/update", "PUT /plugins/{id}/policy", "GET /plugins/github-credentials", "PUT /plugins/github-credentials", "DELETE /plugins/github-credentials"} {
		mux.Handle(route, protect(pluginHandler.Management, "admin"))
	}
	mux.Handle("GET /plugins/official", protect(pluginHandler.OfficialCatalog, "admin"))
	mux.Handle("GET /plugins/{id}/configuration", protect(pluginHandler.PluginConfiguration, "admin"))
	mux.Handle("PUT /plugins/{id}/configuration", protect(pluginHandler.PluginConfiguration, "admin"))
	mux.HandleFunc("GET /plugins", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept")
		if wantsHTMLDocument(r) {
			serveWebApp(w, r)
			return
		}
		protect(pluginHandler.Management, "admin").ServeHTTP(w, r)
	})
	mux.Handle("GET /server-types", protect(pluginHandler.Types, ""))
	mux.Handle("GET /recipes", protect(pluginHandler.Recipes, "admin"))
	mux.Handle("POST /recipes", protect(pluginHandler.Recipes, "admin"))
	mux.Handle("GET /recipes/{id}/{version}/terms", protect(pluginHandler.RecipeTerms, "admin"))
	mux.Handle("GET /plugin-contributions", protect(pluginHandler.Contributions, ""))
	mux.Handle("POST /plugin-servers", protect(pluginHandler.Provision, "admin"))
	mux.Handle("GET /plugin-jobs/{id}", protect(pluginHandler.Job, ""))
	mux.Handle("DELETE /plugin-jobs/{id}", protect(pluginHandler.Job, ""))
	mux.Handle("GET /plugins/{id}/consent-requirements", protect(pluginHandler.Consent, "admin"))
	mux.Handle("GET /servers/{id}/configuration", protect(pluginHandler.Configuration, "admin"))
	mux.Handle("PUT /servers/{id}/configuration", protect(pluginHandler.Configuration, "admin"))
	mux.Handle("GET /plugin-assets/{id}/{version}/{path...}", protect(pluginHandler.Assets, ""))
	mux.Handle("POST /plugins/{id}/operations", protect(pluginHandler.Operations, ""))

	mux.Handle("DELETE /public-links/{token}", protect(linksHandler.HandleDeletePublicLink, ""))

	mux.Handle("GET /auth/me", protect(authHandler.HandleMe, ""))
	mux.Handle("GET /auth/2fa/status", protect(authHandler.Handle2FAStatus, ""))
	mux.Handle("POST /auth/2fa/setup", protect(authHandler.Handle2FASetup, ""))
	mux.Handle("POST /auth/2fa/enable", protect(authHandler.Handle2FAEnable, ""))
	mux.Handle("POST /auth/2fa/disable", protect(authHandler.Handle2FADisable, ""))
	mux.Handle("GET /auth/sessions", protect(authHandler.HandleListSessions, ""))
	mux.Handle("DELETE /auth/sessions/{id}", protect(authHandler.HandleRevokeSession, ""))
	mux.Handle("GET /auth/api-keys", protect(authHandler.HandleListAPIKeys, ""))
	mux.Handle("POST /auth/api-keys", protect(authHandler.HandleCreateAPIKey, ""))
	mux.Handle("DELETE /auth/api-keys/{id}", protect(authHandler.HandleDeleteAPIKey, ""))
	mux.Handle("GET /auth/ssh-keys", protect(sshKeysHandler.HandleListSSHKeys, ""))
	mux.Handle("POST /auth/ssh-keys", protect(sshKeysHandler.HandleCreateSSHKey, ""))
	mux.Handle("DELETE /auth/ssh-keys/{id}", protect(sshKeysHandler.HandleDeleteSSHKey, ""))

	mux.Handle("GET /audit-logs", protect(auditHandler.HandleListAuditLogs, "admin"))
	mux.Handle("GET /servers/{id}/audit-logs", protect(auditHandler.HandleListServerAuditLogs, ""))
	mux.Handle("POST /uploads", protect(uploadHandler.HandleCreate, ""))
	mux.Handle("GET /uploads/{id}", protect(uploadHandler.HandleGet, ""))
	mux.Handle("PUT /uploads/{id}/chunk", protect(uploadHandler.HandleChunk, ""))
	mux.Handle("POST /uploads/{id}/complete", protect(uploadHandler.HandleComplete, ""))
	mux.Handle("DELETE /uploads/{id}", protect(uploadHandler.HandleDelete, ""))

	mux.Handle("GET /loaders", protect(loadersHandler.HandleGetLoaders, ""))
	mux.Handle("GET /loaders/{name}/versions", protect(loadersHandler.HandleGetLoaderVersions, ""))
	mux.Handle("GET /loaders/{name}/metadata", protect(loadersHandler.HandleGetLoaderMetadata, ""))

	mux.Handle("GET /servers", protect(serverHandler.HandleListServers, ""))
	mux.Handle("GET /servers-stats", protect(serverHandler.HandleGetAllServerStats, ""))
	mux.Handle("POST /servers", protect(serverHandler.HandleCreateServer, "admin"))

	getServerAPI := protect(serverHandler.HandleGetServer, "")
	mux.HandleFunc("GET /servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept")
		if wantsHTMLDocument(r) {
			serveWebApp(w, r)
			return
		}
		getServerAPI.ServeHTTP(w, r)
	})
	mux.Handle("GET /servers/{id}/stats", protect(serverHandler.HandleGetServerStats, ""))
	mux.Handle("GET /servers/{id}/stats/history", protect(serverHandler.HandleGetServerStatsHistory, ""))
	mux.Handle("GET /servers/{id}/settings", protect(serverHandler.HandleGetServerSettings, ""))
	mux.Handle("PUT /servers/{id}/settings", protect(serverHandler.HandleUpdateServerSettings, ""))
	mux.Handle("PUT /servers/{id}/auto-backup", protect(serverHandler.HandleUpdateServerAutoBackup, ""))
	mux.Handle("GET /servers/{id}/version-options", protect(serverHandler.HandleGetVersionOptions, "admin"))
	mux.Handle("POST /servers/{id}/version-update", protect(serverHandler.HandleUpdateServerVersion, "admin"))
	mux.HandleFunc("GET /servers/{id}/icon", serverHandler.HandleGetServerIcon)
	mux.Handle("POST /servers/{id}/icon", protect(serverHandler.HandleUploadServerIcon, "admin"))
	mux.Handle("DELETE /servers/{id}/icon", protect(serverHandler.HandleDeleteServerIcon, "admin"))
	mux.Handle("PUT /servers/{id}", protect(serverHandler.HandleUpdateServer, ""))
	mux.Handle("DELETE /servers/{id}", protect(serverHandler.HandleDeleteServer, "admin"))

	mux.Handle("GET /servers/{id}/files", protect(filesHandler.HandleListFiles, ""))
	mux.Handle("GET /servers/{id}/files/content", protect(filesHandler.HandleGetFileContent, ""))
	mux.Handle("PUT /servers/{id}/files/content", protect(filesHandler.HandleSaveFileContent, ""))
	mux.Handle("POST /servers/{id}/files/directory", protect(filesHandler.HandleCreateDirectory, ""))
	mux.Handle("DELETE /servers/{id}/files", protect(filesHandler.HandleDeleteFile, ""))
	mux.Handle("GET /servers/{id}/files/download", protect(filesHandler.HandleDownloadFile, ""))
	mux.Handle("POST /servers/{id}/files/upload", protect(filesHandler.HandleUploadFile, ""))
	mux.Handle("GET /servers/{id}/addons", protect(addonsHandler.HandleListAddons, ""))
	mux.Handle("GET /servers/{id}/addons/categories", protect(addonsHandler.HandleListAddonCategories, ""))
	mux.Handle("POST /servers/{id}/addons/sync", protect(addonsHandler.HandleSyncAddons, ""))
	mux.Handle("POST /servers/{id}/addons/search", protect(addonsHandler.HandleSearchAddons, ""))
	mux.Handle("POST /servers/{id}/addons/versions", protect(addonsHandler.HandleAddonVersions, ""))
	mux.Handle("POST /servers/{id}/addons/install-preview", protect(addonsHandler.HandleInstallPreview, ""))
	mux.Handle("POST /servers/{id}/addons/install", protect(addonsHandler.HandleInstallAddon, ""))
	mux.Handle("POST /servers/{id}/addons/update-all", protect(addonsHandler.HandleUpdateAllAddons, ""))
	mux.Handle("POST /servers/{id}/addons/{addonId}/update", protect(addonsHandler.HandleUpdateAddon, ""))
	mux.Handle("POST /servers/{id}/addons/{addonId}/disabled", protect(addonsHandler.HandleSetAddonDisabled, ""))
	mux.Handle("DELETE /servers/{id}/addons/{addonId}", protect(addonsHandler.HandleDeleteAddon, ""))

	mux.Handle("POST /servers/{id}/start", protect(serverHandler.HandleStartServer, ""))
	mux.Handle("POST /servers/{id}/eula", protect(serverHandler.HandleAcceptJavaEULA, ""))
	mux.Handle("POST /servers/{id}/stop", protect(serverHandler.HandleStopServer, ""))
	mux.Handle("POST /servers/{id}/restart", protect(serverHandler.HandleRestartServer, ""))
	mux.Handle("POST /servers/{id}/kill", protect(serverHandler.HandleKillServer, ""))
	mux.Handle("POST /servers/{id}/backup", protect(serverHandler.HandleBackupServer, ""))
	mux.Handle("GET /servers/{id}/backups", protect(backupHandler.HandleListBackupsByServer, ""))

	mux.Handle("GET /backups", protect(backupHandler.HandleListAllBackups, ""))
	mux.Handle("POST /backups/upload", protect(backupHandler.HandleUploadBackup, ""))
	mux.Handle("PUT /backups/{name}", protect(backupHandler.HandleUpdateBackup, "admin"))
	mux.Handle("DELETE /backups/{name}", protect(backupHandler.HandleDeleteBackup, ""))
	mux.Handle("GET /backups/{name}/download", protect(backupHandler.HandleDownloadBackup, ""))
	mux.Handle("DELETE /backups/progress/{id}", protect(backupHandler.HandleCancelBackup, ""))
	mux.Handle("POST /backups/{name}/restore", protect(backupHandler.HandleRestoreBackup, ""))

	mux.Handle("GET /settings/port-range", protect(settingsHandler.HandleGetPortRange, "admin"))
	mux.Handle("PUT /settings/port-range", protect(settingsHandler.HandleSetPortRange, "admin"))
	mux.Handle("GET /settings/log-buffer-size", protect(settingsHandler.HandleGetLogBufferSize, "admin"))
	mux.Handle("PUT /settings/log-buffer-size", protect(settingsHandler.HandleSetLogBufferSize, "admin"))
	mux.Handle("GET /settings/public-ip", protect(settingsHandler.HandleGetPublicIP, ""))
	mux.Handle("PUT /settings/public-ip", protect(settingsHandler.HandleSetPublicIP, "admin"))
	mux.Handle("GET /settings/backup-storage", protect(settingsHandler.HandleGetBackupStorage, "admin"))
	mux.Handle("PUT /settings/backup-storage", protect(settingsHandler.HandleSetBackupStorage, "admin"))
	mux.Handle("POST /settings/backup-storage/test", protect(settingsHandler.HandleTestBackupStorage, "admin"))
	mux.Handle("GET /settings/sftp", protect(settingsHandler.HandleGetSFTPSettings, "admin"))
	mux.Handle("PUT /settings/sftp", protect(settingsHandler.HandleSetSFTPSettings, "admin"))
	mux.Handle("GET /servers/{id}/sftp-info", protect(settingsHandler.HandleGetServerSFTPInfo, ""))

	mux.Handle("GET /tunnels", protect(tunnelsHandler.HandleListTunnels, "admin"))
	mux.Handle("POST /tunnels", protect(tunnelsHandler.HandleCreateTunnel, "admin"))
	mux.Handle("GET /tunnels/agents", protect(tunnelsHandler.HandleListPlayitAgents, ""))
	mux.Handle("POST /tunnels/agents/claim", protect(tunnelsHandler.HandleStartPlayitAgentClaim, "admin"))
	mux.Handle("POST /tunnels/agents/claim/poll", protect(tunnelsHandler.HandlePollPlayitAgentClaim, "admin"))
	mux.Handle("GET /tunnels/agents/{id}/logs", protect(tunnelsHandler.HandleGetPlayitAgentLogs, "admin"))
	mux.Handle("PUT /tunnels/agents/{id}", protect(tunnelsHandler.HandleUpdatePlayitAgent, "admin"))
	mux.Handle("DELETE /tunnels/agents/{id}", protect(tunnelsHandler.HandleDeletePlayitAgent, "admin"))
	mux.Handle("GET /tunnels/playit/status", protect(tunnelsHandler.HandlePlayitStatus, "admin"))
	mux.Handle("POST /tunnels/playit/install", protect(tunnelsHandler.HandleInstallPlayitBinary, "admin"))
	mux.Handle("POST /tunnels/playit/claim", protect(tunnelsHandler.HandleStartPlayitClaim, "admin"))
	mux.Handle("POST /tunnels/playit/claim/poll", protect(tunnelsHandler.HandlePollPlayitClaim, "admin"))
	mux.Handle("PUT /tunnels/{id}", protect(tunnelsHandler.HandleUpdateTunnel, "admin"))
	mux.Handle("DELETE /tunnels/{id}", protect(tunnelsHandler.HandleDeleteTunnel, "admin"))
	mux.Handle("POST /tunnels/{id}/start", protect(tunnelsHandler.HandleStartTunnel, "admin"))
	mux.Handle("POST /tunnels/{id}/stop", protect(tunnelsHandler.HandleStopTunnel, "admin"))
	mux.Handle("GET /tunnels/{id}/logs", protect(tunnelsHandler.HandleGetTunnelLogs, "admin"))
	mux.Handle("GET /servers/{id}/tunnels", protect(tunnelsHandler.HandleListServerTunnels, ""))
	mux.Handle("POST /servers/{id}/playit", protect(tunnelsHandler.HandleEnableServerPlayit, ""))
	mux.Handle("DELETE /servers/{id}/playit", protect(tunnelsHandler.HandleDisableServerPlayit, ""))

	mux.Handle("GET /servers/{id}/schedules", protect(schedulesHandler.HandleListSchedules, ""))
	mux.Handle("POST /servers/{id}/schedules", protect(schedulesHandler.HandleCreateSchedule, ""))
	mux.Handle("PUT /servers/{id}/schedules/{scheduleId}", protect(schedulesHandler.HandleUpdateSchedule, ""))
	mux.Handle("DELETE /servers/{id}/schedules/{scheduleId}", protect(schedulesHandler.HandleDeleteSchedule, ""))
	mux.Handle("POST /servers/{id}/schedules/{scheduleId}/run", protect(schedulesHandler.HandleRunSchedule, ""))
	mux.Handle("GET /servers/{id}/schedules/{scheduleId}/runs", protect(schedulesHandler.HandleListScheduleRuns, ""))

	mux.Handle("GET /webhooks", protect(webhooksHandler.HandleListGlobalWebhooks, "admin"))
	mux.Handle("POST /webhooks", protect(webhooksHandler.HandleCreateGlobalWebhook, "admin"))
	mux.Handle("PUT /webhooks/{id}", protect(webhooksHandler.HandleUpdateGlobalWebhook, "admin"))
	mux.Handle("DELETE /webhooks/{id}", protect(webhooksHandler.HandleDeleteGlobalWebhook, "admin"))
	mux.Handle("POST /webhooks/{id}/test", protect(webhooksHandler.HandleTestGlobalWebhook, "admin"))
	mux.Handle("GET /webhooks/{id}/deliveries", protect(webhooksHandler.HandleListGlobalDeliveries, "admin"))

	mux.Handle("GET /servers/{id}/webhooks", protect(webhooksHandler.HandleListServerWebhooks, ""))
	mux.Handle("POST /servers/{id}/webhooks", protect(webhooksHandler.HandleCreateServerWebhook, ""))
	mux.Handle("PUT /servers/{id}/webhooks/{webhookId}", protect(webhooksHandler.HandleUpdateServerWebhook, ""))
	mux.Handle("DELETE /servers/{id}/webhooks/{webhookId}", protect(webhooksHandler.HandleDeleteServerWebhook, ""))
	mux.Handle("POST /servers/{id}/webhooks/{webhookId}/test", protect(webhooksHandler.HandleTestServerWebhook, ""))
	mux.Handle("GET /servers/{id}/webhooks/{webhookId}/deliveries", protect(webhooksHandler.HandleListServerDeliveries, ""))

	mux.Handle("GET /system/interfaces", protect(systemHandler.HandleGetNetworkInterfaces, "admin"))
	mux.Handle("GET /system/resources", protect(systemHandler.HandleGetSystemResources, "admin"))
	mux.Handle("POST /system/restart", protect(systemHandler.HandleRestartDaemon, "admin"))
	mux.Handle("GET /updates", protect(systemHandler.HandleCheckUpdates, "admin"))
	mux.Handle("GET /version", protect(systemHandler.HandleGetVersion, ""))

	mux.Handle("GET /ws/servers/{id}/console", protect(wsHandler.HandleWebSocket, ""))
	mux.Handle("GET /ws/progress/{id}", protect(wsHandler.HandleWebSocket, ""))

	mux.Handle("GET /users", protect(usersHandler.HandleListUsers, "admin"))
	mux.Handle("POST /users", protect(usersHandler.HandleCreateUser, "admin"))
	mux.Handle("PUT /users/permissions", protect(usersHandler.HandleUpdatePermissions, "admin"))
	mux.Handle("PUT /users/{id}/permissions", protect(usersHandler.HandleUpdatePermissions, "admin"))
	mux.Handle("GET /users/{id}/permissions", protect(usersHandler.HandleGetPermissions, "admin"))
	mux.Handle("DELETE /users/{id}", protect(usersHandler.HandleDeleteUser, "admin"))
	mux.Handle("PUT /users/{id}/password", protect(usersHandler.HandleUpdatePassword, ""))

	mux.Handle("POST /public-links", protect(linksHandler.HandleCreatePublicLink, ""))
	mux.Handle("GET /servers/{id}/public-link", protect(linksHandler.HandleGetPublicLink, ""))

	handler := api.recoveryMiddleware(api.requestLoggingMiddleware(api.corsMiddleware(mux)))

	return &http.Server{
		Addr:     listenAddr,
		Handler:  handler,
		ErrorLog: logging.StdLogger("http", slog.LevelWarn),
	}
}

type requestLogMetaKey struct{}

type requestLogMeta struct {
	user string
}

func setRequestLogUser(ctx context.Context, user string) {
	if meta, ok := ctx.Value(requestLogMetaKey{}).(*requestLogMeta); ok && meta != nil {
		meta.user = user
	}
}

type statusResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusResponseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusResponseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.status = http.StatusOK
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("response writer does not support hijacking")
	}
	return h.Hijack()
}

func (w *statusResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (api *Server) recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logging.Component("http").Error("HTTP handler panic",
					"method", r.Method,
					"path", logging.SanitizeRequestPath(r.URL),
					"panic", rec,
					"stack", string(debug.Stack()),
				)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (api *Server) requestLoggingMiddleware(next http.Handler) http.Handler {
	trustProxy := api.Config != nil && api.Config.API.TrustProxy
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		meta := &requestLogMeta{}
		sw := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), requestLogMetaKey{}, meta)))

		durationMs := time.Since(start).Milliseconds()
		status := sw.status
		path := logging.SanitizeRequestPath(r.URL)
		ip := audit.ClientIP(r, trustProxy)

		attrs := []any{
			"method", r.Method,
			"path", path,
			"status", status,
			"duration_ms", durationMs,
			"ip", ip,
		}
		if meta.user != "" {
			attrs = append(attrs, "user", meta.user)
		}

		httpLog := logging.Component("http")
		switch {
		case status >= 500:
			httpLog.Error("request failed", attrs...)
		case status >= 400:
			httpLog.Warn("request rejected", attrs...)
		case isMutatingOrAuthRequest(r):
			httpLog.Info("request", attrs...)
		default:
			httpLog.Debug("request", attrs...)
		}
	})
}

func isMutatingOrAuthRequest(r *http.Request) bool {
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return strings.HasPrefix(r.URL.Path, "/auth/") && r.URL.Path != "/auth/me" && r.URL.Path != "/auth/setup"
}

func wantsHTMLDocument(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

func (api *Server) Start(listenAddr string) error {
	httpServer := api.CreateHTTPServer(listenAddr)
	logging.Component("http").Info("API listening", "addr", listenAddr)
	return httpServer.ListenAndServe()
}

func (api *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && api.isAllowedOrigin(origin, r) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Range, Authorization, X-Requested-With")
		w.Header().Set("Access-Control-Allow-Credentials", "true")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (api *Server) isAllowedOrigin(origin string, r *http.Request) bool {
	originURL, err := url.Parse(origin)
	if err != nil || originURL.Scheme == "" || originURL.Hostname() == "" {
		return false
	}

	if isLocalhostOrigin(originURL.Hostname()) {
		return true
	}

	if api.Config != nil {
		for _, raw := range api.Config.API.AllowedOrigins {
			allowed := strings.TrimSpace(raw)
			if allowed != "" && origin == allowed {
				return true
			}
		}
	}

	requestHost := r.Host
	if host, _, err := net.SplitHostPort(r.Host); err == nil {
		requestHost = host
	}

	return strings.EqualFold(originURL.Hostname(), requestHost)
}

func isLocalhostOrigin(hostname string) bool {
	switch strings.ToLower(hostname) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}
