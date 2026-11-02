package bedrock

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func call(t *testing.T, a *Adapter, m string, c sdk.ServerContext) (any, error) {
	t.Helper()
	b, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	return a.Handle(context.Background(), m, b)
}
func approved(c sdk.ServerContext) sdk.ServerContext {
	for _, r := range requirements() {
		c.Consent = append(c.Consent, sdk.ConsentReceipt{ID: r.ID, Version: r.Version, AcceptedAt: "2026-10-04T00:00:00Z", UserID: "fixture-user"})
	}
	return c
}
func fixture(t *testing.T, entries map[string]string) (*Adapter, *int) {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for k, v := range entries {
		w, e := z.Create(k)
		if e != nil {
			t.Fatal(e)
		}
		w.Write([]byte(v))
	}
	z.Close()
	requests := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path == "/metadata" {
			json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"links": []map[string]string{{"downloadType": "serverBedrockLinux", "downloadUrl": server.URL + "/bedrock-server-1.0.0.zip"}}}})
			return
		}
		w.Write(buf.Bytes())
	}))
	t.Cleanup(server.Close)
	return &Adapter{Client: server.Client(), MetadataURL: server.URL + "/metadata", AllowTestHTTP: true, OS: "linux", Arch: "amd64", Distribution: "ubuntu", DistributionVersion: "22.04"}, &requests
}
func TestConsentBeforeNetwork(t *testing.T) {
	a, n := fixture(t, map[string]string{"bedrock_server": "fixture"})
	_, e := call(t, a, "provision.install", sdk.ServerContext{Directory: t.TempDir()})
	if e == nil || *n != 0 {
		t.Fatalf("e=%v requests=%d", e, *n)
	}
}
func TestUnsupportedHostBeforeNetwork(t *testing.T) {
	a, n := fixture(t, map[string]string{"bedrock_server": "fixture"})
	a.Distribution = "fedora"
	_, e := call(t, a, "provision.install", approved(sdk.ServerContext{Directory: t.TempDir()}))
	if e == nil || *n != 0 {
		t.Fatalf("e=%v requests=%d", e, *n)
	}
	var rpcError *sdk.RPCError
	if !errors.As(e, &rpcError) || rpcError.Code != sdk.RPCCodeUnsupportedHost || rpcError.Message != "BDS requires Windows or Ubuntu 22.04+; this host is unsupported" {
		t.Fatalf("unsupported host did not return its stable safe RPC code: %v", e)
	}
}
func TestInstallPlanAndUpdatePreserveData(t *testing.T) {
	a, _ := fixture(t, map[string]string{"bedrock_server": "#!/bin/sh\necho Server started\n", "server.properties": "provider-default"})
	dir := filepath.Join(t.TempDir(), "server")
	c := approved(sdk.ServerContext{Directory: dir, Configuration: map[string]any{"server-port": float64(19200)}})
	v, e := call(t, a, "provision.install", c)
	if e != nil {
		t.Fatal(e)
	}
	if v.(sdk.ProvisionResult).Version != "1.0.0" {
		t.Fatal(v)
	}
	v, e = call(t, a, "execution.plan", c)
	if e != nil {
		t.Fatal(e)
	}
	p := v.(sdk.ExecutionPlan)
	if p.Executable != filepath.Join(dir, "bedrock_server") || p.Directory != dir || len(p.Args) != 0 || p.Env["LD_LIBRARY_PATH"] != dir || p.Env["JAVA_HOME"] != "" {
		t.Fatalf("native execution plan unexpectedly depends on Java or another path: %+v", p)
	}
	if p.Stop.Command != "stop" || p.Stop.TimeoutSeconds != 30 || p.ReadyPattern != "Server started" {
		t.Fatalf("unexpected Bedrock stop/readiness contract: %+v", p)
	}
	if len(p.Endpoints) != 2 || p.Endpoints[0].Protocol != "tcp" || p.Endpoints[0].Port != 19200 || p.Endpoints[1].Protocol != "udp" || p.Endpoints[1].Port != 19133 || p.Endpoints[1].PortEnd != 19142 {
		t.Fatal(p)
	}
	cmd := exec.Command(p.Executable, p.Args...)
	cmd.Dir = p.Directory
	out, e := cmd.Output()
	if e != nil || !strings.Contains(string(out), "Server started") {
		t.Fatalf("%s %v", out, e)
	}
	os.MkdirAll(filepath.Join(dir, "worlds", "world"), 0700)
	os.WriteFile(filepath.Join(dir, "worlds", "world", "data"), []byte("original"), 0600)
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("level-name=world\n"), 0600)
	if _, e = call(t, a, "provision.update", c); e != nil {
		t.Fatal(e)
	}
	for _, rel := range []string{"worlds/world/data", "server.properties"} {
		b, e := os.ReadFile(filepath.Join(dir, rel))
		if e != nil || !strings.Contains(string(b), map[string]string{"worlds/world/data": "original", "server.properties": "level-name=world"}[rel]) {
			t.Fatalf("%s %s %v", rel, b, e)
		}
	}
}
func TestArchiveTraversalAndFailedUpdatePreserve(t *testing.T) {
	a, _ := fixture(t, map[string]string{"../escape": "bad", "bedrock_server": "fixture"})
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bedrock_server"), []byte("original"), 0700)
	_, e := call(t, a, "provision.update", approved(sdk.ServerContext{Directory: dir}))
	if e == nil {
		t.Fatal("unsafe archive accepted")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "bedrock_server"))
	if string(b) != "original" {
		t.Fatal(string(b))
	}
}
func TestImportDoesNotRewrite(t *testing.T) {
	a, _ := fixture(t, nil)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bedrock_server"), []byte("fixture"), 0700)
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("custom=value\n"), 0600)
	worldFile := filepath.Join(dir, "worlds", "existing", "level.dat")
	if err := os.MkdirAll(filepath.Dir(worldFile), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(worldFile, []byte("original world"), 0600); err != nil {
		t.Fatal(err)
	}
	_, e := call(t, a, "provision.import", sdk.ServerContext{Directory: dir})
	if e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if string(b) != "custom=value\n" {
		t.Fatal(string(b))
	}
	if b, e = os.ReadFile(worldFile); e != nil || string(b) != "original world" {
		t.Fatalf("import changed existing world: %q %v", b, e)
	}
}
func TestLANBindingsAndOmittedCapabilities(t *testing.T) {
	conf, e := configuration(sdk.ServerContext{Configuration: map[string]any{"transport": "raknet", "enable-lan-visibility": true, "server-port": float64(19200), "server-portv6": float64(19201)}})
	if e != nil {
		t.Fatal(e)
	}
	if len(endpoints(conf)) != 4 {
		t.Fatal(endpoints(conf))
	}
	cap := Manifest().Types[0].Capabilities
	if cap.Players || cap.Addons {
		t.Fatal(cap)
	}
}
func TestManifestDeclaresOnlyVerifiedProviderHost(t *testing.T) {
	want := sdk.Platform{OS: "linux", Arch: "amd64", Distribution: "ubuntu", MinVersion: "22.04"}
	platforms := Manifest().Platforms
	if len(platforms) != 1 || platforms[0] != want {
		t.Fatalf("unverified Bedrock hosts must not be advertised: %+v", platforms)
	}
}
func TestUnsupportedOptionalQueriesAreNotAdvertisedOrServed(t *testing.T) {
	a, _ := fixture(t, nil)
	capabilities := Manifest().Types[0].Capabilities
	if capabilities.Players || capabilities.Addons {
		t.Fatalf("unverified capabilities were advertised: %+v", capabilities)
	}
	for _, method := range []string{"players.list", "addons.list"} {
		if _, err := call(t, a, method, sdk.ServerContext{}); err == nil {
			t.Fatalf("unsupported optional query %q was accepted", method)
		}
	}
}
func TestBackupPolicySelectsBedrockDataWithoutLiveConsistencyHooks(t *testing.T) {
	a, _ := fixture(t, nil)
	result, err := call(t, a, "backup.policy", sdk.ServerContext{Directory: t.TempDir(), Status: "STOPPED"})
	if err != nil {
		t.Fatal(err)
	}
	policy := result.(sdk.BackupPolicy)
	if strings.Join(policy.Includes, ",") != "worlds,server.properties,allowlist.json,permissions.json,behavior_packs,resource_packs" {
		t.Fatalf("unexpected Bedrock backup selection: %+v", policy)
	}
	if len(policy.Excludes) != 0 || len(policy.Before) != 0 || len(policy.After) != 0 {
		t.Fatalf("stopped-only Bedrock backups must not claim live hooks: %+v", policy)
	}
}
func TestInvalidConfiguration(t *testing.T) {
	for _, conf := range []map[string]any{{"server-port": 0}, {"server-port": 1.5}, {"level-name": "../world"}, {"server-name": "bad\nkey=value"}, {"gamemode": "invalid"}} {
		if _, e := configuration(sdk.ServerContext{Configuration: conf}); e == nil {
			t.Fatal(conf)
		}
	}
}
func TestCancellation(t *testing.T) {
	a, n := fixture(t, map[string]string{"bedrock_server": "fixture"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b, _ := json.Marshal(approved(sdk.ServerContext{Directory: t.TempDir()}))
	if _, e := a.Handle(ctx, "provision.install", b); e == nil || *n != 0 {
		t.Fatalf("%v %d", e, *n)
	}
}

func TestProviderFailureLeavesFreshInstallUnpublished(t *testing.T) {
	var requests atomic.Int32
	var provider *httptest.Server
	provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/metadata" {
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"links": []map[string]string{{"downloadType": "serverBedrockLinux", "downloadUrl": provider.URL + "/bedrock-server-1.0.0.zip"}}}})
			return
		}
		http.Error(w, "fixture unavailable", http.StatusServiceUnavailable)
	}))
	defer provider.Close()
	a := &Adapter{Client: provider.Client(), MetadataURL: provider.URL + "/metadata", AllowTestHTTP: true, OS: "linux", Arch: "amd64", Distribution: "ubuntu", DistributionVersion: "22.04"}
	parent := t.TempDir()
	dir := filepath.Join(parent, "server")
	_, err := call(t, a, "provision.install", approved(sdk.ServerContext{Directory: dir}))
	if err == nil || !strings.Contains(err.Error(), "provider HTTP 503") {
		t.Fatalf("expected provider failure, got %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("expected metadata and artifact requests, got %d", got)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed provider install published a directory: %v", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 0 {
		t.Fatalf("failed provider install left staged data: %#v %v", entries, err)
	}
	serverDir := filepath.Join(parent, "existing")
	worldFile := filepath.Join(serverDir, "worlds", "original", "level.dat")
	if err := os.MkdirAll(filepath.Dir(worldFile), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(worldFile, []byte("original world"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "server.properties"), []byte("level-name=original\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = call(t, a, "provision.update", approved(sdk.ServerContext{Directory: serverDir}))
	if err == nil || !strings.Contains(err.Error(), "provider HTTP 503") {
		t.Fatalf("expected provider update failure, got %v", err)
	}
	if got := requests.Load(); got != 4 {
		t.Fatalf("expected two metadata/artifact request pairs, got %d", got)
	}
	entries, err = os.ReadDir(parent)
	if err != nil || len(entries) != 1 || entries[0].Name() != "existing" {
		t.Fatalf("provider update failure left staging data: %#v %v", entries, err)
	}
	if b, err := os.ReadFile(worldFile); err != nil || string(b) != "original world" {
		t.Fatalf("provider update failure changed world: %q %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(serverDir, "server.properties")); err != nil || string(b) != "level-name=original\n" {
		t.Fatalf("provider update failure changed settings: %q %v", b, err)
	}
}

func TestProviderCancellationReportsCorrelatedProgressAndLeavesNoStage(t *testing.T) {
	artifactStarted := make(chan struct{})
	artifactCanceled := make(chan struct{})
	var provider *httptest.Server
	provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metadata" {
			_ = json.NewEncoder(w).Encode(map[string]any{"result": map[string]any{"links": []map[string]string{{"downloadType": "serverBedrockLinux", "downloadUrl": provider.URL + "/bedrock-server-1.0.0.zip"}}}})
			return
		}
		close(artifactStarted)
		<-r.Context().Done()
		close(artifactCanceled)
	}))
	defer provider.Close()
	a := &Adapter{Client: provider.Client(), MetadataURL: provider.URL + "/metadata", AllowTestHTTP: true, OS: "linux", Arch: "amd64", Distribution: "ubuntu", DistributionVersion: "22.04"}
	serverRead, clientWrite := io.Pipe()
	clientRead, serverWrite := io.Pipe()
	defer serverRead.Close()
	defer clientWrite.Close()
	defer clientRead.Close()
	defer serverWrite.Close()
	progress := make(chan sdk.Progress, 16)
	client := sdk.NewClientWithNotifications(clientRead, clientWrite, func(method string, raw json.RawMessage) {
		if method == "progress" {
			var p sdk.Progress
			if json.Unmarshal(raw, &p) == nil {
				progress <- p
			}
		}
	})
	defer client.Close()
	go sdk.Serve(context.Background(), serverRead, serverWrite, a.Handle)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	parent := t.TempDir()
	dir := filepath.Join(parent, "server")
	const operationID = "bedrock-install-cancel"
	done := make(chan error, 1)
	go func() {
		var result sdk.ProvisionResult
		done <- client.Call(ctx, "provision.install", approved(sdk.ServerContext{Directory: dir, OperationID: operationID}), &result)
	}()
	select {
	case p := <-progress:
		if p.OperationID != operationID || p.Message != "Loading provider metadata" {
			t.Fatalf("unexpected correlated progress: %+v", p)
		}
	case <-time.After(time.Second):
		t.Fatal("install did not report progress")
	}
	select {
	case <-artifactStarted:
	case <-time.After(time.Second):
		t.Fatal("provider artifact request did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected acknowledged cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("provider cancellation did not resolve")
	}
	select {
	case <-artifactCanceled:
	case <-time.After(time.Second):
		t.Fatal("provider request did not observe cancellation")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled provider install published a directory: %v", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil || len(entries) != 0 {
		t.Fatalf("cancelled provider install left staged data: %#v %v", entries, err)
	}
}

func TestNetherNetEndpointsAndPortMapping(t *testing.T) {
	conf, e := configuration(sdk.ServerContext{Configuration: map[string]any{"transport": "nethernet", "server-port": float64(19142), "server-udp-ports": "19143", "max-players": float64(1)}})
	if e != nil {
		t.Fatal(e)
	}
	eps := endpoints(conf)
	if len(eps) != 2 || eps[0].Protocol != "tcp" || eps[0].Port != 19142 || eps[1].Protocol != "udp" || eps[1].Port != 19143 {
		t.Fatal(eps)
	}
	for _, v := range []string{"49152-49200", "19132-19232:32000-32100", "203.0.113.10:19132-19232:32000-32100", "[2001:db8::1]:19132-19232:32000-32100", "19143,19145-19147"} {
		if _, e := udpRanges(v); e != nil {
			t.Fatalf("%s: %v", v, e)
		}
	}
	for _, tc := range []struct {
		mapping string
		local   int
	}{{"192.168.1.60:19132:7551", 7551}, {"19132-19133:32000-32001", 32000}} {
		conf, err := configuration(sdk.ServerContext{Configuration: map[string]any{"transport": "nethernet", "server-udp-ports": tc.mapping}})
		if err != nil {
			t.Fatalf("valid UDP NAT mapping %q rejected: %v", tc.mapping, err)
		}
		got := endpoints(conf)
		if len(got) != 2 || got[1].Protocol != "udp" || got[1].Port != tc.local {
			t.Fatalf("endpoint for mapping %q must expose the local UDP bind port %d: %+v", tc.mapping, tc.local, got)
		}
	}
	for _, v := range []string{"", "0", "65536", "5-3", "19132-19135:32000", "garbage:19143", "19143,19143"} {
		if _, e := udpRanges(v); e == nil {
			t.Fatalf("invalid %s accepted", v)
		}
	}
}
func TestImportTransportDefaultsPreserved(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("server-port=19142\n"), 0600)
	old, e := readProperties(dir, "1.21.1")
	if e != nil || old["transport"] != "raknet" {
		t.Fatalf("%v %v", old, e)
	}
	current, e := readProperties(dir, "1.26.52.3")
	if e != nil || current["transport"] != "nethernet" || current["server-udp-ports"] != "" {
		t.Fatalf("%v %v", current, e)
	}
	if _, e = configuration(sdk.ServerContext{Configuration: current}); e == nil {
		t.Fatal("ephemeral imported ports silently declared pinned")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if string(b) != "server-port=19142\n" {
		t.Fatal("import modified file")
	}
}

func TestRepeatedUDPMappingsConsolidateWithoutRewriteOnImport(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("transport=nethernet\nserver-udp-ports=19143\nserver-udp-ports=19145-19146\nunknown=keep\n"), 0600)
	conf, e := readProperties(dir, "1.26.52.3")
	if e != nil {
		t.Fatal(e)
	}
	if conf["server-udp-ports"] != "19143,19145-19146" {
		t.Fatal(conf)
	}
	if e = applyProperties(dir, conf); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if strings.Count(string(b), "server-udp-ports=") != 1 || !strings.Contains(string(b), "unknown=keep") {
		t.Fatal(string(b))
	}
}

func TestRestorePreparePreservesTargetNetworkAndArchivedWorld(t *testing.T) {
	a, n := fixture(t, nil)
	dir := t.TempDir()
	original := "server-port=19132\nserver-portv6=19133\ntransport=raknet\nlevel-name=Archived World\ndifficulty=hard\nunknown=keep\n"
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte(original), 0600)
	r := sdk.RestoreContext{ServerContext: sdk.ServerContext{Directory: dir, Status: "STOPPED", Version: "1.26.52.3"}, TargetConfiguration: map[string]any{"transport": "nethernet", "server-port": float64(19142), "server-udp-ports": "19143", "server-ip": "127.0.0.1", "enable-lan-visibility": false}}
	b, _ := json.Marshal(r)
	v, e := a.Handle(context.Background(), "restore.prepare", b)
	if e != nil {
		t.Fatal(e)
	}
	result := v.(sdk.ProvisionResult)
	if result.Version != "1.26.52.3" || result.Configuration["level-name"] != "Archived World" || result.Configuration["difficulty"] != "hard" || result.Configuration["server-port"] != 19142 || result.Configuration["transport"] != "nethernet" || *n != 0 {
		t.Fatalf("%+v requests%d", result, *n)
	}
	out, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	if !strings.Contains(string(out), "unknown=keep") || !strings.Contains(string(out), "server-udp-ports=19143") {
		t.Fatal(string(out))
	}
	r.Status = "RUNNING"
	b, _ = json.Marshal(r)
	if _, e = a.Handle(context.Background(), "restore.prepare", b); e == nil {
		t.Fatal("running restore allowed")
	}
}
