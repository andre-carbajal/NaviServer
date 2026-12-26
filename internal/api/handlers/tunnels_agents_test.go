package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"naviserver/internal/domain"
	"naviserver/internal/storage"
	"naviserver/internal/tunnel"
)

type noopProcess struct {
	waitCh chan error
	once   sync.Once
}

func newNoopProcess() *noopProcess {
	return &noopProcess{waitCh: make(chan error, 1)}
}

func (p *noopProcess) Stdout() io.ReadCloser { return io.NopCloser(strings.NewReader("agent ready\n")) }
func (p *noopProcess) Stderr() io.ReadCloser { return io.NopCloser(strings.NewReader("")) }
func (p *noopProcess) Wait() error           { return <-p.waitCh }
func (p *noopProcess) Kill() error {
	p.once.Do(func() { p.waitCh <- nil })
	return nil
}

type noopRunner struct{}

func (noopRunner) Start(ctx context.Context, bin string, args []string, env []string) (tunnel.Process, error) {
	return newNoopProcess(), nil
}

func withClaims(r *http.Request, userID, username, role string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), domain.UserContextKey, map[string]string{
		"id":       userID,
		"username": username,
		"role":     role,
	}))
}

func TestPlayitAgentsAndServerBindingHandlers(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "handlers-playit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	store.SetSecretKey("handler-test-secret")

	if err := store.SaveServer(&domain.Server{
		ID:         "srv-1",
		Name:       "Alpha SMP",
		FolderName: "alpha-smp",
		Version:    "1.21.1",
		Loader:     "paper",
		Port:       25565,
		RAM:        2048,
		Status:     "STOPPED",
	}); err != nil {
		t.Fatal(err)
	}

	if err := store.CreateUser(&domain.User{
		ID:       "user-1",
		Username: "alice",
		Password: "pw",
		Role:     "user",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetPermissions([]domain.Permission{
		{UserID: "user-1", ServerID: "srv-1", Permissions: []string{domain.PermConsoleRead}},
	}); err != nil {
		t.Fatal(err)
	}

	var approved bool
	var deletedIDs []string
	var created bool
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
				"data":   map[string]string{"secret_key": "agent-key-secret-123"},
			})
		case "/v1/agents/rundata":
			tunnels := []map[string]any{}
			if created {
				tunnels = append(tunnels, map[string]any{
					"id":              "ptun-alpha",
					"port_type":       "tcp",
					"port_count":      1,
					"tunnel_type":     "minecraft-java",
					"display_address": "alpha-smp.gl.joinmc.link:25565",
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
					"agent_id": "playit-agent-99",
					"permissions": map[string]any{
						"is_self_managed": true,
						"account_status":  "verified",
					},
					"tunnels": tunnels,
				},
			})
		case "/v1/tunnels/create":
			created = true
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "success",
				"data":   map[string]string{"id": "ptun-alpha"},
			})
		case "/tunnels/delete":
			var req struct {
				TunnelID string `json:"tunnel_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			deletedIDs = append(deletedIDs, req.TunnelID)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": nil})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockPlayit.Close()

	tm := tunnel.NewManager(store, 23008)
	tm.SetCommandRunner(noopRunner{})
	tm.SetPlayitClient(&tunnel.PlayitClient{
		APIBase:    mockPlayit.URL,
		WebBase:    "https://playit.gg",
		HTTPClient: mockPlayit.Client(),
	})
	defer func() { _ = tm.Shutdown(context.Background()) }()

	h := &TunnelsHandler{
		BaseHandler: &BaseHandler{
			Store:         store,
			TunnelManager: tm,
		},
	}

	// 1. Claim start.
	rec := httptest.NewRecorder()
	req := withClaims(httptest.NewRequest(http.MethodPost, "/tunnels/agents/claim", nil), "admin-1", "admin", "admin")
	h.HandleStartPlayitAgentClaim(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on claim start, got %d: %s", rec.Code, rec.Body.String())
	}
	var session tunnel.PlayitClaimSession
	_ = json.Unmarshal(rec.Body.Bytes(), &session)
	if session.Code == "" {
		t.Fatalf("expected non-empty claim code, got %+v", session)
	}

	// 2. Claim poll (pending).
	pollBody, _ := json.Marshal(map[string]string{"code": session.Code, "name": "Main Agent"})
	rec = httptest.NewRecorder()
	req = withClaims(httptest.NewRequest(http.MethodPost, "/tunnels/agents/claim/poll", bytes.NewReader(pollBody)), "admin-1", "admin", "admin")
	h.HandlePollPlayitAgentClaim(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"linked":false`) {
		t.Fatalf("expected pending poll response, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Claim poll (approved).
	approved = true
	rec = httptest.NewRecorder()
	req = withClaims(httptest.NewRequest(http.MethodPost, "/tunnels/agents/claim/poll", bytes.NewReader(pollBody)), "admin-1", "admin", "admin")
	h.HandlePollPlayitAgentClaim(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on approved poll, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "agent-key-secret-123") {
		t.Fatal("agent secret must never leak in API response")
	}
	var pollResp struct {
		Status string                 `json:"status"`
		Linked bool                   `json:"linked"`
		Agent  domain.PlayitAgentView `json:"agent"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pollResp)
	if !pollResp.Linked || pollResp.Agent.PlayitAgentID != "playit-agent-99" || !pollResp.Agent.HasSecret {
		t.Fatalf("unexpected approved agent poll response: %+v", pollResp)
	}
	agentID := pollResp.Agent.ID

	// 4. List agents (non-admin user allowed).
	rec = httptest.NewRecorder()
	req = withClaims(httptest.NewRequest(http.MethodGet, "/tunnels/agents", nil), "user-1", "alice", "user")
	h.HandleListPlayitAgents(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 listing agents, got %d", rec.Code)
	}
	var listResp struct {
		Agents []domain.PlayitAgentView `json:"agents"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if len(listResp.Agents) != 1 || listResp.Agents[0].ID != agentID {
		t.Fatalf("unexpected agent list: %+v", listResp)
	}

	// 5. Enable Playit on server: forbidden for user with only console.read.
	enableBody, _ := json.Marshal(map[string]string{"agent_id": agentID})
	rec = httptest.NewRecorder()
	req = withClaims(httptest.NewRequest(http.MethodPost, "/servers/srv-1/playit", bytes.NewReader(enableBody)), "user-1", "alice", "user")
	req.SetPathValue("id", "srv-1")
	h.HandleEnableServerPlayit(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for user without settings.edit/power.control, got %d", rec.Code)
	}

	// Grant PermSettingsEdit and retry -> 201 Created.
	if err := store.SetPermissions([]domain.Permission{
		{UserID: "user-1", ServerID: "srv-1", Permissions: []string{domain.PermSettingsEdit}},
	}); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req = withClaims(httptest.NewRequest(http.MethodPost, "/servers/srv-1/playit", bytes.NewReader(enableBody)), "user-1", "alice", "user")
	req.SetPathValue("id", "srv-1")
	h.HandleEnableServerPlayit(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 enabling server playit, got %d: %s", rec.Code, rec.Body.String())
	}
	var enableResp struct {
		Tunnel domain.TunnelView `json:"tunnel"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &enableResp)
	if enableResp.Tunnel.AgentID == nil || *enableResp.Tunnel.AgentID != agentID || enableResp.Tunnel.PublicAddress != "alpha-smp.gl.joinmc.link" {
		t.Fatalf("unexpected enabled tunnel view: %+v", enableResp.Tunnel)
	}

	// 6. Agent logs endpoint.
	rec = httptest.NewRecorder()
	req = withClaims(httptest.NewRequest(http.MethodGet, "/tunnels/agents/"+agentID+"/logs", nil), "admin-1", "admin", "admin")
	req.SetPathValue("id", agentID)
	h.HandleGetPlayitAgentLogs(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 getting agent logs, got %d", rec.Code)
	}

	// 7. Disable Playit on server -> calls /tunnels/delete and keeps agent.
	rec = httptest.NewRecorder()
	req = withClaims(httptest.NewRequest(http.MethodDelete, "/servers/srv-1/playit", nil), "user-1", "alice", "user")
	req.SetPathValue("id", "srv-1")
	h.HandleDisableServerPlayit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 disabling server playit, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(deletedIDs) != 1 || deletedIDs[0] != "ptun-alpha" {
		t.Fatalf("expected /tunnels/delete called for ptun-alpha, got %v", deletedIDs)
	}
	if still, _ := store.GetPlayitAgent(agentID); still == nil {
		t.Fatal("agent must still exist after disabling server playit")
	}

	// 8. Delete agent endpoint.
	rec = httptest.NewRecorder()
	req = withClaims(httptest.NewRequest(http.MethodDelete, "/tunnels/agents/"+agentID, nil), "admin-1", "admin", "admin")
	req.SetPathValue("id", agentID)
	h.HandleDeletePlayitAgent(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting agent, got %d: %s", rec.Code, rec.Body.String())
	}
	if gone, _ := store.GetPlayitAgent(agentID); gone != nil {
		t.Fatal("expected agent deleted")
	}
}
