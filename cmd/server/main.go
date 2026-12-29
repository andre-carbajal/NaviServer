package main

import (
	"context"
	// Required by the go:embed directives for the tray icons below.
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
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

	"github.com/emersion/go-autostart"
	"github.com/getlantern/systray"
	"github.com/pkg/browser"
)

//go:embed icon.png
var iconPngData []byte

//go:embed icon.ico
var iconIcoData []byte

var headless bool

func main() {
	flag.BoolVar(&headless, "headless", false, "Run in headless mode (no GUI)")
	flag.Parse()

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
				_ = browser.OpenURL(fmt.Sprintf("http://localhost:%d", resolveConfiguredPort()))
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

func runDesktop() {
	systray.Run(onReady, onExit)
}

func onReady() {
	systray.SetTooltip("NaviServer Daemon")
	if runtime.GOOS == "windows" {
		systray.SetIcon(iconIcoData)
	} else {
		systray.SetIcon(iconPngData)
	}

	mStatus := systray.AddMenuItem("Status: Running", "Current status")
	mStatus.Disable()
	systray.AddSeparator()
	mOpenUI := systray.AddMenuItem("Open Web UI", "Open dashboard")
	mRestart := systray.AddMenuItem("Restart Daemon", "Reload configuration and restart server")
	mStartLogin := systray.AddMenuItemCheckbox("Start at Login", "Run on startup", false)
	systray.AddSeparator()

	mVersion := systray.AddMenuItem(fmt.Sprintf("Version: %s", updater.CurrentVersion), "Current version")
	mVersion.Disable()

	go func() {
		info, err := updater.CheckForUpdates()
		if err == nil && info.UpdateAvailable {
			mVersion.SetTitle(fmt.Sprintf("Update Available: %s ⚠️", info.LatestVersion))
			mVersion.SetTooltip("Click to open release page")
			mVersion.Enable()
		}
	}()

	systray.AddSeparator()
	mQuit := systray.AddMenuItem("Exit", "Quit application")

	executable, err := os.Executable()
	var appAutoStart *autostart.App
	if err == nil {
		appAutoStart = &autostart.App{
			Name:        "NaviServer",
			DisplayName: "NaviServer Daemon",
			Exec:        []string{executable},
		}
		if appAutoStart.IsEnabled() {
			mStartLogin.Check()
		}
	} else {
		logging.Component("daemon").Warn("failed to resolve executable path", "error", err)
		mStartLogin.Disable()
	}

	var cancel context.CancelFunc
	var wg sync.WaitGroup

	startService := func() {
		serviceCtx, serviceCancel := context.WithCancel(context.Background())
		cancel = serviceCancel
		wg.Go(func() {
			defer serviceCancel()
			startDaemonService(serviceCtx)
		})
		mStatus.SetTitle("Status: Running")
	}

	startService()

	go func() {
		for {
			select {
			case <-mOpenUI.ClickedCh:
				port := resolveConfiguredPort()
				_ = browser.OpenURL(fmt.Sprintf("http://localhost:%d", port))

			case <-mRestart.ClickedCh:
				mStatus.SetTitle("Status: Restarting...")
				logging.Component("daemon").Info("restarting daemon service")

				cancel()
				wg.Wait()

				startService()
				logging.Component("daemon").Info("daemon service restarted")

			case <-mStartLogin.ClickedCh:
				if appAutoStart == nil {
					continue
				}
				if mStartLogin.Checked() {
					if err := appAutoStart.Disable(); err == nil {
						mStartLogin.Uncheck()
					}
				} else {
					if err := appAutoStart.Enable(); err == nil {
						mStartLogin.Check()
					}
				}

			case <-mVersion.ClickedCh:
				info, err := updater.CheckForUpdates()
				if err == nil && info.UpdateAvailable {
					_ = browser.OpenURL(info.ReleaseURL)
				}

			case <-mQuit.ClickedCh:
				mStatus.SetTitle("Status: Stopping...")
				cancel()
				wg.Wait()
				systray.Quit()
				return
			}
		}
	}()
}

func onExit() {
	logging.Component("daemon").Info("application exited")
}

func runHeadless() {
	daemonLog := logging.Component("daemon")
	daemonLog.Info("starting in headless mode")

	ctx, cancel := context.WithCancel(context.Background())

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	serviceDone := make(chan struct{})
	go func() {
		defer close(serviceDone)
		startDaemonService(ctx)
	}()

	sig := <-sigs
	daemonLog.Info("shutdown signal received", "signal", sig.String())
	cancel()
	<-serviceDone
	signal.Stop(sigs)
}

func startDaemonService(ctx context.Context) {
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
	configDir, err := resolveConfigDir()
	if err != nil {
		return config.GetPort()
	}

	cfg, err := config.LoadConfig(configDir)
	if err != nil {
		return config.GetPort()
	}

	if cfg.API.Port > 0 {
		return cfg.API.Port
	}

	return config.GetPort()
}
