package api

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"naviserver/internal/audit"
	"naviserver/internal/backup"
	"naviserver/internal/config"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/runner"
	"naviserver/internal/server"
	"naviserver/internal/sftp"
	"naviserver/internal/storage"
	"naviserver/internal/tunnel"
	"naviserver/internal/ws"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"
)

type apiMockTunnelProc struct {
	stdoutR *io.PipeReader
	stdoutW *io.PipeWriter
	stderrR *io.PipeReader
	stderrW *io.PipeWriter
	waitCh  chan error
	once    sync.Once
}

func newAPIMockTunnelProc() *apiMockTunnelProc {
	sr, sw := io.Pipe()
	er, ew := io.Pipe()
	return &apiMockTunnelProc{
		stdoutR: sr,
		stdoutW: sw,
		stderrR: er,
		stderrW: ew,
		waitCh:  make(chan error, 1),
	}
}

func (p *apiMockTunnelProc) Stdout() io.ReadCloser { return p.stdoutR }
func (p *apiMockTunnelProc) Stderr() io.ReadCloser { return p.stderrR }
func (p *apiMockTunnelProc) Wait() error           { return <-p.waitCh }
func (p *apiMockTunnelProc) Kill() error {
	p.once.Do(func() {
		_ = p.stdoutW.Close()
		_ = p.stderrW.Close()
		p.waitCh <- errors.New("killed")
	})
	return nil
}

type apiMockTunnelRunner struct {
	mu    sync.Mutex
	procs []*apiMockTunnelProc
}

func (r *apiMockTunnelRunner) Start(ctx context.Context, bin string, args []string, env []string) (tunnel.Process, error) {
	p := newAPIMockTunnelProc()
	r.mu.Lock()
	r.procs = append(r.procs, p)
	r.mu.Unlock()
	go func() {
		_, _ = fmt.Fprintln(p.stdoutW, "tunnel started")
		_, _ = fmt.Fprintln(p.stderrW, "public-srv.gl.joinmc.link")
	}()
	return p, nil
}

func genAuthorizedKey(t *testing.T) (string, string) {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))), ssh.FingerprintSHA256(sshPub)
}

func setupPhase4TestAPI(t *testing.T) (*Server, http.Handler, *storage.GormStore, string, string, string) {
	t.Helper()

	root := t.TempDir()
	serversDir := filepath.Join(root, "servers")
	backupsDir := filepath.Join(root, "backups")
	configDir := filepath.Join(root, "config")
	_ = os.MkdirAll(filepath.Join(serversDir, "alpha"), 0o755)
	_ = os.MkdirAll(backupsDir, 0o755)

	store, err := storage.NewGormStore(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	store.SetSecretKey("phase4-test-secret")
	t.Cleanup(func() { _ = store.Close() })

	cfg := &config.Config{
		JWTSecret:   "phase4-test-secret",
		ServersPath: serversDir,
		BackupsPath: backupsDir,
		API:         config.APIConfig{Host: "127.0.0.1", Port: 23008},
	}

	hubMgr := ws.NewHubManager(100)
	srvMgr := server.NewManager(serversDir, store)
	sup := runner.NewSupervisor(store, hubMgr, serversDir)
	bkpMgr := backup.NewManager(serversDir, backupsDir, store)

	auditLogger := audit.NewLogger(store, false)
	sftpSrv, err := sftp.NewServer(store, serversDir, configDir, auditLogger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sftpSrv.Stop() })

	tunnelMgr := tunnel.NewManager(store, cfg.API.Port)
	tunnelMgr.SetServersPath(serversDir)
	tunnelMgr.SetCommandRunner(&apiMockTunnelRunner{})
	t.Cleanup(func() { _ = tunnelMgr.Shutdown(context.Background()) })

	sup.BeforeStart = func(srv *domain.Server) {
		tunnelMgr.SyncServerForActiveTunnel(srv)
	}

	apiSrv := NewAPIServer(srvMgr, sup, store, hubMgr, bkpMgr, nil, cfg)
	apiSrv.SFTPServer = sftpSrv
	apiSrv.TunnelManager = tunnelMgr

	srv := &domain.Server{
		ID:         "srv-1",
		Name:       "Alpha",
		FolderName: "alpha",
		Version:    "1.21.1",
		Port:       25565,
		Status:     "STOPPED",
		CreatedAt:  time.Now().UTC(),
	}
	if err := store.SaveServer(srv); err != nil {
		t.Fatal(err)
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	admin := &domain.User{ID: "admin-1", Username: "admin", Password: string(hash), Role: "admin"}
	userA := &domain.User{ID: "user-a", Username: "alice", Password: string(hash), Role: "user"}
	userB := &domain.User{ID: "user-b", Username: "bob", Password: string(hash), Role: "user"}
	for _, u := range []*domain.User{admin, userA, userB} {
		if err := store.CreateUser(u); err != nil {
			t.Fatal(err)
		}
	}

	makeToken := func(u *domain.User) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"user_id":  u.ID,
			"username": u.Username,
			"role":     u.Role,
			"exp":      time.Now().Add(time.Hour).Unix(),
		})
		s, err := tok.SignedString([]byte(cfg.JWTSecret))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	httpSrv := apiSrv.CreateHTTPServer(":0")
	return apiSrv, httpSrv.Handler, store, makeToken(admin), makeToken(userA), makeToken(userB)
}

func TestPhase4SSHKeysCRUDAndOwnership(t *testing.T) {
	_, handler, store, _, tokenA, tokenB := setupPhase4TestAPI(t)

	pubKey, expectedFP := genAuthorizedKey(t)

	// Invalid key rejected with 400.
	rec := doJSONReq(t, handler, http.MethodPost, "/auth/ssh-keys", tokenA, map[string]any{
		"name":       "bad",
		"public_key": "not-an-ssh-key",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid key, got %d: %s", rec.Code, rec.Body.String())
	}

	// Valid key created with 201 and SHA-256 fingerprint.
	rec = doJSONReq(t, handler, http.MethodPost, "/auth/ssh-keys", tokenA, map[string]any{
		"name":       "alice-laptop",
		"public_key": pubKey,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var createResp struct {
		SSHKey domain.UserSSHKey `json:"ssh_key"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createResp); err != nil {
		t.Fatal(err)
	}
	if createResp.SSHKey.Fingerprint != expectedFP {
		t.Fatalf("expected fingerprint %s, got %s", expectedFP, createResp.SSHKey.Fingerprint)
	}

	// Duplicate key rejected with 409.
	rec = doJSONReq(t, handler, http.MethodPost, "/auth/ssh-keys", tokenA, map[string]any{
		"name":       "alice-dup",
		"public_key": pubKey,
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate key, got %d: %s", rec.Code, rec.Body.String())
	}

	// Ownership isolation: user B sees empty list and gets 403 deleting user A's key.
	rec = doJSONReq(t, handler, http.MethodGet, "/auth/ssh-keys", tokenB, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var listB struct {
		SSHKeys []domain.UserSSHKey `json:"ssh_keys"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listB)
	if len(listB.SSHKeys) != 0 {
		t.Fatalf("expected 0 keys for user B, got %d", len(listB.SSHKeys))
	}

	rec = doJSONReq(t, handler, http.MethodDelete, "/auth/ssh-keys/"+createResp.SSHKey.ID, tokenB, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 deleting another user's key, got %d", rec.Code)
	}

	// User A lists and deletes own key.
	rec = doJSONReq(t, handler, http.MethodGet, "/auth/ssh-keys", tokenA, nil)
	var listA struct {
		SSHKeys []domain.UserSSHKey `json:"ssh_keys"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listA)
	if len(listA.SSHKeys) != 1 || listA.SSHKeys[0].ID != createResp.SSHKey.ID {
		t.Fatalf("expected 1 key for user A, got %+v", listA.SSHKeys)
	}

	rec = doJSONReq(t, handler, http.MethodDelete, "/auth/ssh-keys/"+createResp.SSHKey.ID, tokenA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete, got %d: %s", rec.Code, rec.Body.String())
	}

	// Audit logs recorded.
	createLogs, _, _ := store.ListActivityLogs(audit.Filter{Action: "ssh_key.create"})
	deleteLogs, _, _ := store.ListActivityLogs(audit.Filter{Action: "ssh_key.delete"})
	if len(createLogs) != 1 || len(deleteLogs) != 1 {
		t.Fatalf("expected ssh_key.create and ssh_key.delete audit logs, got create=%d delete=%d", len(createLogs), len(deleteLogs))
	}
}

func TestPhase4SFTPSettingsAndServerInfoAPI(t *testing.T) {
	_, handler, store, adminTok, aliceTok, _ := setupPhase4TestAPI(t)

	// Non-admin blocked on /settings/sftp.
	rec := doJSONReq(t, handler, http.MethodGet, "/settings/sftp", aliceTok, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin on /settings/sftp, got %d", rec.Code)
	}

	// Admin gets initial disabled status.
	rec = doJSONReq(t, handler, http.MethodGet, "/settings/sftp", adminTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var st sftp.Status
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.Enabled || st.Running || !strings.HasPrefix(st.HostFingerprint, "SHA256:") {
		t.Fatalf("unexpected initial sftp status: %+v", st)
	}

	// Enable SFTP on an ephemeral high port on 127.0.0.1.
	rec = doJSONReq(t, handler, http.MethodPut, "/settings/sftp", adminTok, map[string]any{
		"enabled":      true,
		"bind_address": "127.0.0.1",
		"port":         22022,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 enabling sftp, got %d: %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !st.Enabled || !st.Running || st.Port != 22022 {
		t.Fatalf("expected running sftp on 22022, got %+v", st)
	}

	// Alice without files.read is forbidden on /servers/srv-1/sftp-info.
	rec = doJSONReq(t, handler, http.MethodGet, "/servers/srv-1/sftp-info", aliceTok, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for alice without files.read, got %d", rec.Code)
	}

	// Grant Alice files.read only -> allowed with can_write=false.
	if err := store.SetPermissions([]domain.Permission{
		{UserID: "user-a", ServerID: "srv-1", Permissions: []string{domain.PermFilesRead}},
	}); err != nil {
		t.Fatal(err)
	}
	rec = doJSONReq(t, handler, http.MethodGet, "/servers/srv-1/sftp-info", aliceTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for alice with files.read, got %d: %s", rec.Code, rec.Body.String())
	}
	var info map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	if info["username"] != "alice.srv-1" || info["can_write"] != false || info["enabled"] != true {
		t.Fatalf("unexpected sftp-info: %+v", info)
	}

	// Disable SFTP cleanly.
	rec = doJSONReq(t, handler, http.MethodPut, "/settings/sftp", adminTok, map[string]any{
		"enabled":      false,
		"bind_address": "127.0.0.1",
		"port":         22022,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 disabling sftp, got %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.Enabled || st.Running {
		t.Fatalf("expected sftp stopped, got %+v", st)
	}
}

func TestPhase4LegacyEndpointsRemoved(t *testing.T) {
	_, handler, _, adminTok, _, _ := setupPhase4TestAPI(t)

	legacyRoutes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/tunnels"},
		{http.MethodPost, "/tunnels"},
		{http.MethodPut, "/tunnels/some-id"},
		{http.MethodDelete, "/tunnels/some-id"},
		{http.MethodPost, "/tunnels/some-id/start"},
		{http.MethodPost, "/tunnels/some-id/stop"},
		{http.MethodGet, "/tunnels/some-id/logs"},
		{http.MethodPost, "/tunnels/playit/claim"},
		{http.MethodPost, "/tunnels/playit/claim/poll"},
		{http.MethodGet, "/loaders"},
		{http.MethodGet, "/loaders/vanilla/versions"},
		{http.MethodGet, "/loaders/vanilla/metadata"},
		{http.MethodPost, "/servers"},
		{http.MethodPost, "/servers/srv-1/eula"},
	}
	for _, tc := range legacyRoutes {
		rec := doJSONReq(t, handler, tc.method, tc.path, adminTok, map[string]any{})
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("legacy route %s %s expected 404/405, got %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestPhase4PlayitAgentClaimAndServerRBAC(t *testing.T) {
	apiSrv, handler, store, adminTok, aliceTok, _ := setupPhase4TestAPI(t)

	approved := false
	mockPlayit := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/claim/setup":
			state := tunnel.PlayitClaimWaitingUser
			if approved {
				state = tunnel.PlayitClaimUserAccepted
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": state})
		case "/claim/exchange":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "success",
				"data":   map[string]string{"secret_key": "playit-exchanged-secret"},
			})
		case "/v1/agents/rundata":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "success",
				"data": map[string]any{
					"agent_id": "agent-1",
					"permissions": map[string]any{
						"is_self_managed": true,
						"account_status":  "verified",
					},
					"tunnels": []map[string]any{
						{
							"id":              "ptun-1",
							"port_type":       "tcp",
							"port_count":      1,
							"tunnel_type":     "minecraft-java",
							"display_address": "alpha.gl.joinmc.link:25565",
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
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockPlayit.Close()

	apiSrv.TunnelManager.SetPlayitClient(&tunnel.PlayitClient{
		APIBase:    mockPlayit.URL,
		WebBase:    "https://playit.gg",
		HTTPClient: mockPlayit.Client(),
	})

	// Non-admin rejected on Playit agent claim.
	rec := doJSONReq(t, handler, http.MethodPost, "/tunnels/agents/claim", aliceTok, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin on agent claim, got %d", rec.Code)
	}

	// Status endpoint works for admin.
	rec = doJSONReq(t, handler, http.MethodGet, "/tunnels/playit/status", adminTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on playit status, got %d", rec.Code)
	}

	// Start agent claim session.
	rec = doJSONReq(t, handler, http.MethodPost, "/tunnels/agents/claim", adminTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 starting playit agent claim, got %d: %s", rec.Code, rec.Body.String())
	}
	var session tunnel.PlayitClaimSession
	_ = json.Unmarshal(rec.Body.Bytes(), &session)
	if session.Code == "" || !strings.HasPrefix(session.ClaimURL, "https://playit.gg/claim/") {
		t.Fatalf("unexpected playit claim session: %+v", session)
	}

	// Poll before approval -> linked=false.
	rec = doJSONReq(t, handler, http.MethodPost, "/tunnels/agents/claim/poll", adminTok, map[string]any{
		"code": session.Code,
		"name": "Alpha Agent",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 polling pending claim, got %d", rec.Code)
	}
	var pendingResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &pendingResp)
	if pendingResp["linked"] != false || pendingResp["status"] != tunnel.PlayitClaimWaitingUser {
		t.Fatalf("unexpected pending poll response: %+v", pendingResp)
	}

	// Approve in browser -> poll exchanges key, creates agent, redacts raw secret.
	approved = true
	rec = doJSONReq(t, handler, http.MethodPost, "/tunnels/agents/claim/poll", adminTok, map[string]any{
		"code": session.Code,
		"name": "Alpha Agent",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 polling approved claim, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "playit-exchanged-secret") {
		t.Fatal("exchanged Playit secret key must never leak in API response")
	}

	// GET /servers/{id}/tunnels RBAC: Alice blocked without permission, allowed with console.read.
	rec = doJSONReq(t, handler, http.MethodGet, "/servers/srv-1/tunnels", aliceTok, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for alice without console.read/settings.edit, got %d", rec.Code)
	}
	if err := store.SetPermissions([]domain.Permission{
		{UserID: "user-a", ServerID: "srv-1", Permissions: []string{domain.PermConsoleRead}},
	}); err != nil {
		t.Fatal(err)
	}
	rec = doJSONReq(t, handler, http.MethodGet, "/servers/srv-1/tunnels", aliceTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for alice with console.read, got %d", rec.Code)
	}
}

type recordingTunnelHook struct {
	syncCalls int
}

func (r *recordingTunnelHook) DescribeServerTunnel(_ context.Context, srv *domain.Server) (sdk.TunnelDescriptor, bool) {
	return sdk.TunnelDescriptor{Supported: true, Protocol: "both", LocalPort: srv.Port}, true
}

func (r *recordingTunnelHook) SyncServerTunnel(_ context.Context, _ *domain.Server, _ string, _ bool, _ string, _ int) error {
	r.syncCalls++
	return nil
}

func TestPhase4SupervisorBeforeStartHookAndRestartWiring(t *testing.T) {
	apiSrv, _, store, _, _, _ := setupPhase4TestAPI(t)
	pluginMgr, err := plugins.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	apiSrv.Supervisor.Plugins = pluginMgr

	hook := &recordingTunnelHook{}
	apiSrv.TunnelManager.SetPluginHook(hook)

	srv := &domain.Server{
		ID:         "srv-hook",
		Name:       "Hook Server",
		FolderName: "hook-server",
		PluginID:   "game-plugin",
		Port:       19132,
		Status:     "STOPPED",
		CreatedAt:  time.Now().UTC(),
	}
	if err := store.SaveServer(srv); err != nil {
		t.Fatal(err)
	}

	srvID := srv.ID
	if err := store.CreateTunnel(&domain.Tunnel{
		Name:      "Game Playit",
		Provider:  domain.TunnelProviderPlayit,
		ServerID:  &srvID,
		LocalPort: 19132,
		Enabled:   true,
		Secret:    "secret-key",
	}); err != nil {
		t.Fatal(err)
	}

	_ = apiSrv.Supervisor.StartServer(srv.ID)
	if hook.syncCalls != 1 {
		t.Fatalf("expected plugin tunnel sync called once on StartServer, got %d", hook.syncCalls)
	}
	_ = apiSrv.Supervisor.RestartServer(srv.ID)
	if hook.syncCalls != 2 {
		t.Fatalf("expected plugin tunnel sync called again on RestartServer, got %d", hook.syncCalls)
	}
}
