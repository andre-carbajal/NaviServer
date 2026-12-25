package main

import (
	"context"
	// Required by the go:embed directives for the tray icons below.
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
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

	"naviserver/internal/addons"
	"naviserver/internal/api"
	"naviserver/internal/audit"
	"naviserver/internal/backup"
	"naviserver/internal/config"
	"naviserver/internal/jvm"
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

	configDir, err := resolveConfigDir()
	if err != nil {
		log.Fatalf("Error getting config dir: %v", err)
	}
	instanceLock, err := singleinstance.Acquire(configDir)
	if err != nil {
		if errors.Is(err, singleinstance.ErrAlreadyRunning) {
			log.Println("NaviServer is already running.")
			if !headless {
				_ = browser.OpenURL(fmt.Sprintf("http://localhost:%d", resolveConfiguredPort()))
				return
			}
			os.Exit(1)
		}
		log.Fatalf("Error acquiring instance lock: %v", err)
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
		log.Printf("Error getting executable: %v", err)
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
				log.Println("Reiniciando servicio...")

				cancel()
				wg.Wait()

				startService()
				log.Println("Servicio reiniciado.")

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
	log.Println("Application exited.")
}

func runHeadless() {
	log.Println("Running in headless mode...")

	ctx, cancel := context.WithCancel(context.Background())

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)

	serviceDone := make(chan struct{})
	go func() {
		defer close(serviceDone)
		startDaemonService(ctx)
	}()

	<-sigs
	log.Println("Signal received, shutting down...")
	cancel()
	<-serviceDone
	signal.Stop(sigs)
}

func startDaemonService(ctx context.Context) {
	fmt.Println("Starting NaviServer Daemon...")

	configDir, err := resolveConfigDir()
	if err != nil {
		log.Printf("Error getting config dir: %v", err)
		return
	}

	cfg, err := config.LoadConfig(configDir)
	if err != nil {
		log.Printf("Error loading config: %v", err)
		return
	}

	for _, path := range []string{cfg.ServersPath, cfg.BackupsPath, cfg.RuntimesPath} {
		_ = os.MkdirAll(path, 0755)
	}

	store, err := storage.NewGormStore(cfg.DatabasePath)
	if err != nil {
		log.Printf("Fatal DB Error: %v", err)
		return
	}
	store.SetSecretKey(cfg.JWTSecret)
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("Database close error: %v", err)
		}
	}()

	jvmMgr := jvm.NewManager(cfg.RuntimesPath)
	srvMgr := server.NewManager(cfg.ServersPath, store, jvmMgr)
	bufferSize := config.DefaultLogBufferSize
	if val, err := store.GetSetting("log_buffer_size"); err == nil {
		if n, err := strconv.Atoi(val); err == nil && n >= 0 {
			bufferSize = n
		}
	}
	hubManager := ws.NewHubManager(bufferSize)
	supervisor := runner.NewSupervisor(store, jvmMgr, hubManager, cfg.ServersPath)
	backupManager := backup.NewManager(cfg.ServersPath, cfg.BackupsPath, store)
	srvMgr.RuntimesPath = cfg.RuntimesPath
	supervisor.RuntimesPath = cfg.RuntimesPath
	pluginManager, err := configurePlugins(ctx, configDir, srvMgr, supervisor, backupManager, store)
	if err != nil {
		log.Printf("Plugin platform initialization failed: %v", err)
		return
	}
	defer func() {
		for _, record := range pluginManager.List() {
			if host, err := pluginManager.Get(record.Manifest.ID); err == nil {
				_ = host.Close()
			}
		}
	}()

	addonsManager := addons.NewManager(srvMgr)
	uploadManager, err := upload.NewManager(srvMgr, backupManager, hubManager)
	if err != nil {
		log.Printf("Fatal upload manager error: %v", err)
		return
	}
	defer func() {
		if err := uploadManager.Close(); err != nil {
			log.Printf("Upload temp cleanup error: %v", err)
		}
	}()

	if err := backupManager.SyncBackups(); err != nil {
		log.Printf("Warning syncing backups: %v", err)
	}

	if err := supervisor.ResetRunningStates(); err != nil {
		log.Printf("Warning resetting states: %v", err)
	}

	backupManager.StartAutoBackupScheduler(ctx)

	webhookDispatcher := webhooks.NewDispatcher(store)
	webhookDispatcher.Start(ctx)
	supervisor.OnEvent = webhookDispatcher.Emit
	backupManager.OnEvent = webhookDispatcher.Emit

	sched := scheduler.NewScheduler(store, supervisor, backupManager)
	sched.OnEvent = webhookDispatcher.Emit
	sched.Start(ctx)

	auditLogger := audit.NewLogger(store, cfg.API.TrustProxy)
	sftpServer, err := sftp.NewServer(store, cfg.ServersPath, configDir, auditLogger)
	if err != nil {
		log.Printf("Warning initializing SFTP server: %v", err)
	} else if err := sftpServer.StartIfEnabled(); err != nil {
		log.Printf("Warning starting SFTP server: %v", err)
	}

	tunnelManager := tunnel.NewManager(store, cfg.API.Port)
	tunnelManager.SetDataDir(configDir)
	tunnelManager.StartAutoStart(ctx)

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
		addonsManager,
		uploadManager,
		cfg,
	)
	apiServer.Scheduler = sched
	apiServer.Webhooks = webhookDispatcher
	apiServer.SFTPServer = sftpServer
	apiServer.TunnelManager = tunnelManager
	listenAddr := net.JoinHostPort(cfg.API.Host, strconv.Itoa(cfg.API.Port))

	httpServer := apiServer.CreateHTTPServer(listenAddr)

	go func() {
		log.Printf("API Listening on %s", listenAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP Server Error: %v", err)
		}
	}()

	<-ctx.Done()

	log.Println("Shutting down HTTP server...")

	// ctx is already canceled here; detach cancellation so the HTTP server gets
	// the full graceful-shutdown timeout while retaining context values.
	shutdownCtx, shutdownCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer shutdownCancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP Shutdown error: %v", err)
	}
	if sftpServer != nil {
		if err := sftpServer.Stop(); err != nil {
			log.Printf("SFTP Shutdown error: %v", err)
		}
	}
	if err := tunnelManager.Shutdown(shutdownCtx); err != nil {
		log.Printf("Tunnel manager shutdown error: %v", err)
	}
	if err := sched.Shutdown(shutdownCtx); err != nil {
		log.Printf("Scheduler shutdown error: %v", err)
	}
	if err := supervisor.Shutdown(context.Background()); err != nil {
		log.Printf("Server shutdown error: %v", err)
	}
	if err := webhookDispatcher.Shutdown(shutdownCtx); err != nil {
		log.Printf("Webhook dispatcher shutdown error: %v", err)
	}

	log.Println("Daemon stopped cleanly.")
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
