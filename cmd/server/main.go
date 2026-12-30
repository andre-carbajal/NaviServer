package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"naviserver/internal/api"
	"naviserver/internal/audit"
	"naviserver/internal/backup"
	"naviserver/internal/config"
	"naviserver/internal/domain"
	"naviserver/internal/logging"
	"naviserver/internal/runner"
	"naviserver/internal/scheduler"
	"naviserver/internal/server"
	"naviserver/internal/sftp"
	"naviserver/internal/singleinstance"
	"naviserver/internal/storage"
	"naviserver/internal/tunnel"
	"naviserver/internal/updater"
	"naviserver/internal/upload"
	"naviserver/internal/webhooks"
	"naviserver/internal/ws"
)

var (
	headless    bool
	healthcheck bool
)

func main() {
	flag.BoolVar(&headless, "headless", false, "Run in headless mode (no GUI)")
	flag.BoolVar(&healthcheck, "healthcheck", false, "Check local daemon /health endpoint and exit 0 or 1")
	flag.Parse()

	if healthcheck {
		if err := runHealthcheck(); err != nil {
			fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	logging.Init()
	daemonLog := logging.Component("daemon")

	configDir, err := resolveConfigDir()
	if err != nil {
		daemonLog.Error("failed to resolve config directory", "error", err)
		os.Exit(1)
	}
	instanceLock, err := singleinstance.Acquire(configDir)
	if err != nil {
		if errors.Is(err, singleinstance.ErrAlreadyRunning) {
			daemonLog.Warn("NaviServer is already running")
			if !headless {
				openBrowser(fmt.Sprintf("http://localhost:%d", resolveConfiguredPort()))
				return
			}
			os.Exit(1)
		}
		daemonLog.Error("failed to acquire instance lock", "error", err)
		os.Exit(1)
	}
	defer func() { _ = instanceLock.Release() }()

	if headless {
		runHeadless()
	} else {
		runDesktop()
	}
}

func runHeadless() {
	daemonLog := logging.Component("daemon")
	daemonLog.Info("starting in headless mode")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	serviceDone := make(chan struct{})
	go func() {
		defer close(serviceDone)
		startDaemonService(ctx, cancel)
	}()

	select {
	case sig := <-sigs:
		daemonLog.Info("shutdown signal received", "signal", sig.String())
		cancel()
		<-serviceDone
	case <-serviceDone:
	}
	signal.Stop(sigs)
}

func startDaemonService(ctx context.Context, onRestart func()) {
	daemonLog := logging.Component("daemon")

	configDir, err := resolveConfigDir()
	if err != nil {
		daemonLog.Error("failed to resolve config directory", "error", err)
		return
	}

	cfg, err := config.LoadConfig(configDir)
	if err != nil {
		daemonLog.Error("failed to load config", "dir", configDir, "error", err)
		return
	}

	for _, path := range []string{cfg.ServersPath, cfg.BackupsPath, cfg.RuntimesPath} {
		if err := os.MkdirAll(path, 0755); err != nil {
			daemonLog.Warn("failed to ensure directory", "path", path, "error", err)
		}
	}

	store, err := storage.NewGormStore(cfg.DatabasePath)
	if err != nil {
		daemonLog.Error("failed to initialize database", "path", cfg.DatabasePath, "error", err)
		return
	}
	store.SetSecretKey(cfg.JWTSecret)
	defer func() {
		if err := store.Close(); err != nil {
			daemonLog.Warn("database close error", "error", err)
		}
	}()

	srvMgr := server.NewManager(cfg.ServersPath, store)
	bufferSize := config.DefaultLogBufferSize
	if val, err := store.GetSetting("log_buffer_size"); err == nil {
		if n, err := strconv.Atoi(val); err == nil && n >= 0 {
			bufferSize = n
		}
	}
	hubManager := ws.NewHubManager(bufferSize)
	supervisor := runner.NewSupervisor(store, hubManager, cfg.ServersPath)
	backupManager := backup.NewManager(cfg.ServersPath, cfg.BackupsPath, store)
	srvMgr.RuntimesPath = cfg.RuntimesPath
	supervisor.RuntimesPath = cfg.RuntimesPath
	pluginManager, err := configurePlugins(ctx, configDir, srvMgr, supervisor, backupManager, store)
	if err != nil {
		daemonLog.Error("plugin platform initialization failed", "error", err)
		return
	}
	defer func() {
		for _, record := range pluginManager.List() {
			if host, err := pluginManager.Get(record.Manifest.ID); err == nil {
				if closeErr := host.Close(); closeErr != nil {
					daemonLog.Warn("plugin shutdown error", "plugin", record.Manifest.ID, "error", closeErr)
				}
			}
		}
	}()

	uploadManager, err := upload.NewManager(srvMgr, backupManager, hubManager)
	if err != nil {
		daemonLog.Error("failed to initialize upload manager", "error", err)
		return
	}
	defer func() {
		if err := uploadManager.Close(); err != nil {
			daemonLog.Warn("upload temp cleanup error", "error", err)
		}
	}()

	if err := backupManager.SyncBackups(); err != nil {
		daemonLog.Warn("backup sync failed", "error", err)
	}

	if err := supervisor.ResetRunningStates(); err != nil {
		daemonLog.Warn("failed to reset running server states", "error", err)
	}

	backupManager.StartAutoBackupScheduler(ctx)

	webhookDispatcher := webhooks.NewDispatcher(store)
	webhookDispatcher.Start(ctx)
	backupManager.OnEvent = webhookDispatcher.Emit

	sched := scheduler.NewScheduler(store, supervisor, backupManager)
	sched.OnEvent = webhookDispatcher.Emit
	sched.Start(ctx)

	auditLogger := audit.NewLogger(store, cfg.API.TrustProxy)
	sftpServer, err := sftp.NewServer(store, cfg.ServersPath, configDir, auditLogger)
	if err != nil {
		daemonLog.Warn("failed to initialize SFTP server", "error", err)
	} else if err := sftpServer.StartIfEnabled(); err != nil {
		daemonLog.Warn("failed to start SFTP server", "error", err)
	}

	tunnelManager := tunnel.NewManager(store, cfg.API.Port)
	tunnelManager.SetDataDir(configDir)
	tunnelManager.SetServersPath(cfg.ServersPath)
	tunnelManager.SetPluginHook(&pluginTunnelHook{platform: pluginManager, supervisor: supervisor})
	tunnelManager.StartAutoStart(ctx)

	supervisor.BeforeStart = func(srv *domain.Server) {
		tunnelManager.SyncServerForActiveTunnel(srv)
	}
	supervisor.OnEvent = func(event, serverID string, data map[string]any) {
		webhookDispatcher.Emit(event, serverID, data)
		tunnelManager.HandleServerEvent(event, serverID)
	}

	apiServer := api.NewAPIServer(
		srvMgr,
		supervisor,
		store,
		hubManager,
		backupManager,
		uploadManager,
		cfg,
	)
	apiServer.Scheduler = sched
	apiServer.Webhooks = webhookDispatcher
	apiServer.SFTPServer = sftpServer
	apiServer.TunnelManager = tunnelManager
	apiServer.OnRestart = onRestart
	listenAddr := net.JoinHostPort(cfg.API.Host, strconv.Itoa(cfg.API.Port))

	httpServer := apiServer.CreateHTTPServer(listenAddr)

	mode := "desktop"
	if headless {
		mode = "headless"
	}
	var loadedPlugins []string
	for _, record := range pluginManager.List() {
		loadedPlugins = append(loadedPlugins, fmt.Sprintf("%s@%s", record.Manifest.ID, record.Manifest.Version))
	}
	sftpStatus := "disabled"
	if sftpServer != nil {
		if st := sftpServer.Status(); st.Running {
			sftpStatus = fmt.Sprintf("enabled (%s)", sftpServer.Addr())
		}
	}
	autoTunnels := 0
	if views, err := tunnelManager.ListViews(); err == nil {
		for _, v := range views {
			if v.AutoStart && (v.Status == domain.TunnelStatusRunning || v.Status == domain.TunnelStatusStarting) {
				autoTunnels++
			}
		}
	}
	logging.StartupBanner(logging.BannerInfo{
		Version:            updater.CurrentVersion,
		Mode:               mode,
		Dev:                config.IsDev(),
		ListenURL:          fmt.Sprintf("http://localhost:%d", cfg.API.Port),
		BindAddr:           listenAddr,
		ConfigDir:          configDir,
		DatabasePath:       cfg.DatabasePath,
		Plugins:            loadedPlugins,
		SFTPStatus:         sftpStatus,
		AutoStartedTunnels: autoTunnels,
	})

	go func() {
		daemonLog.Info("HTTP API listening", "addr", listenAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			daemonLog.Error("HTTP server error", "error", err)
		}
	}()

	<-ctx.Done()

	daemonLog.Info("shutting down daemon")

	// ctx is already canceled here; detach cancellation so the HTTP server gets
	// the full graceful-shutdown timeout while retaining context values.
	shutdownCtx, shutdownCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer shutdownCancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		daemonLog.Warn("HTTP shutdown error", "error", err)
	}
	if sftpServer != nil {
		if err := sftpServer.Stop(); err != nil {
			daemonLog.Warn("SFTP shutdown error", "error", err)
		}
	}
	if err := tunnelManager.Shutdown(shutdownCtx); err != nil {
		daemonLog.Warn("tunnel manager shutdown error", "error", err)
	}
	if err := sched.Shutdown(shutdownCtx); err != nil {
		daemonLog.Warn("scheduler shutdown error", "error", err)
	}
	if err := supervisor.Shutdown(context.Background()); err != nil {
		daemonLog.Warn("server supervisor shutdown error", "error", err)
	}
	if err := webhookDispatcher.Shutdown(shutdownCtx); err != nil {
		daemonLog.Warn("webhook dispatcher shutdown error", "error", err)
	}

	daemonLog.Info("daemon stopped cleanly")
}

func resolveConfigDir() (string, error) {
	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	appName := "naviserver"
	if config.IsDev() {
		appName = "naviserver-dev"
	}

	return filepath.Join(userConfigDir, appName), nil
}

func resolveConfiguredPort() int {
	if rawPort := strings.TrimSpace(os.Getenv("NAVISERVER_PORT")); rawPort != "" {
		if port, err := strconv.Atoi(rawPort); err == nil && port > 0 && port <= 65535 {
			return port
		}
	}

	configDir, err := resolveConfigDir()
	if err == nil {
		if raw, readErr := os.ReadFile(filepath.Join(configDir, "config.json")); readErr == nil {
			var parsed struct {
				API struct {
					Port int `json:"port"`
				} `json:"api"`
			}
			if json.Unmarshal(raw, &parsed) == nil && parsed.API.Port > 0 && parsed.API.Port <= 65535 {
				return parsed.API.Port
			}
		}
	}

	return config.GetPort()
}

func runHealthcheck() error {
	port := resolveConfiguredPort()
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/health", port))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status code %d", resp.StatusCode)
	}
	return nil
}
