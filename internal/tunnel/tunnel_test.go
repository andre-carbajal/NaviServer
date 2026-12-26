package tunnel

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/storage"
)

type mockProcess struct {
	stdoutR *io.PipeReader
	stdoutW *io.PipeWriter
	stderrR *io.PipeReader
	stderrW *io.PipeWriter

	waitCh chan error
	once   sync.Once
}

func newMockProcess() *mockProcess {
	sr, sw := io.Pipe()
	er, ew := io.Pipe()
	return &mockProcess{
		stdoutR: sr,
		stdoutW: sw,
		stderrR: er,
		stderrW: ew,
		waitCh:  make(chan error, 1),
	}
}

func (p *mockProcess) Stdout() io.ReadCloser { return p.stdoutR }
func (p *mockProcess) Stderr() io.ReadCloser { return p.stderrR }
func (p *mockProcess) Wait() error           { return <-p.waitCh }
func (p *mockProcess) Kill() error {
	p.finish(errors.New("killed"))
	return nil
}

func (p *mockProcess) finish(err error) {
	p.once.Do(func() {
		_ = p.stdoutW.Close()
		_ = p.stderrW.Close()
		p.waitCh <- err
	})
}

type mockRunner struct {
	mu          sync.Mutex
	lastBin     string
	lastArgs    []string
	lastEnv     []string
	nextProc    *mockProcess
	startErr    error
	startedList []*mockProcess
}

func (r *mockRunner) Start(ctx context.Context, bin string, args []string, env []string) (Process, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastBin = bin
	r.lastArgs = append([]string(nil), args...)
	r.lastEnv = append([]string(nil), env...)
	if r.startErr != nil {
		return nil, r.startErr
	}
	proc := r.nextProc
	if proc == nil {
		proc = newMockProcess()
	}
	r.nextProc = nil
	r.startedList = append(r.startedList, proc)
	return proc, nil
}

func TestProviderBuildCommandAndParsing(t *testing.T) {
	pl := PlayitProvider{}
	bin, args, env, err := pl.BuildCommand(domain.Tunnel{
		Provider: domain.TunnelProviderPlayit,
		Args:     []string{"--stdout"},
	}, "playit-key")
	if err != nil {
		t.Fatalf("playit build error: %v", err)
	}
	if bin != "playit" || !strings.Contains(strings.Join(args, " "), "--secret playit-key") || len(env) == 0 {
		t.Fatalf("unexpected playit cmd: bin=%s args=%v env=%v", bin, args, env)
	}
	if got := pl.ParsePublicAddress("Minecraft tunnel ready: awesome.gl.joinmc.link:25565", domain.Tunnel{}); got != "awesome.gl.joinmc.link:25565" {
		t.Fatalf("expected playit address, got %q", got)
	}
	if got := pl.ParsePublicAddress("tunnel running", domain.Tunnel{Hostname: "survival.joinmc.link"}); got != "survival.joinmc.link" {
		t.Fatalf("expected configured hostname, got %q", got)
	}
}

func TestTunnelSecretEncryptionAndPreservation(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "tunnels.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	store.SetSecretKey("super-secret-jwt-key")

	tun := &domain.Tunnel{
		Name:      "Panel Tunnel",
		Provider:  domain.TunnelProviderPlayit,
		LocalPort: 23008,
		Enabled:   true,
		Secret:    "my-sensitive-token",
	}
	if err := store.CreateTunnel(tun); err != nil {
		t.Fatal(err)
	}
	if !tun.HasSecret {
		t.Fatal("expected HasSecret to be true")
	}

	// Update without changing secret -> secret must be preserved.
	tun.Name = "Panel Tunnel Renamed"
	tun.Secret = ""
	if err := store.UpdateTunnel(tun, false); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.GetTunnel(tun.ID)
	if err != nil || loaded == nil {
		t.Fatalf("failed to load tunnel: %v", err)
	}
	if loaded.Secret != "my-sensitive-token" || !loaded.HasSecret {
		t.Fatalf("expected secret to be preserved, got secret=%q hasSecret=%v", loaded.Secret, loaded.HasSecret)
	}

	// TunnelView must redact raw secret.
	mgr := NewManager(store, 23008)
	view, err := mgr.GetView(tun.ID)
	if err != nil || view == nil {
		t.Fatalf("failed to get view: %v", err)
	}
	if view.Secret != "" || !view.HasSecret {
		t.Fatalf("expected view secret redacted and has_secret=true, got secret=%q has_secret=%v", view.Secret, view.HasSecret)
	}
}

func TestTunnelManagerLifecycleAndRingBuffer(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "mgr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	srvID := "srv-1"
	tun := &domain.Tunnel{
		Name:      "Game Tunnel",
		Provider:  domain.TunnelProviderPlayit,
		ServerID:  &srvID,
		LocalPort: 25565,
		Enabled:   true,
		AutoStart: true,
	}
	if err := store.CreateTunnel(tun); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(store, 23008)
	runner := &mockRunner{}
	proc := newMockProcess()
	runner.nextProc = proc
	mgr.SetCommandRunner(runner)

	view, err := mgr.Start(tun.ID)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if view.Status != domain.TunnelStatusRunning {
		t.Fatalf("expected status running, got %s", view.Status)
	}

	// Emit >200 lines including a Playit.gg public address.
	for i := 1; i <= 250; i++ {
		_, _ = fmt.Fprintf(proc.stdoutW, "line-%d\n", i)
	}
	_, _ = fmt.Fprintln(proc.stderrW, "INF | alpha-mc.gl.joinmc.link |")

	// Wait briefly for log reader goroutines to process.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if addr := mgr.GetRunningPublicAddressForServer(srvID); addr == "alpha-mc.gl.joinmc.link" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	if got := mgr.GetRunningPublicAddressForServer(srvID); got != "alpha-mc.gl.joinmc.link" {
		t.Fatalf("expected parsed public address, got %q", got)
	}

	logs := mgr.Logs(tun.ID)
	if len(logs) != DefaultLogBufferSize {
		t.Fatalf("expected bounded log buffer of %d lines, got %d", DefaultLogBufferSize, len(logs))
	}
	if logs[0] == "line-1" {
		t.Fatal("expected oldest lines to be evicted from ring buffer")
	}

	// Stop cleanly.
	stoppedView, err := mgr.Stop(tun.ID)
	if err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if stoppedView.Status != domain.TunnelStatusStopped {
		t.Fatalf("expected status stopped, got %s", stoppedView.Status)
	}
	if got := mgr.GetRunningPublicAddressForServer(srvID); got != "" {
		t.Fatalf("expected empty public address after stop, got %q", got)
	}

	// Test server-bound lifecycle (StartForServer / StopForServer) & Shutdown.
	tun.Secret = "srv-secret"
	if err := store.UpdateTunnel(tun, true); err != nil {
		t.Fatal(err)
	}
	autoProc := newMockProcess()
	runner.nextProc = autoProc
	mgr.StartForServer(srvID)

	v2, _ := mgr.GetView(tun.ID)
	if v2.Status != domain.TunnelStatusRunning {
		t.Fatalf("expected server-attached tunnel to start with server, got %s", v2.Status)
	}

	mgr.StopForServer(srvID)
	v3, _ := mgr.GetView(tun.ID)
	if v3.Status != domain.TunnelStatusStopped {
		t.Fatalf("expected server-attached tunnel stopped when server stops, got %s", v3.Status)
	}

	// Deleting the server must automatically delete its attached tunnels.
	mgr.DeleteForServer(srvID)
	remaining, err := store.ListTunnelsByServerID(srvID)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("expected attached tunnels deleted with server, got %d (err=%v)", len(remaining), err)
	}

	if err := mgr.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
}

func TestPlayitClaimExchangeEnsureTunnelAndBinaryInstall(t *testing.T) {
	var claimApproved bool
	var createdTunnel bool
	var sawAuth string

	assetName, isTarGz, supported := playitBinaryAssetName(runtime.GOOS, runtime.GOARCH)
	var apiSrv *httptest.Server
	apiSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/claim/setup":
			state := PlayitClaimWaitingVisit
			if claimApproved {
				state = PlayitClaimUserAccepted
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": state})
		case r.Method == http.MethodPost && r.URL.Path == "/claim/exchange":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "success",
				"data":   map[string]string{"secret_key": "agent-secret-xyz"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/agents/rundata":
			sawAuth = r.Header.Get("Authorization")
			tunnels := []map[string]any{}
			if createdTunnel {
				tunnels = append(tunnels, map[string]any{
					"id":              "ptun-1",
					"port_type":       "tcp",
					"port_count":      1,
					"tunnel_type":     "minecraft-java",
					"display_address": "survival.gl.joinmc.link:25565",
					"agent_config": map[string]any{
						"fields": []map[string]string{
							{"name": "local_ip", "value": "127.0.0.1"},
							{"name": "local_port", "value": "25565"},
						},
					},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "success",
				"data": map[string]any{
					"agent_id": "agent-uuid-1",
					"permissions": map[string]any{
						"is_self_managed": true,
						"account_status":  "verified",
					},
					"tunnels": tunnels,
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/tunnels/create":
			createdTunnel = true
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "success",
				"data":   map[string]string{"id": "ptun-1"},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/releases/latest":
			http.Redirect(w, r, apiSrv.URL+"/releases/tag/v0.16.0", http.StatusFound)
		case r.Method == http.MethodGet && r.URL.Path == "/releases/tag/v0.16.0":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && assetName != "" && r.URL.Path == "/releases/download/v0.16.0/"+assetName:
			if isTarGz {
				var buf bytes.Buffer
				gz := gzip.NewWriter(&buf)
				tw := tar.NewWriter(gz)
				body := []byte("#!/bin/sh\necho playitd\n")
				_ = tw.WriteHeader(&tar.Header{Name: "playit-macos-universal/playitd", Mode: 0755, Size: int64(len(body))})
				_, _ = tw.Write(body)
				_ = tw.Close()
				_ = gz.Close()
				_, _ = w.Write(buf.Bytes())
			} else {
				_, _ = w.Write([]byte("binary-payload"))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer apiSrv.Close()

	client := &PlayitClient{
		APIBase:      apiSrv.URL,
		WebBase:      "https://playit.gg",
		ReleasesBase: apiSrv.URL + "/releases",
		HTTPClient:   apiSrv.Client(),
	}

	ctx := context.Background()
	session, err := client.StartClaim(ctx)
	if err != nil {
		t.Fatalf("StartClaim error: %v", err)
	}
	if len(session.Code) != 10 || session.ClaimURL != "https://playit.gg/claim/"+session.Code || session.Status != PlayitClaimWaitingVisit {
		t.Fatalf("unexpected claim session: %+v", session)
	}

	claimApproved = true
	state, err := client.SetupClaim(ctx, session.Code)
	if err != nil || state != PlayitClaimUserAccepted {
		t.Fatalf("expected UserAccepted, got state=%q err=%v", state, err)
	}

	secret, err := client.ExchangeClaim(ctx, session.Code)
	if err != nil || secret != "agent-secret-xyz" {
		t.Fatalf("unexpected exchanged secret: %q err=%v", secret, err)
	}

	ensured, err := client.EnsureTunnel(ctx, secret, 25565, "tcp", "Survival")
	if err != nil {
		t.Fatalf("EnsureTunnel error: %v", err)
	}
	if sawAuth != "agent-key agent-secret-xyz" {
		t.Fatalf("expected Authorization agent-key header, got %q", sawAuth)
	}
	if got := ensured.PublicAddress(); got != "survival.gl.joinmc.link" {
		t.Fatalf("expected public address survival.gl.joinmc.link, got %q", got)
	}

	if supported {
		dataDir := t.TempDir()
		binPath, err := client.InstallPlayitBinary(ctx, dataDir)
		if err != nil {
			t.Fatalf("InstallPlayitBinary error: %v", err)
		}
		if _, err := os.Stat(binPath); err != nil {
			t.Fatalf("installed binary missing at %s: %v", binPath, err)
		}
		detected := DetectPlayitBinary("", dataDir)
		if !detected.Installed || detected.BinaryPath != binPath {
			t.Fatalf("expected DetectPlayitBinary to locate managed binary %s, got %+v", binPath, detected)
		}
	}
}

func TestPlayitStartSyncsPublicAddressFromRunData(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "playit-sync.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	store.SetSecretKey("sync-test-secret")

	srvID := "srv-sync"
	tun := &domain.Tunnel{
		Name:      "Auto Sync Playit",
		Provider:  domain.TunnelProviderPlayit,
		ServerID:  &srvID,
		LocalPort: 25565,
		Enabled:   true,
		Secret:    "playit-secret-sync",
	}
	if err := store.CreateTunnel(tun); err != nil {
		t.Fatal(err)
	}

	mockAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/agents/rundata" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "success",
				"data": map[string]any{
					"agent_id": "agent-sync",
					"tunnels": []map[string]any{
						{
							"id":              "ptun-sync",
							"port_type":       "tcp",
							"port_count":      1,
							"tunnel_type":     "minecraft-java",
							"display_address": "synced-mc.gl.joinmc.link:25565",
							"agent_config": map[string]any{
								"fields": []map[string]string{
									{"name": "local_ip", "value": "127.0.0.1"},
									{"name": "local_port", "value": "25565"},
								},
							},
						},
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mockAPI.Close()

	mgr := NewManager(store, 23008)
	runner := &mockRunner{nextProc: newMockProcess()}
	mgr.SetCommandRunner(runner)
	mgr.SetPlayitClient(&PlayitClient{
		APIBase:    mockAPI.URL,
		WebBase:    "https://playit.gg",
		HTTPClient: mockAPI.Client(),
	})
	defer func() { _ = mgr.Shutdown(context.Background()) }()

	if _, err := mgr.Start(tun.ID); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if addr := mgr.GetRunningPublicAddressForServer(srvID); addr == "synced-mc.gl.joinmc.link" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if got := mgr.GetRunningPublicAddressForServer(srvID); got != "synced-mc.gl.joinmc.link" {
		t.Fatalf("expected synced public address, got %q", got)
	}

	reloaded, err := store.GetTunnel(tun.ID)
	if err != nil || reloaded == nil || reloaded.Hostname != "synced-mc.gl.joinmc.link" || reloaded.Secret != "playit-secret-sync" {
		t.Fatalf("expected persisted hostname and preserved secret, got %+v (err=%v)", reloaded, err)
	}
}

func TestPlayitMultiAgentCRUDAndSharedLifecycle(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "multi-agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	store.SetSecretKey("multi-agent-secret-key")

	var mu sync.Mutex
	deletedTunnelIDs := []string{}
	createdProtocols := map[int]string{}
	createdTunnelTypes := map[int]string{}
	nextTunnelNum := 0

	mockAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "agent-key shared-agent-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/agents/rundata":
			mu.Lock()
			tunnels := make([]map[string]any, 0, len(createdProtocols))
			for port, proto := range createdProtocols {
				tType := createdTunnelTypes[port]
				displayAddr := fmt.Sprintf("srv-%d.gl.joinmc.link:%d", port, port)
				if proto == "udp" || proto == "both" {
					displayAddr = fmt.Sprintf("bedrock-%d.tun.ply.gg:62297", port)
				}
				tunnels = append(tunnels, map[string]any{
					"id":              fmt.Sprintf("ptun-%d", port),
					"port_type":       proto,
					"port_count":      1,
					"tunnel_type":     tType,
					"display_address": displayAddr,
					"agent_config": map[string]any{
						"fields": []map[string]string{
							{"name": "local_ip", "value": "127.0.0.1"},
							{"name": "local_port", "value": fmt.Sprintf("%d", port)},
						},
					},
				})
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "success",
				"data": map[string]any{
					"agent_id": "playit-agent-uuid-1",
					"permissions": map[string]any{
						"is_self_managed": true,
						"account_status":  "verified",
					},
					"tunnels": tunnels,
				},
			})
		case "/v1/tunnels/create":
			var req struct {
				Name     string `json:"name"`
				Protocol struct {
					Type    string `json:"type"`
					Details string `json:"details"`
				} `json:"protocol"`
				Endpoint struct {
					Type    string `json:"type"`
					Details struct {
						Region string `json:"region"`
					} `json:"details"`
				} `json:"endpoint"`
				Origin struct {
					Data struct {
						Config struct {
							Fields []struct {
								Name  string `json:"name"`
								Value string `json:"value"`
							} `json:"fields"`
						} `json:"config"`
					} `json:"data"`
				} `json:"origin"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Name == "" || req.Protocol.Type != "tunnel-type" || req.Endpoint.Type != "region" || req.Endpoint.Details.Region != "global" {
				http.Error(w, `{"status":"error","data":{"type":"validation","message":"failed to parse body"}}`, http.StatusBadRequest)
				return
			}
			localPort := 25565
			for _, f := range req.Origin.Data.Config.Fields {
				if f.Name == "local_port" {
					_, _ = fmt.Sscanf(f.Value, "%d", &localPort)
				}
			}
			proto := "tcp"
			if req.Protocol.Details == "minecraft-bedrock" {
				proto = "udp"
			} else if req.Protocol.Details == "nethernet-with-signaling" {
				proto = "both"
			}
			mu.Lock()
			nextTunnelNum++
			createdProtocols[localPort] = proto
			createdTunnelTypes[localPort] = req.Protocol.Details
			tid := fmt.Sprintf("ptun-%d", localPort)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "success",
				"data":   map[string]string{"id": tid},
			})
		case "/tunnels/delete":
			var req struct {
				TunnelID string `json:"tunnel_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			deletedTunnelIDs = append(deletedTunnelIDs, req.TunnelID)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "success",
				"data":   nil,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockAPI.Close()

	mgr := NewManager(store, 23008)
	runner := &mockRunner{}
	mgr.SetCommandRunner(runner)
	mgr.SetPlayitClient(&PlayitClient{
		APIBase:    mockAPI.URL,
		WebBase:    "https://playit.gg",
		HTTPClient: mockAPI.Client(),
	})
	defer func() { _ = mgr.Shutdown(context.Background()) }()

	// 1. Create shared Playit agent & verify secret encryption/redaction.
	agentView, err := mgr.CreateAgent(&domain.PlayitAgent{
		Name:          "Primary Host Agent",
		PlayitAgentID: "playit-agent-uuid-1",
		Secret:        "shared-agent-secret",
	})
	if err != nil {
		t.Fatalf("CreateAgent failed: %v", err)
	}
	if agentView.Secret != "" || !agentView.HasSecret || agentView.Status != domain.TunnelStatusStopped {
		t.Fatalf("unexpected agent view: %+v", agentView)
	}
	storedAgent, err := store.GetPlayitAgent(agentView.ID)
	if err != nil || storedAgent == nil || storedAgent.Secret != "shared-agent-secret" {
		t.Fatalf("expected decrypted stored agent secret, got %+v (err=%v)", storedAgent, err)
	}

	// 2. Enable Playit for 2 servers (Java TCP running, Bedrock UDP stopped).
	javaSrv := &domain.Server{
		ID:       "srv-java",
		Name:     "Survival Java",
		Loader:   "paper",
		Port:     25565,
		Status:   "RUNNING",
		PluginID: "minecraft-java",
	}
	bedrockSrv := &domain.Server{
		ID:       "srv-bedrock",
		Name:     "Bedrock Realm",
		Loader:   "bedrock",
		Port:     19132,
		Status:   "STOPPED",
		PluginID: "minecraft-bedrock",
	}

	javaView, err := mgr.EnableForServer(context.Background(), javaSrv, agentView.ID)
	if err != nil {
		t.Fatalf("EnableForServer(java) failed: %v", err)
	}
	if javaView.Protocol != "tcp" || javaView.PlayitTunnelID != "ptun-25565" || javaView.PublicAddress != "srv-25565.gl.joinmc.link" {
		t.Fatalf("unexpected java tunnel view: %+v", javaView)
	}
	if javaView.Status != domain.TunnelStatusRunning {
		t.Fatalf("expected agent to start immediately for RUNNING server, got status=%s", javaView.Status)
	}
	if len(runner.startedList) != 1 {
		t.Fatalf("expected exactly 1 playitd process started, got %d", len(runner.startedList))
	}

	bedrockView, err := mgr.EnableForServer(context.Background(), bedrockSrv, agentView.ID)
	if err != nil {
		t.Fatalf("EnableForServer(bedrock) failed: %v", err)
	}
	if bedrockView.Protocol != "both" || bedrockView.PlayitTunnelID != "ptun-19132" || bedrockView.PublicAddress != "bedrock-19132.tun.ply.gg:19132" {
		t.Fatalf("unexpected bedrock tunnel view: %+v", bedrockView)
	}
	mu.Lock()
	gotBedrockType := createdTunnelTypes[19132]
	gotJavaType := createdTunnelTypes[25565]
	mu.Unlock()
	if gotJavaType != "minecraft-java" {
		t.Fatalf("expected java tunnel_type minecraft-java, got %q", gotJavaType)
	}
	if gotBedrockType != "nethernet-with-signaling" {
		t.Fatalf("expected bedrock tunnel_type nethernet-with-signaling, got %q", gotBedrockType)
	}

	// Start bedrock server -> still only 1 shared playitd process!
	mgr.StartForServer(bedrockSrv.ID)
	if len(runner.startedList) != 1 {
		t.Fatalf("expected shared playitd process to be reused across both servers, got %d starts", len(runner.startedList))
	}
	if addr := mgr.GetRunningPublicAddressForServer(javaSrv.ID); addr != "srv-25565.gl.joinmc.link" {
		t.Fatalf("expected running public address for java server, got %q", addr)
	}

	// 3. Stop 1 of 2 servers -> agent MUST stay running.
	mgr.StopForServer(javaSrv.ID)
	av, err := mgr.GetAgent(agentView.ID)
	if err != nil || av.Status != domain.TunnelStatusRunning {
		t.Fatalf("expected agent to stay running while bedrock server is active, got %+v (err=%v)", av, err)
	}

	// 4. Stop 2nd server -> agent MUST stop.
	mgr.StopForServer(bedrockSrv.ID)
	av, err = mgr.GetAgent(agentView.ID)
	if err != nil || av.Status != domain.TunnelStatusStopped {
		t.Fatalf("expected agent to stop when both servers stopped, got %+v (err=%v)", av, err)
	}

	// 5. DisableForServer calls /tunnels/delete and preserves the agent.
	if err := mgr.DisableForServer(context.Background(), javaSrv.ID); err != nil {
		t.Fatalf("DisableForServer failed: %v", err)
	}
	mu.Lock()
	gotDeleted := append([]string(nil), deletedTunnelIDs...)
	mu.Unlock()
	if len(gotDeleted) != 1 || gotDeleted[0] != "ptun-25565" {
		t.Fatalf("expected /tunnels/delete called for ptun-25565, got %v", gotDeleted)
	}
	if stillAgent, err := store.GetPlayitAgent(agentView.ID); err != nil || stillAgent == nil {
		t.Fatalf("DisableForServer must preserve the Playit agent, got %v (err=%v)", stillAgent, err)
	}
	if javaTuns, _ := store.ListTunnelsByServerID(javaSrv.ID); len(javaTuns) != 0 {
		t.Fatalf("expected java server tunnels deleted, got %d", len(javaTuns))
	}

	// 6. DeleteForServer calls /tunnels/delete and preserves the agent.
	mgr.DeleteForServer(bedrockSrv.ID)
	mu.Lock()
	gotDeleted = append([]string(nil), deletedTunnelIDs...)
	mu.Unlock()
	if len(gotDeleted) != 2 || gotDeleted[1] != "ptun-19132" {
		t.Fatalf("expected DeleteForServer to call /tunnels/delete for ptun-19132, got %v", gotDeleted)
	}
	if stillAgent, err := store.GetPlayitAgent(agentView.ID); err != nil || stillAgent == nil {
		t.Fatalf("DeleteForServer must preserve the Playit agent, got %v (err=%v)", stillAgent, err)
	}

	// 7. DeleteAgent removes agent and any remaining attached tunnels.
	if _, err := mgr.EnableForServer(context.Background(), javaSrv, agentView.ID); err != nil {
		t.Fatalf("re-enable java failed: %v", err)
	}
	if err := mgr.DeleteAgent(agentView.ID); err != nil {
		t.Fatalf("DeleteAgent failed: %v", err)
	}
	if deletedAgent, _ := store.GetPlayitAgent(agentView.ID); deletedAgent != nil {
		t.Fatalf("expected agent deleted from DB, got %+v", deletedAgent)
	}
	if remaining, _ := store.ListTunnelsByAgentID(agentView.ID); len(remaining) != 0 {
		t.Fatalf("expected attached tunnels deleted with agent, got %d", len(remaining))
	}
}
