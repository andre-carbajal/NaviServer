package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"naviserver/internal/backup"
	"naviserver/internal/config"
	"naviserver/internal/domain"
	"naviserver/internal/runner"
	"naviserver/internal/scheduler"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"naviserver/internal/webhooks"
	"naviserver/internal/ws"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

func setupPhase2TestAPI(t *testing.T) (*Server, http.Handler, *storage.GormStore, string, string) {
	t.Helper()

	root := t.TempDir()
	serversDir := filepath.Join(root, "servers")
	backupsDir := filepath.Join(root, "backups")
	_ = os.MkdirAll(serversDir, 0o755)
	_ = os.MkdirAll(backupsDir, 0o755)

	store, err := storage.NewGormStore(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	cfg := &config.Config{
		JWTSecret:   "phase2-test-secret",
		ServersPath: serversDir,
		BackupsPath: backupsDir,
	}

	hubMgr := ws.NewHubManager(100)
	srvMgr := server.NewManager(serversDir, store)
	sup := runner.NewSupervisor(store, hubMgr, serversDir)
	bkpMgr := backup.NewManager(serversDir, backupsDir, store)
	bkpMgr.OnlineBackupSettleDelay = 0
	whDisp := webhooks.NewDispatcher(store)
	whDisp.SetBackoffBase(time.Millisecond)
	sched := scheduler.NewScheduler(store, sup, bkpMgr)

	apiSrv := NewAPIServer(srvMgr, sup, store, hubMgr, bkpMgr, nil, cfg)
	apiSrv.Scheduler = sched
	apiSrv.Webhooks = whDisp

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
	user := &domain.User{ID: "user-1", Username: "operator", Password: string(hash), Role: "user"}
	if err := store.CreateUser(admin); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateUser(user); err != nil {
		t.Fatal(err)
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
	return apiSrv, httpSrv.Handler, store, makeToken(admin), makeToken(user)
}

func doJSONReq(t *testing.T, handler http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestPhase2SchedulesCRUDRunAndRBAC(t *testing.T) {
	_, handler, store, adminToken, userToken := setupPhase2TestAPI(t)

	// User without schedules.manage is forbidden
	rec := doJSONReq(t, handler, http.MethodGet, "/servers/srv-1/schedules", userToken, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for user without schedules.manage, got %d", rec.Code)
	}

	// Grant schedules.manage to operator
	if err := store.SetPermissions([]domain.Permission{{
		UserID:      "user-1",
		ServerID:    "srv-1",
		Permissions: []string{domain.PermSchedulesManage},
	}}); err != nil {
		t.Fatal(err)
	}

	// Create schedule as operator
	createRec := doJSONReq(t, handler, http.MethodPost, "/servers/srv-1/schedules", userToken, map[string]any{
		"name":             "Hourly Say",
		"cron_expression":  "@hourly",
		"enabled":          true,
		"only_when_online": true,
		"tasks": []map[string]any{
			{"sequence_order": 0, "action": "send_command", "payload": "say hello", "continue_on_failure": false},
		},
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating schedule, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Schedule domain.Schedule `json:"schedule"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResp); err != nil {
		t.Fatal(err)
	}
	schedID := createResp.Schedule.ID
	if schedID == "" || createResp.Schedule.NextRunAt == nil || len(createResp.Schedule.Tasks) != 1 {
		t.Fatalf("unexpected created schedule: %+v", createResp.Schedule)
	}

	// List schedules
	listRec := doJSONReq(t, handler, http.MethodGet, "/servers/srv-1/schedules", userToken, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200 listing schedules, got %d", listRec.Code)
	}

	// Update schedule
	updRec := doJSONReq(t, handler, http.MethodPut, "/servers/srv-1/schedules/"+schedID, adminToken, map[string]any{
		"name":             "Daily Say",
		"cron_expression":  "@daily",
		"enabled":          true,
		"only_when_online": true,
		"tasks": []map[string]any{
			{"sequence_order": 0, "action": "delay", "payload": "0"},
		},
	})
	if updRec.Code != http.StatusOK {
		t.Fatalf("expected 200 updating schedule, got %d: %s", updRec.Code, updRec.Body.String())
	}

	// Trigger manual run -> 202
	runRec := doJSONReq(t, handler, http.MethodPost, "/servers/srv-1/schedules/"+schedID+"/run", userToken, nil)
	if runRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 running schedule, got %d: %s", runRec.Code, runRec.Body.String())
	}
	time.Sleep(50 * time.Millisecond)

	// List runs
	runsRec := doJSONReq(t, handler, http.MethodGet, "/servers/srv-1/schedules/"+schedID+"/runs", userToken, nil)
	if runsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 listing runs, got %d", runsRec.Code)
	}
	var runsResp struct {
		Runs []domain.ScheduleRun `json:"runs"`
	}
	_ = json.Unmarshal(runsRec.Body.Bytes(), &runsResp)
	if len(runsResp.Runs) != 1 || runsResp.Runs[0].Status != domain.ScheduleStatusSkipped {
		t.Fatalf("expected 1 skipped run (only_when_online on stopped server), got %+v", runsResp.Runs)
	}

	// Delete schedule
	delRec := doJSONReq(t, handler, http.MethodDelete, "/servers/srv-1/schedules/"+schedID, userToken, nil)
	if delRec.Code != http.StatusOK || !strings.Contains(delRec.Body.String(), `"deleted":true`) {
		t.Fatalf("expected deleted:true, got %d: %s", delRec.Code, delRec.Body.String())
	}
}

func TestPhase2BackupStorageSettingsAndSecretRedaction(t *testing.T) {
	_, handler, _, adminToken, userToken := setupPhase2TestAPI(t)

	// Non-admin forbidden
	if rec := doJSONReq(t, handler, http.MethodGet, "/settings/backup-storage", userToken, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin, got %d", rec.Code)
	}

	// Default is local
	getRec := doJSONReq(t, handler, http.MethodGet, "/settings/backup-storage", adminToken, nil)
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", getRec.Code)
	}
	if !strings.Contains(getRec.Body.String(), `"provider":"local"`) {
		t.Fatalf("expected local provider, got %s", getRec.Body.String())
	}

	// Test local connectivity (empty body uses saved config)
	testRec := doJSONReq(t, handler, http.MethodPost, "/settings/backup-storage/test", adminToken, nil)
	if testRec.Code != http.StatusOK || !strings.Contains(testRec.Body.String(), `"ok":true`) {
		t.Fatalf("expected ok:true for local test, got %d: %s", testRec.Code, testRec.Body.String())
	}

	// Test unsaved invalid S3 config body while saved provider is still local -> must return ok:false
	invalidS3Test := doJSONReq(t, handler, http.MethodPost, "/settings/backup-storage/test", adminToken, map[string]any{
		"provider":          "s3",
		"endpoint":          "http://127.0.0.1:1",
		"region":            "us-east-1",
		"bucket":            "unsaved-bucket",
		"access_key_id":     "BAD",
		"secret_access_key": "BAD_SECRET",
		"use_path_style":    true,
	})
	if invalidS3Test.Code != http.StatusOK || !strings.Contains(invalidS3Test.Body.String(), `"ok":false`) {
		t.Fatalf("expected ok:false for unsaved invalid S3 config, got %d: %s", invalidS3Test.Code, invalidS3Test.Body.String())
	}

	// Test unsaved valid S3 config body against httptest mock S3 server -> must return ok:true
	mockS3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			http.Error(w, "missing sigv4", http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<ListBucketResult></ListBucketResult>`))
	}))
	defer mockS3.Close()

	validS3Test := doJSONReq(t, handler, http.MethodPost, "/settings/backup-storage/test", adminToken, map[string]any{
		"provider":          "s3",
		"endpoint":          mockS3.URL,
		"region":            "us-east-1",
		"bucket":            "unsaved-bucket",
		"access_key_id":     "AKIA_UNSAVED",
		"secret_access_key": "SECRET_UNSAVED",
		"use_path_style":    true,
	})
	if validS3Test.Code != http.StatusOK || !strings.Contains(validS3Test.Body.String(), `"ok":true`) {
		t.Fatalf("expected ok:true for unsaved valid S3 config, got %d: %s", validS3Test.Code, validS3Test.Body.String())
	}

	// Update to S3 with secret
	putRec := doJSONReq(t, handler, http.MethodPut, "/settings/backup-storage", adminToken, map[string]any{
		"provider":          "s3",
		"endpoint":          mockS3.URL,
		"region":            "us-east-1",
		"bucket":            "my-bucket",
		"prefix":            "backups",
		"access_key_id":     "AKIA123",
		"secret_access_key": "VERY_SECRET_VALUE",
		"use_path_style":    true,
	})
	if putRec.Code != http.StatusOK {
		t.Fatalf("expected 200 updating backup storage, got %d: %s", putRec.Code, putRec.Body.String())
	}
	if strings.Contains(putRec.Body.String(), "VERY_SECRET_VALUE") {
		t.Fatal("raw secret_access_key leaked in PUT response")
	}
	if !strings.Contains(putRec.Body.String(), `"has_secret_key":true`) {
		t.Fatalf("expected has_secret_key:true, got %s", putRec.Body.String())
	}

	// Test unsaved S3 config with omitted secret_access_key reuses stored secret
	reuseSecretTest := doJSONReq(t, handler, http.MethodPost, "/settings/backup-storage/test", adminToken, map[string]any{
		"provider":       "s3",
		"endpoint":       mockS3.URL,
		"region":         "us-east-1",
		"bucket":         "my-bucket",
		"access_key_id":  "AKIA123",
		"use_path_style": true,
	})
	if reuseSecretTest.Code != http.StatusOK || !strings.Contains(reuseSecretTest.Body.String(), `"ok":true`) {
		t.Fatalf("expected ok:true reusing stored secret, got %d: %s", reuseSecretTest.Code, reuseSecretTest.Body.String())
	}

	// PUT without secret_access_key preserves existing secret
	putRec2 := doJSONReq(t, handler, http.MethodPut, "/settings/backup-storage", adminToken, map[string]any{
		"provider":       "s3",
		"endpoint":       "https://s3.example.com",
		"region":         "eu-west-1",
		"bucket":         "my-bucket",
		"prefix":         "backups-v2",
		"access_key_id":  "AKIA123",
		"use_path_style": true,
	})
	if putRec2.Code != http.StatusOK || !strings.Contains(putRec2.Body.String(), `"has_secret_key":true`) {
		t.Fatalf("expected preserved secret, got %d: %s", putRec2.Code, putRec2.Body.String())
	}
}

func TestPhase2WebhooksGlobalServerScopedAndRBAC(t *testing.T) {
	apiSrv, handler, store, adminToken, userToken := setupPhase2TestAPI(t)

	targetHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	apiSrv.Webhooks.SetResolverAndTransport(
		phase2Resolver{"hooks.example.test": {"93.184.216.34"}},
		phase2RoundTrip(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			targetHandler.ServeHTTP(rec, req)
			return rec.Result(), nil
		}),
	)

	// SSRF private/loopback target must be rejected
	if rec := doJSONReq(t, handler, http.MethodPost, "/webhooks", adminToken, map[string]any{
		"name":   "Blocked SSRF",
		"url":    "http://127.0.0.1:8080/hook",
		"format": "json",
		"events": []string{domain.WebhookEventAuthLoginFailed},
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting private webhook URL, got %d: %s", rec.Code, rec.Body.String())
	}

	// Global webhooks are admin-only
	if rec := doJSONReq(t, handler, http.MethodGet, "/webhooks", userToken, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin on /webhooks, got %d", rec.Code)
	}

	// Admin creates global webhook with secret
	createGlobal := doJSONReq(t, handler, http.MethodPost, "/webhooks", adminToken, map[string]any{
		"name":    "Global Alerts",
		"url":     "https://hooks.example.test/global",
		"format":  "json",
		"events":  []string{domain.WebhookEventAuthLoginFailed, domain.WebhookEventServerCrashed},
		"enabled": true,
		"secret":  "webhook-secret-xyz",
	})
	if createGlobal.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating global webhook, got %d: %s", createGlobal.Code, createGlobal.Body.String())
	}
	if strings.Contains(createGlobal.Body.String(), "webhook-secret-xyz") {
		t.Fatal("raw webhook secret leaked in response")
	}
	var globalResp struct {
		Webhook domain.Webhook `json:"webhook"`
	}
	_ = json.Unmarshal(createGlobal.Body.Bytes(), &globalResp)
	if !globalResp.Webhook.HasSecret {
		t.Fatalf("expected has_secret=true, got %+v", globalResp.Webhook)
	}

	// Test global webhook & check deliveries
	testGlobal := doJSONReq(t, handler, http.MethodPost, "/webhooks/"+globalResp.Webhook.ID+"/test", adminToken, nil)
	if testGlobal.Code != http.StatusOK || !strings.Contains(testGlobal.Body.String(), `"success":true`) {
		t.Fatalf("expected successful test delivery, got %d: %s", testGlobal.Code, testGlobal.Body.String())
	}
	delivRec := doJSONReq(t, handler, http.MethodGet, "/webhooks/"+globalResp.Webhook.ID+"/deliveries", adminToken, nil)
	if delivRec.Code != http.StatusOK || !strings.Contains(delivRec.Body.String(), `"webhook.test"`) {
		t.Fatalf("expected recorded test delivery, got %d: %s", delivRec.Code, delivRec.Body.String())
	}

	// Server-scoped webhooks require settings.edit (or admin)
	if rec := doJSONReq(t, handler, http.MethodGet, "/servers/srv-1/webhooks", userToken, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without settings.edit, got %d", rec.Code)
	}
	if err := store.SetPermissions([]domain.Permission{{
		UserID:      "user-1",
		ServerID:    "srv-1",
		Permissions: []string{domain.PermSettingsEdit},
	}}); err != nil {
		t.Fatal(err)
	}
	createSrv := doJSONReq(t, handler, http.MethodPost, "/servers/srv-1/webhooks", userToken, map[string]any{
		"name":    "Discord Alerts",
		"url":     "https://hooks.example.test/discord",
		"format":  "discord",
		"events":  []string{domain.WebhookEventBackupCompleted},
		"enabled": true,
	})
	if createSrv.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating server webhook, got %d: %s", createSrv.Code, createSrv.Body.String())
	}
	var srvHookResp struct {
		Webhook domain.Webhook `json:"webhook"`
	}
	_ = json.Unmarshal(createSrv.Body.Bytes(), &srvHookResp)

	// Delete server webhook
	delSrv := doJSONReq(t, handler, http.MethodDelete, "/servers/srv-1/webhooks/"+srvHookResp.Webhook.ID, userToken, nil)
	if delSrv.Code != http.StatusOK || !strings.Contains(delSrv.Body.String(), `"deleted":true`) {
		t.Fatalf("expected deleted:true, got %d: %s", delSrv.Code, delSrv.Body.String())
	}

	_ = context.Background()
}

type phase2Resolver map[string][]string

func (r phase2Resolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	ips := r[host]
	out := make([]net.IPAddr, 0, len(ips))
	for _, ip := range ips {
		out = append(out, net.IPAddr{IP: net.ParseIP(ip)})
	}
	return out, nil
}

type phase2RoundTrip func(*http.Request) (*http.Response, error)

func (f phase2RoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
