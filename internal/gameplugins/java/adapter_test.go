package java

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"github.com/andre-carbajal/go-mcstatus"
	"io"
	"naviserver/internal/addons"
	"naviserver/internal/domain"
	"naviserver/internal/loader"
	"naviserver/internal/server"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func invoke(t *testing.T, m string, c sdk.ServerContext) (any, error) {
	t.Helper()
	b, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	return Handle(context.Background(), m, b)
}
func TestExecutionRequiresActualEULA(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.jar"), []byte("fixture"), 0600)
	c := sdk.ServerContext{Directory: dir, Version: "1.21.1"}
	for _, content := range []string{"", "# eula=true\neula=false\n", "eula=true\neula=false\n"} {
		os.WriteFile(filepath.Join(dir, "eula.txt"), []byte(content), 0600)
		if _, e := invoke(t, "execution.plan", c); e == nil {
			t.Fatal("accepted EULA not present")
		}
	}
}
func TestDownloadRequiresReceipt(t *testing.T) {
	fixture := &stagedLoader{}
	restore := loader.RegisterLoaderForTest("vanilla", func() loader.ServerLoader { return fixture })
	defer restore()
	dir := t.TempDir()
	if _, err := invoke(t, "provision.install", sdk.ServerContext{Directory: dir, Version: "1.21.1"}); err == nil || !strings.Contains(err.Error(), "consent receipt required") {
		t.Fatalf("missing consent was not rejected before provisioning: %v", err)
	}
	if fixture.loads != 0 {
		t.Fatalf("missing consent reached loader: calls=%d", fixture.loads)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("missing consent changed install directory: entries=%v err=%v", entries, err)
	}
}

type stagedLoader struct {
	loads           int
	writeEULAFalse  bool
	makeEULAPathDir bool
}

func (l *stagedLoader) Load(_ loader.LoaderOptions, dir string, _ chan<- domain.ProgressEvent) (string, error) {
	l.loads++
	if err := os.WriteFile(filepath.Join(dir, "server.jar"), []byte("fixture"), 0o600); err != nil {
		return "", err
	}
	if l.makeEULAPathDir {
		return "", os.Mkdir(filepath.Join(dir, "eula.txt"), 0o700)
	}
	if l.writeEULAFalse {
		return "", os.WriteFile(filepath.Join(dir, "eula.txt"), []byte("eula=false\n"), 0o600)
	}
	return "", nil
}

func (*stagedLoader) GetSupportedVersions(loader.LoaderOptions) ([]string, error) {
	return []string{"1.21.5"}, nil
}

func (*stagedLoader) GetMetadata(loader.LoaderOptions) (*loader.LoaderMetadata, error) {
	return &loader.LoaderMetadata{LatestVersion: "1.21.5"}, nil
}

func fixtureJava(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell-based fake Java runtime")
	}
	runtimes := t.TempDir()
	javaPath := filepath.Join(runtimes, "java-21", "bin", "java")
	if err := os.MkdirAll(filepath.Dir(javaPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(javaPath, []byte("#!/bin/sh\nprintf 'openjdk version \\\"21.0.1\\\"\\n' >&2\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return runtimes
}

func TestProvisionInstallStagesAcceptedEULAAndPropagatesWriteFailure(t *testing.T) {
	for _, tc := range []struct {
		name      string
		loader    *stagedLoader
		wantError bool
	}{
		{name: "accepted creation receipt", loader: &stagedLoader{writeEULAFalse: true}},
		{name: "eula write failure", loader: &stagedLoader{makeEULAPathDir: true}, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runtimes := fixtureJava(t)
			restore := loader.RegisterLoaderForTest("vanilla", func() loader.ServerLoader { return tc.loader })
			defer restore()
			dir := filepath.Join(t.TempDir(), "server")
			_, err := invoke(t, "provision.install", sdk.ServerContext{
				Directory: dir, RuntimesPath: runtimes, Version: "1.21.5", JavaVersion: 21,
				Consent: []sdk.ConsentReceipt{{ID: "minecraft-eula", Version: "current", UserID: "fixture-user", AcceptedAt: "2026-11-02T00:00:00Z"}},
			})
			if tc.wantError {
				if err == nil || !strings.Contains(err.Error(), "eula.txt") {
					t.Fatalf("staging write failure was not returned: %v", err)
				}
				if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
					t.Fatalf("failed install published its stage: stat err=%v", statErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "eula.txt"))
			if err != nil || string(got) != "eula=true\n" {
				t.Fatalf("accepted creation consent did not reach staged EULA: %q err=%v", got, err)
			}
		})
	}
}

func TestProvisionUpdatePreservesAcceptedOrRevokedEULA(t *testing.T) {
	for _, eula := range []string{"eula=true\n", "eula=false\n"} {
		t.Run(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(eula), "eula="), "\n"), func(t *testing.T) {
			runtimes := fixtureJava(t)
			fixture := &stagedLoader{}
			restore := loader.RegisterLoaderForTest("vanilla", func() loader.ServerLoader { return fixture })
			defer restore()
			dir := filepath.Join(t.TempDir(), "server")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			for name, content := range map[string]string{"server.jar": "old", "eula.txt": eula} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := invoke(t, "provision.update", sdk.ServerContext{
				Directory: dir, RuntimesPath: runtimes, Version: "1.21.5", JavaVersion: 21,
				Consent: []sdk.ConsentReceipt{{ID: "minecraft-eula", Version: "current", UserID: "fixture-user", AcceptedAt: "2026-11-02T00:00:00Z"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "eula.txt"))
			if err != nil || string(got) != eula {
				t.Fatalf("update changed eula.txt: got=%q want=%q err=%v", got, eula, err)
			}
		})
	}
}
func TestImportPreservesFiles(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.jar"), []byte("fixture"), 0600)
	os.WriteFile(filepath.Join(dir, "eula.txt"), []byte("eula=false\n"), 0600)
	if _, e := invoke(t, "provision.import", sdk.ServerContext{Directory: dir, Loader: "vanilla"}); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "eula.txt"))
	if string(b) != "eula=false\n" {
		t.Fatal(string(b))
	}
}
func TestConfigurationValidation(t *testing.T) {
	for _, c := range []sdk.ServerContext{{Port: 70000}, {RAM: 100}, {Loader: "missing"}, {JavaVersion: 13}} {
		if _, e := invoke(t, "configuration.validate", c); e == nil {
			t.Fatal(c)
		}
	}
	v, e := invoke(t, "configuration.validate", sdk.ServerContext{})
	if e != nil {
		t.Fatal(e)
	}
	conf := v.(map[string]any)
	if conf["loader"] != "vanilla" || conf["port"] != 25565 {
		t.Fatal(conf)
	}
}
func TestHandshakeAndReconcile(t *testing.T) {
	manifest := Manifest()
	if err := sdk.ValidateManifest(manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Icon != "assets/minecraft-java.png" || manifest.Types[0].Icon != "" {
		t.Fatalf("unexpected Java icon metadata: %+v", manifest)
	}
	if property := manifest.PluginConfiguration.Properties["curseforgeKey"]; property.Type != "string" || !property.Secret {
		t.Fatalf("Java settings schema is missing secret CurseForge key: %#v", property)
	}
	v, e := Handle(context.Background(), "handshake", nil)
	if e != nil || v.(sdk.Manifest).ID != ID {
		t.Fatalf("%v %v", v, e)
	}
	if _, e = Handle(context.Background(), "reconcile", json.RawMessage(`{}`)); e != nil {
		t.Fatal(e)
	}
}

func TestConfigurationApplyPreservesUnknownProperties(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("# comment\nserver-port=25565\nunknown=value\n"), 0600)
	if _, e := invoke(t, "configuration.apply", sdk.ServerContext{Directory: dir, Port: 25566}); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(b), "unknown=value") || !strings.Contains(string(b), "server-port=25566") {
		t.Fatal(string(b))
	}
}
func TestAddonOperationsRespectStoppedState(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "plugins"), 0700)
	os.WriteFile(filepath.Join(dir, "plugins", "fixture.jar"), []byte("fixture"), 0600)
	p := map[string]any{"serverId": "fixture", "directory": dir, "loader": "paper", "status": "RUNNING", "addonId": "fixture"}
	b, _ := json.Marshal(p)
	if _, e := Handle(context.Background(), "addons.delete", b); e == nil {
		t.Fatal("running mutation allowed")
	}
	p["status"] = "STOPPED"
	p["disabled"] = true
	b, _ = json.Marshal(p)
	if _, e := Handle(context.Background(), "addons.disable", b); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(dir, "plugins", "fixture.jar.disabled")); e != nil {
		t.Fatal(e)
	}
	p["addonId"] = "fixture.jar.disabled"
	b, _ = json.Marshal(p)
	if _, e := Handle(context.Background(), "addons.delete", b); e != nil {
		t.Fatal(e)
	}
}
func TestEmptyAddonList(t *testing.T) {
	v, e := invoke(t, "addons.list", sdk.ServerContext{ServerID: "fixture", Directory: t.TempDir(), Loader: "fabric"})
	if e != nil {
		t.Fatal(e)
	}
	if len(v.(*addons.ListResponse).Items) != 0 {
		t.Fatal(v)
	}
}

func TestExecutionPlanMapsAllJavaLoaders(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell-based fake Java runtime")
	}
	runtimes := t.TempDir()
	javaPath := filepath.Join(runtimes, "java-21", "bin", "java")
	if err := os.MkdirAll(filepath.Dir(javaPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(javaPath, []byte("#!/bin/sh\nprintf 'openjdk version \"21.0.1\"\\n' >&2\n"), 0700); err != nil {
		t.Fatal(err)
	}

	for _, loaderID := range loader.GetAvailableLoaders() {
		t.Run(loaderID, func(t *testing.T) {
			dir := t.TempDir()
			wantArgs := []string{"-Xmx3072M", "-Xms512M"}
			switch loaderID {
			case "forge", "neoforge":
				argsFile := filepath.Join(dir, "libraries", "unix_args.txt")
				if err := os.MkdirAll(filepath.Dir(argsFile), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(argsFile, []byte("fixture"), 0600); err != nil {
					t.Fatal(err)
				}
				wantArgs = append(wantArgs, "@"+argsFile, "nogui")
			default:
				if err := os.WriteFile(filepath.Join(dir, "server.jar"), []byte("fixture"), 0600); err != nil {
					t.Fatal(err)
				}
				wantArgs = append(wantArgs, "-jar", "server.jar", "nogui")
			}
			if err := os.WriteFile(filepath.Join(dir, "eula.txt"), []byte("eula=true\n"), 0600); err != nil {
				t.Fatal(err)
			}
			port := 25570
			ctx := sdk.ServerContext{
				Directory:    dir,
				RuntimesPath: runtimes,
				Loader:       loaderID,
				Version:      "1.21.5",
				JavaVersion:  21,
				RAM:          3072,
				Port:         port,
				Configuration: map[string]any{
					"loader":      loaderID,
					"version":     "1.21.5",
					"javaVersion": 21,
					"ram":         3072,
					"port":        port,
				},
			}
			value, err := invoke(t, "execution.plan", ctx)
			if err != nil {
				t.Fatal(err)
			}
			plan, ok := value.(sdk.ExecutionPlan)
			if !ok || plan.Executable != javaPath || plan.Directory != dir || !equalStrings(plan.Args, wantArgs) {
				t.Fatalf("%s plan = %#v, want executable %q and args %#v", loaderID, value, javaPath, wantArgs)
			}
			if len(plan.Endpoints) != 1 || plan.Endpoints[0].Protocol != "tcp" || plan.Endpoints[0].Port != port || plan.Stop.Command != "stop" || plan.Stop.TimeoutSeconds != 30 || plan.ReadyPattern != `Done \(` {
				t.Fatalf("%s lifecycle plan = %#v", loaderID, plan)
			}
		})
	}
}

func TestJavaStatusOperationsMapPlayersAndMetrics(t *testing.T) {
	response := `{"version":{"name":"Fixture","protocol":767},"players":{"max":20,"online":2,"sample":[{"name":"Alex","id":"00000000-0000-0000-0000-000000000001"}]},"description":"fixture"}`
	for _, method := range []string{"metrics", "players"} {
		t.Run(method, func(t *testing.T) {
			port, done := serveJavaStatus(t, response)
			value, err := invoke(t, method, sdk.ServerContext{Port: port})
			if err != nil {
				t.Fatal(err)
			}
			got, ok := value.(sdk.Metrics)
			if !ok || got.Players == nil || got.Players.Online != 2 || got.Players.Max != 20 || len(got.Players.Players) != 1 || got.Players.Players[0].Name != "Alex" || got.Players.Players[0].ID != "00000000-0000-0000-0000-000000000001" {
				t.Fatalf("%s = %#v", method, value)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Java status fixture did not finish")
			}
		})
	}
}

func TestBackupPolicySelectsJavaData(t *testing.T) {
	value, err := invoke(t, "backup.policy", sdk.ServerContext{})
	if err != nil {
		t.Fatal(err)
	}
	policy := value.(sdk.BackupPolicy)
	if !equalStrings(policy.Includes, []string{"."}) || !equalStrings(policy.Excludes, []string{"logs", "crash-reports", ".naviserver"}) {
		t.Fatalf("backup policy = %+v", policy)
	}
}

func serveJavaStatus(t *testing.T, statusJSON string) (int, <-chan error) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		reader := bufio.NewReader(conn)
		for range 2 {
			length, err := mcstatus.ReadVarInt(reader)
			if err != nil {
				done <- err
				return
			}
			packet := make([]byte, length)
			if _, err = io.ReadFull(reader, packet); err != nil {
				done <- err
				return
			}
		}
		var payload bytes.Buffer
		if err = mcstatus.WriteVarInt(&payload, 0); err == nil {
			err = mcstatus.WriteString(&payload, statusJSON)
		}
		var framed bytes.Buffer
		if err == nil {
			err = mcstatus.WriteVarInt(&framed, payload.Len())
		}
		if err == nil {
			_, err = framed.Write(payload.Bytes())
		}
		if err == nil {
			_, err = conn.Write(framed.Bytes())
		}
		done <- err
	}()
	return listener.Addr().(*net.TCPAddr).Port, done
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

type recordingLoader struct {
	options loader.LoaderOptions
}

func (l *recordingLoader) Load(loader.LoaderOptions, string, chan<- domain.ProgressEvent) (string, error) {
	return "", nil
}

func (l *recordingLoader) GetSupportedVersions(options loader.LoaderOptions) ([]string, error) {
	l.options = options
	return []string{"1.21.5"}, nil
}

func (l *recordingLoader) GetMetadata(options loader.LoaderOptions) (*loader.LoaderMetadata, error) {
	l.options = options
	return &loader.LoaderMetadata{LatestVersion: "1.21.5"}, nil
}

func TestProviderMetadataAndVersionsUseExistingLoaderContract(t *testing.T) {
	for _, loaderID := range loader.GetAvailableLoaders() {
		t.Run(loaderID, func(t *testing.T) {
			provider := &recordingLoader{}
			restore := loader.RegisterLoaderForTest(loaderID, func() loader.ServerLoader { return provider })
			defer restore()

			ctx := sdk.ServerContext{
				Loader:  loaderID,
				Version: "1.21.5",
				Configuration: map[string]any{
					"includeSnapshots": true,
					"includeUnstable":  true,
					"buildVersion":     "paper-build",
					"loaderVersion":    "loader-build",
					"installerVersion": "installer-build",
				},
			}
			value, err := invoke(t, "provider.metadata", ctx)
			if err != nil || value.(*loader.LoaderMetadata).LatestVersion != "1.21.5" {
				t.Fatalf("provider.metadata = %#v, %v", value, err)
			}
			assertProviderOptions(t, provider.options, loaderID)

			value, err = invoke(t, "provider.versions", ctx)
			versions, ok := value.([]string)
			if err != nil || !ok || len(versions) != 1 || versions[0] != "1.21.5" {
				t.Fatalf("provider.versions = %#v, %v", value, err)
			}
			assertProviderOptions(t, provider.options, loaderID)
		})
	}
}

func assertProviderOptions(t *testing.T, options loader.LoaderOptions, loaderID string) {
	t.Helper()
	if options.Context == nil || options.MCVersion != "1.21.5" || !options.IncludeSnapshots || !options.IncludeUnstable || options.BuildVersion != "paper-build" || options.LoaderVersion != "loader-build" || options.InstallerVersion != "installer-build" {
		t.Fatalf("%s provider options were not preserved: %+v", loaderID, options)
	}
}

func TestSettingsRPCOnlineModeParity(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("unknown=keep\n"), 0600)
	c := sdk.ServerContext{ServerID: "fixture", Directory: dir, Configuration: map[string]any{"name": "Existing"}, RAM: 2048, Loader: "vanilla", Version: "1.21.1"}
	v, e := invoke(t, "settings.get", c)
	if e != nil {
		t.Fatal(e)
	}
	next := *v.(*server.ServerSettings)
	if !next.OnlineMode {
		t.Fatal("missing online-mode must default true")
	}
	next.OnlineMode = false
	p := map[string]any{"serverId": "fixture", "directory": dir, "status": "RUNNING", "request": next}
	b, _ := json.Marshal(p)
	if _, e = Handle(context.Background(), "settings.apply", b); e == nil {
		t.Fatal("running update allowed")
	}
	p["status"] = "STOPPED"
	b, _ = json.Marshal(p)
	if _, e = Handle(context.Background(), "settings.apply", b); e != nil {
		t.Fatal(e)
	}
	out, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(out), "online-mode=false") || !strings.Contains(string(out), "unknown=keep") {
		t.Fatal(string(out))
	}
}

func TestRestorePrepareKeepsArchivedRuntimeAndTargetPort(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.jar"), []byte("archived-runtime"), 0600)
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("server-port=25565\nmotd=Archived\nunknown=keep\n"), 0600)
	r := sdk.RestoreContext{ServerContext: sdk.ServerContext{Directory: dir, Status: "STOPPED", Version: "1.21.1", Loader: "vanilla", Port: 25570, Configuration: map[string]any{"port": float64(25565), "ram": float64(3072), "javaVersion": float64(21), "buildVersion": "archived-build"}}, TargetConfiguration: map[string]any{"port": float64(25571), "ram": float64(8192)}}
	b, _ := json.Marshal(r)
	v, e := Handle(context.Background(), "restore.prepare", b)
	if e != nil {
		t.Fatal(e)
	}
	result := v.(sdk.ProvisionResult)
	if result.Configuration["port"] != 25570 || result.Configuration["ram"] != 3072 || result.Configuration["buildVersion"] != "archived-build" || result.Version != "1.21.1" {
		t.Fatal(result)
	}
	out, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(out), "server-port=25570") || !strings.Contains(string(out), "motd=Archived") || !strings.Contains(string(out), "unknown=keep") {
		t.Fatal(string(out))
	}
	jar, _ := os.ReadFile(filepath.Join(dir, "server.jar"))
	if string(jar) != "archived-runtime" {
		t.Fatal("runtime changed")
	}
}
func TestRestorePrepareRejectsIncompleteJavaRuntime(t *testing.T) {
	r := sdk.RestoreContext{ServerContext: sdk.ServerContext{Directory: t.TempDir(), Status: "STOPPED", Version: "1.21.1", Port: 25565}}
	b, _ := json.Marshal(r)
	if _, e := Handle(context.Background(), "restore.prepare", b); e == nil {
		t.Fatal("missing archived runtime accepted")
	}
}
