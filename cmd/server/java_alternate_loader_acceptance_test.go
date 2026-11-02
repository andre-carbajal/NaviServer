package main

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	java "naviserver/internal/gameplugins/java"
	"naviserver/internal/loader"
	serverapi "naviserver/internal/server"
)

const javaAlternateLoaderAcceptanceOptIn = "owner-approved-loopback-loaders"

// TestJavaAlternateLoaderRuntimeAcceptance exercises production installation,
// supervision and stop paths for loaders beyond Vanilla/Paper. It is opt-in
// because each run downloads and executes official loader/game artifacts.
func TestJavaAlternateLoaderRuntimeAcceptance(t *testing.T) {
	if os.Getenv("NAVI_JAVA_ALTERNATE_LOADER_ACCEPTANCE") != javaAlternateLoaderAcceptanceOptIn {
		t.Skip("set NAVI_JAVA_ALTERNATE_LOADER_ACCEPTANCE only for explicitly authorized temporary loader tests")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Fatalf("Java alternate-loader acceptance is bounded to Linux/amd64, got %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	javaBin := requiredJavaAcceptanceEnv(t, "NAVI_JAVA_BIN")
	if output, err := exec.Command(javaBin, "-version").CombinedOutput(); err != nil || !strings.Contains(string(output), `version "25.`) {
		t.Fatalf("NAVI_JAVA_BIN must identify the approved Java 25 runtime: err=%v output=%q", err, output)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	builtin := filepath.Join(filepath.Dir(executable), "plugins", java.ID)
	if _, err = os.Stat(builtin); err == nil {
		t.Skip("do not modify an existing executable-adjacent Java package")
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err = os.MkdirAll(builtin, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(builtin) })
	build := exec.Command("go", "build", "-o", filepath.Join(builtin, java.Manifest().EntryPoint), "../plugins/minecraft-java")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build default Java adapter: %v %s", err, output)
	}
	writeBuiltinIconAssets(t, java.ID, builtin)

	for _, loaderID := range []string{"fabric", "forge", "neoforge"} {
		t.Run(loaderID, func(t *testing.T) {
			metadataCtx, metadataCancel := context.WithTimeout(context.Background(), 30*time.Second)
			metadata, err := loader.GetLoaderMetadata(loaderID, loader.LoaderOptions{Context: metadataCtx})
			metadataCancel()
			if err != nil {
				t.Fatalf("query current %s provider metadata: %v", loaderID, err)
			}
			if metadata.LatestVersion == "" {
				t.Fatalf("%s provider returned no supported Minecraft version: %+v", loaderID, metadata)
			}
			loaderVersion := ""
			if len(metadata.LoaderVersions) > 0 {
				loaderVersion = metadata.LoaderVersions[0]
			}

			root, manager, supervisor, backups, store := startupFixture(t)
			runtimes := filepath.Join(root, "runtimes")
			javaPath := filepath.Join(runtimes, "java-25", "bin", "java")
			if err = os.MkdirAll(filepath.Dir(javaPath), 0700); err != nil {
				t.Fatal(err)
			}
			if err = os.Symlink(javaBin, javaPath); err != nil {
				t.Fatalf("link only the supplied Java runtime into temporary runtime storage: %v", err)
			}
			supervisor.RuntimesPath = runtimes
			manager.RuntimesPath = runtimes

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			platform, err := configurePlugins(ctx, root, manager, supervisor, backups, store)
			if err != nil {
				t.Fatal(err)
			}
			serverID := ""
			t.Cleanup(func() {
				if serverID != "" && supervisor.IsRunning(serverID) {
					_ = supervisor.StopServer(serverID)
					if !javaAcceptanceWaitStopped(supervisor, serverID, 45*time.Second) {
						_ = supervisor.KillServer(serverID)
					}
				}
				shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer shutdownCancel()
				_ = supervisor.Shutdown(shutdownCtx)
				closeStartupPlatform(platform)
			})

			port := javaAcceptancePort(t)
			config := map[string]any{
				"loader": loaderID, "version": metadata.LatestVersion, "port": port,
				"ram": 2048, "javaVersion": 25,
			}
			if loaderVersion != "" {
				config["loaderVersion"] = loaderVersion
			}
			consent := sdk.ConsentReceipt{
				ID: "minecraft-eula", Version: "current", UserID: "owner-approved-loader-acceptance",
				AcceptedAt: time.Now().UTC().Format(time.RFC3339),
			}
			provisionCtx, provisionCancel := context.WithTimeout(context.Background(), 15*time.Minute)
			installed, err := manager.Provision(provisionCtx, serverapi.ProvisionRequest{
				Name: loaderID + " temporary acceptance", PluginID: java.ID, TypeID: java.ID,
				Version: metadata.LatestVersion, Configuration: config, Consent: []sdk.ConsentReceipt{consent},
			})
			provisionCancel()
			if err != nil {
				t.Fatalf("install %s Minecraft %s loader %s through the production plugin/core path: %v", loaderID, metadata.LatestVersion, loaderVersion, err)
			}
			serverID = installed.ID
			if installed.PluginID != java.ID || installed.Loader != loaderID || installed.Version != metadata.LatestVersion || installed.Port != port {
				t.Fatalf("unexpected %s server association: %+v", loaderID, installed)
			}
			serverDir := filepath.Join(supervisor.ServersPath, installed.FolderName)
			javaHost, err := platform.Get(java.ID)
			if err != nil {
				t.Fatal(err)
			}
			addonContext := sdk.ServerContext{Status: "STOPPED", ServerID: installed.ID, TypeID: java.ID, Directory: serverDir, RuntimesPath: runtimes, Version: metadata.LatestVersion, Loader: loaderID, JavaVersion: 25, RAM: 2048, Port: port, Configuration: config}
			fixtureAddon := "naviserver-acceptance-marker.jar"
			if loaderID == "fabric" {
				fixtureAddon = "naviserver-acceptance-fixture.jar"
				writeFabricMetadataOnlyAddon(t, serverDir, fixtureAddon)
			} else {
				exerciseJavaAddonFileLifecycle(t, javaHost, addonContext, fixtureAddon, true)
			}
			if err = manager.AcceptJavaEULA(serverID, consent.UserID); err != nil {
				t.Fatalf("record already-approved Minecraft EULA for disposable %s server: %v", loaderID, err)
			}
			properties := fmt.Sprintf("server-ip=127.0.0.1\nserver-port=%d\nlevel-name=world\nmax-players=1\nonline-mode=false\nwhite-list=false\ndifficulty=peaceful\n", port)
			if err = os.WriteFile(filepath.Join(serverDir, "server.properties"), []byte(properties), 0600); err != nil {
				t.Fatal(err)
			}
			if err = supervisor.StartServer(serverID); err != nil {
				t.Fatalf("start %s server: %v", loaderID, err)
			}
			javaAcceptanceWaitReady(t, store, supervisor, serverID, port, 5*time.Minute)
			javaAcceptanceWaitLog(t, serverDir, "Done (", 5*time.Minute)
			if loaderID == "fabric" {
				javaAcceptanceWaitLog(t, serverDir, "naviserver_acceptance_fixture", 5*time.Minute)
			}
			assertPaperLoopbackListener(t, port)
			assertJavaAcceptanceMetrics(t, platform, supervisor, store, serverID)
			if err = supervisor.SendCommand(serverID, "say NAVISERVER_"+strings.ToUpper(loaderID)+"_ACCEPTANCE"); err != nil {
				t.Fatalf("send %s core console command: %v", loaderID, err)
			}
			javaAcceptanceWaitLog(t, serverDir, "NAVISERVER_"+strings.ToUpper(loaderID)+"_ACCEPTANCE", 15*time.Second)
			if err = supervisor.StopServer(serverID); err != nil {
				t.Fatalf("stop %s server: %v", loaderID, err)
			}
			if !javaAcceptanceWaitStopped(supervisor, serverID, 45*time.Second) {
				t.Fatalf("graceful %s stop did not reap the game process", loaderID)
			}
			if _, err = os.Stat(filepath.Join(serverDir, "world", "level.dat")); err != nil {
				t.Fatalf("%s did not save its temporary world on stop: %v", loaderID, err)
			}
			if loaderID == "fabric" {
				exerciseJavaAddonFileLifecycle(t, javaHost, addonContext, fixtureAddon, false)
			}
			assertPaperListenerClosed(t, port)
			t.Logf("Java alternate-loader acceptance passed: %s Minecraft %s loader %s, Java 25, loopback TCP %d, production install/start/status/console/stop/world save; no third-party mods were installed", loaderID, metadata.LatestVersion, loaderVersion, port)
		})
	}
}

type javaAcceptanceOperationCaller interface {
	Call(context.Context, string, any, any) error
}

func exerciseJavaAddonFileLifecycle(t *testing.T, host javaAcceptanceOperationCaller, serverContext sdk.ServerContext, fixtureAddon string, createMarker bool) {
	t.Helper()
	addonDir := filepath.Join(serverContext.Directory, "mods")
	if serverContext.Loader == "paper" {
		addonDir = filepath.Join(serverContext.Directory, "plugins")
	}
	if err := os.MkdirAll(addonDir, 0700); err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join(addonDir, fixtureAddon)
	if createMarker {
		if err := os.WriteFile(fixturePath, []byte("inert acceptance marker; not a mod or plugin"), 0600); err != nil {
			t.Fatal(err)
		}
	} else if info, err := os.Stat(fixturePath); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("expected stopped test add-on file %s: %v", fixturePath, err)
	}
	addonRequest := struct {
		sdk.ServerContext
		AddonID  string `json:"addonId"`
		Disabled bool   `json:"disabled"`
	}{ServerContext: serverContext, AddonID: fixtureAddon, Disabled: true}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	err := host.Call(ctx, "addons.disable", addonRequest, nil)
	cancel()
	if err != nil {
		t.Fatalf("disable inert add-on through the real Java plugin host: %v", err)
	}
	disabledPath := fixturePath + ".disabled"
	if _, err = os.Stat(disabledPath); err != nil {
		t.Fatalf("disabled add-on file missing: %v", err)
	}
	addonRequest.AddonID = fixtureAddon + ".disabled"
	ctx, cancel = context.WithTimeout(context.Background(), 15*time.Second)
	err = host.Call(ctx, "addons.delete", addonRequest, nil)
	cancel()
	if err != nil {
		t.Fatalf("delete inert add-on through the real Java plugin host: %v", err)
	}
	if _, err = os.Stat(disabledPath); !os.IsNotExist(err) {
		t.Fatalf("disabled add-on file remains after delete: %v", err)
	}
	t.Logf("Java plugin-host add-on disable/delete passed for %s temporary fixture", serverContext.Loader)
}

func writeFabricMetadataOnlyAddon(t *testing.T, serverDir, fileName string) {
	t.Helper()
	modsDir := filepath.Join(serverDir, "mods")
	if err := os.MkdirAll(modsDir, 0700); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(modsDir, fileName), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	metadata, err := archive.Create("fabric.mod.json")
	if err != nil {
		_ = archive.Close()
		_ = file.Close()
		t.Fatal(err)
	}
	_, err = metadata.Write([]byte(`{"schemaVersion":1,"id":"naviserver_acceptance_fixture","version":"1.0.0","name":"NaviServer Acceptance Fixture","environment":"server","depends":{"fabricloader":">=0.14.0","minecraft":"*"}}`))
	if err != nil {
		_ = archive.Close()
		_ = file.Close()
		t.Fatal(err)
	}
	if err = archive.Close(); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
}
