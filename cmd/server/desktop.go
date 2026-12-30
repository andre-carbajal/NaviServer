//go:build !headless

package main

import (
	"context"
	// Required by the go:embed directives for the tray icons below.
	_ "embed"
	"fmt"
	"os"
	"runtime"
	"sync"

	"naviserver/internal/logging"
	"naviserver/internal/updater"

	"github.com/emersion/go-autostart"
	"github.com/getlantern/systray"
	"github.com/pkg/browser"
)

//go:embed icon.png
var iconPngData []byte

//go:embed icon.ico
var iconIcoData []byte

func openBrowser(url string) {
	_ = browser.OpenURL(url)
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
			startDaemonService(serviceCtx, func() {
				select {
				case mRestart.ClickedCh <- struct{}{}:
				default:
				}
			})
		})
		mStatus.SetTitle("Status: Running")
	}

	startService()

	go func() {
		for {
			select {
			case <-mOpenUI.ClickedCh:
				port := resolveConfiguredPort()
				openBrowser(fmt.Sprintf("http://localhost:%d", port))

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
					openBrowser(info.ReleaseURL)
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
