package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"naviserver/internal/auth"
	"naviserver/internal/config"
	"naviserver/internal/domain"
	"naviserver/internal/server"
	"naviserver/internal/storage"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

func newPhase1TestServer(t *testing.T, rlCfg *RateLimitConfig) (*Server, *storage.GormStore, http.Handler) {
	t.Helper()

	root := t.TempDir()
	dbPath := filepath.Join(root, "phase1.db")
	store, err := storage.NewGormStore(dbPath)
	if err != nil {
		t.Fatalf("NewGormStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	cfg := &config.Config{
		ServersPath:  filepath.Join(root, "servers"),
		BackupsPath:  filepath.Join(root, "backups"),
		RuntimesPath: filepath.Join(root, "runtimes"),
		DatabasePath: dbPath,
		JWTSecret:    "phase1-test-secret",
		CLIToken:     "phase1-cli-token",
	}

	mgr := server.NewManager(cfg.ServersPath, store, nil)
	apiServer := &Server{
		Manager:         mgr,
		Store:           store,
		Config:          cfg,
		RateLimiter:     NewRateLimiter(),
		RateLimitConfig: rlCfg,
	}
	httpSrv := apiServer.CreateHTTPServer(":0")
	return apiServer, store, httpSrv.Handler
}

func seedUser(t *testing.T, store *storage.GormStore, id, username, password, role string) *domain.User {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	u := &domain.User{
		ID:       id,
		Username: username,
		Password: string(hash),
		Role:     role,
	}
	if err := store.CreateUser(u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return u
}

func doJSONRequest(handler http.Handler, method, target string, body any, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, target, &buf)
	req.RemoteAddr = "192.0.2.10:12345"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestRateLimitingOnAuthAndPublicEndpoints(t *testing.T) {
	rlCfg := &RateLimitConfig{
		Auth:   RateLimitRule{MaxRequests: 2, Window: time.Minute},
		Public: RateLimitRule{MaxRequests: 2, Window: time.Minute},
	}
	_, store, handler := newPhase1TestServer(t, rlCfg)
	seedUser(t, store, "u1", "admin", "pass123", "admin")

	// Auth login: 2 allowed, 3rd returns 429 with Retry-After.
	for i := 0; i < 2; i++ {
		rr := doJSONRequest(handler, http.MethodPost, "/auth/login", map[string]string{
			"username": "admin",
			"password": "wrong",
		}, nil)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, rr.Code)
		}
	}
	rr := doJSONRequest(handler, http.MethodPost, "/auth/login", map[string]string{
		"username": "admin",
		"password": "wrong",
	}, nil)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd login attempt, got %d", rr.Code)
	}
	if rr.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}

	// Public link endpoint: 2 allowed (404 for unknown token), 3rd returns 429.
	for i := 0; i < 2; i++ {
		rr := doJSONRequest(handler, http.MethodGet, "/public-links/nonexistent", nil, nil)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("public attempt %d: expected 404, got %d", i+1, rr.Code)
		}
	}
	rr = doJSONRequest(handler, http.MethodGet, "/public-links/nonexistent", nil, nil)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd public link request, got %d", rr.Code)
	}
	if rr.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on public link 429")
	}
}

func Test2FAFullLifecycleAndChallengeRejection(t *testing.T) {
	_, store, handler := newPhase1TestServer(t, &RateLimitConfig{
		Auth:   RateLimitRule{MaxRequests: 100, Window: time.Minute},
		Public: RateLimitRule{MaxRequests: 100, Window: time.Minute},
	})
	seedUser(t, store, "u-admin", "admin", "secret123", "admin")

	// 1. Login without 2FA -> cookie issued.
	loginRR := doJSONRequest(handler, http.MethodPost, "/auth/login", map[string]string{
		"username": "admin",
		"password": "secret123",
	}, nil)
	if loginRR.Code != http.StatusOK {
		t.Fatalf("initial login failed: %d %s", loginRR.Code, loginRR.Body.String())
	}
	cookies := loginRR.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected auth cookie")
	}

	// 2. Check 2FA status -> disabled.
	statusRR := doJSONRequest(handler, http.MethodGet, "/auth/2fa/status", nil, nil, cookies...)
	if statusRR.Code != http.StatusOK {
		t.Fatalf("status failed: %d", statusRR.Code)
	}
	var statusResp struct {
		Enabled                bool `json:"enabled"`
		RecoveryCodesRemaining int  `json:"recovery_codes_remaining"`
	}
	_ = json.NewDecoder(statusRR.Body).Decode(&statusResp)
	if statusResp.Enabled || statusResp.RecoveryCodesRemaining != 0 {
		t.Fatalf("unexpected initial 2fa status: %+v", statusResp)
	}

	// 3. Setup 2FA -> get secret + otpauth_url.
	setupRR := doJSONRequest(handler, http.MethodPost, "/auth/2fa/setup", nil, nil, cookies...)
	if setupRR.Code != http.StatusOK {
		t.Fatalf("2fa setup failed: %d %s", setupRR.Code, setupRR.Body.String())
	}
	var setupResp struct {
		Secret     string `json:"secret"`
		OTPAuthURL string `json:"otpauth_url"`
	}
	_ = json.NewDecoder(setupRR.Body).Decode(&setupResp)
	if setupResp.Secret == "" || setupResp.OTPAuthURL == "" {
		t.Fatalf("expected secret and otpauth_url, got %+v", setupResp)
	}

	// 4. Enable 2FA with valid TOTP code -> returns 10 recovery codes.
	code, err := auth.GenerateTOTPCode(setupResp.Secret, time.Now().UTC())
	if err != nil {
		t.Fatalf("GenerateTOTPCode: %v", err)
	}
	enableRR := doJSONRequest(handler, http.MethodPost, "/auth/2fa/enable", map[string]string{
		"code": code,
	}, nil, cookies...)
	if enableRR.Code != http.StatusOK {
		t.Fatalf("2fa enable failed: %d %s", enableRR.Code, enableRR.Body.String())
	}
	var enableResp struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	_ = json.NewDecoder(enableRR.Body).Decode(&enableResp)
	if len(enableResp.RecoveryCodes) != 10 {
		t.Fatalf("expected 10 recovery codes, got %d", len(enableResp.RecoveryCodes))
	}

	// 5. Login without 2FA code -> returns requires_2fa + challenge_token.
	challengeRR := doJSONRequest(handler, http.MethodPost, "/auth/login", map[string]string{
		"username": "admin",
		"password": "secret123",
	}, nil)
	if challengeRR.Code != http.StatusOK {
		t.Fatalf("expected 200 challenge, got %d", challengeRR.Code)
	}
	var challengeResp struct {
		Requires2FA    bool   `json:"requires_2fa"`
		ChallengeToken string `json:"challenge_token"`
	}
	_ = json.NewDecoder(challengeRR.Body).Decode(&challengeResp)
	if !challengeResp.Requires2FA || challengeResp.ChallengeToken == "" {
		t.Fatalf("expected requires_2fa challenge, got %+v", challengeResp)
	}

	// 6. Challenge token MUST NOT be accepted as a session token.
	meWithChallenge := doJSONRequest(handler, http.MethodGet, "/auth/me", nil, map[string]string{
		"Authorization": "Bearer " + challengeResp.ChallengeToken,
	})
	if meWithChallenge.Code != http.StatusUnauthorized {
		t.Fatalf("challenge token should be rejected on /auth/me, got %d", meWithChallenge.Code)
	}

	// 7. Complete login via POST /auth/2fa/verify with TOTP code.
	verifyRR := doJSONRequest(handler, http.MethodPost, "/auth/2fa/verify", map[string]string{
		"challenge_token": challengeResp.ChallengeToken,
		"code":            code,
	}, nil)
	if verifyRR.Code != http.StatusOK {
		t.Fatalf("2fa verify failed: %d %s", verifyRR.Code, verifyRR.Body.String())
	}
	var verifyResp struct {
		Token string       `json:"token"`
		User  *domain.User `json:"user"`
	}
	_ = json.NewDecoder(verifyRR.Body).Decode(&verifyResp)
	if verifyResp.Token == "" || verifyResp.User == nil || verifyResp.User.Username != "admin" {
		t.Fatalf("unexpected verify response: %+v", verifyResp)
	}

	// 8. Inline recovery code login consumes the recovery code.
	inlineRR := doJSONRequest(handler, http.MethodPost, "/auth/login", map[string]string{
		"username":      "admin",
		"password":      "secret123",
		"recovery_code": enableResp.RecoveryCodes[0],
	}, nil)
	if inlineRR.Code != http.StatusOK {
		t.Fatalf("inline recovery login failed: %d %s", inlineRR.Code, inlineRR.Body.String())
	}

	// Reusing the same recovery code must fail.
	reuseRR := doJSONRequest(handler, http.MethodPost, "/auth/login", map[string]string{
		"username":      "admin",
		"password":      "secret123",
		"recovery_code": enableResp.RecoveryCodes[0],
	}, nil)
	if reuseRR.Code != http.StatusUnauthorized {
		t.Fatalf("reused recovery code should fail with 401, got %d", reuseRR.Code)
	}

	// 9. Disable 2FA.
	disableRR := doJSONRequest(handler, http.MethodPost, "/auth/2fa/disable", map[string]string{
		"password": "secret123",
		"code":     code,
	}, nil, cookies...)
	if disableRR.Code != http.StatusOK {
		t.Fatalf("2fa disable failed: %d %s", disableRR.Code, disableRR.Body.String())
	}
}

func TestSessionRevocationAndPersonalAPIKeys(t *testing.T) {
	_, store, handler := newPhase1TestServer(t, &RateLimitConfig{
		Auth:   RateLimitRule{MaxRequests: 100, Window: time.Minute},
		Public: RateLimitRule{MaxRequests: 100, Window: time.Minute},
	})
	seedUser(t, store, "u-admin", "admin", "secret123", "admin")

	// Login to create a session.
	loginRR := doJSONRequest(handler, http.MethodPost, "/auth/login", map[string]string{
		"username": "admin",
		"password": "secret123",
	}, nil)
	cookies := loginRR.Result().Cookies()

	// List active sessions -> should see 1 current session.
	sessRR := doJSONRequest(handler, http.MethodGet, "/auth/sessions", nil, nil, cookies...)
	if sessRR.Code != http.StatusOK {
		t.Fatalf("list sessions failed: %d", sessRR.Code)
	}
	var sessions []domain.UserSession
	_ = json.NewDecoder(sessRR.Body).Decode(&sessions)
	if len(sessions) != 1 || !sessions[0].Current {
		t.Fatalf("expected 1 current session, got %+v", sessions)
	}

	// Create a scoped Personal API Key (only files.read).
	createKeyRR := doJSONRequest(handler, http.MethodPost, "/auth/api-keys", map[string]any{
		"name":            "readonly-files",
		"scopes":          []string{domain.PermFilesRead},
		"expires_in_days": 7,
	}, nil, cookies...)
	if createKeyRR.Code != http.StatusCreated {
		t.Fatalf("create api key failed: %d %s", createKeyRR.Code, createKeyRR.Body.String())
	}
	var keyResp struct {
		APIKey domain.UserAPIKey `json:"api_key"`
		Key    string            `json:"key"`
	}
	_ = json.NewDecoder(createKeyRR.Body).Decode(&keyResp)
	if keyResp.Key == "" || keyResp.APIKey.Prefix == "" {
		t.Fatalf("unexpected api key response: %+v", keyResp)
	}

	// API key with only files.read can call /auth/me, but is forbidden on admin /users.
	meRR := doJSONRequest(handler, http.MethodGet, "/auth/me", nil, map[string]string{
		"Authorization": "Bearer " + keyResp.Key,
	})
	if meRR.Code != http.StatusOK {
		t.Fatalf("expected 200 on /auth/me with API key, got %d", meRR.Code)
	}
	usersRR := doJSONRequest(handler, http.MethodGet, "/users", nil, map[string]string{
		"Authorization": "Bearer " + keyResp.Key,
	})
	if usersRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on admin /users with narrow API key, got %d", usersRR.Code)
	}

	// Create a wildcard API key -> allowed on admin /users.
	wildcardRR := doJSONRequest(handler, http.MethodPost, "/auth/api-keys", map[string]any{
		"name":   "full-admin",
		"scopes": []string{"*"},
	}, nil, cookies...)
	var wildcardResp struct {
		APIKey domain.UserAPIKey `json:"api_key"`
		Key    string            `json:"key"`
	}
	_ = json.NewDecoder(wildcardRR.Body).Decode(&wildcardResp)
	usersOK := doJSONRequest(handler, http.MethodGet, "/users", nil, map[string]string{
		"Authorization": "Bearer " + wildcardResp.Key,
	})
	if usersOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on admin /users with wildcard API key, got %d", usersOK.Code)
	}

	// Revoke the narrow API key -> immediate 401.
	delKeyRR := doJSONRequest(handler, http.MethodDelete, "/auth/api-keys/"+keyResp.APIKey.ID, nil, nil, cookies...)
	if delKeyRR.Code != http.StatusNoContent {
		t.Fatalf("delete api key failed: %d", delKeyRR.Code)
	}
	revokedKeyRR := doJSONRequest(handler, http.MethodGet, "/auth/me", nil, map[string]string{
		"Authorization": "Bearer " + keyResp.Key,
	})
	if revokedKeyRR.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked API key, got %d", revokedKeyRR.Code)
	}

	// Revoke the current session -> immediate 401.
	delSessRR := doJSONRequest(handler, http.MethodDelete, "/auth/sessions/"+sessions[0].ID, nil, nil, cookies...)
	if delSessRR.Code != http.StatusNoContent {
		t.Fatalf("revoke session failed: %d", delSessRR.Code)
	}
	afterRevokeRR := doJSONRequest(handler, http.MethodGet, "/auth/me", nil, nil, cookies...)
	if afterRevokeRR.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after session revocation, got %d", afterRevokeRR.Code)
	}
}

func TestGranularRBACAndAuditLogsEndpoints(t *testing.T) {
	apiSrv, store, handler := newPhase1TestServer(t, &RateLimitConfig{
		Auth:   RateLimitRule{MaxRequests: 100, Window: time.Minute},
		Public: RateLimitRule{MaxRequests: 100, Window: time.Minute},
	})
	adminUser := seedUser(t, store, "u-admin", "admin", "secret123", "admin")
	readerUser := seedUser(t, store, "u-reader", "reader", "secret123", "user")
	powerUser := seedUser(t, store, "u-power", "power", "secret123", "user")

	srv := &domain.Server{
		ID:         "srv-rbac-1",
		Name:       "RBAC Server",
		FolderName: "rbac-server",
		Version:    "1.21.1",
		Loader:     "paper",
		Port:       25565,
		RAM:        2048,
		Status:     "STOPPED",
		CreatedAt:  time.Now().UTC(),
	}
	if err := store.SaveServer(srv); err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	signJWT := func(u *domain.User) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"user_id":  u.ID,
			"username": u.Username,
			"role":     u.Role,
			"exp":      time.Now().Add(time.Hour).Unix(),
		})
		s, _ := tok.SignedString([]byte(apiSrv.Config.JWTSecret))
		return s
	}

	adminHeader := map[string]string{"Authorization": "Bearer " + signJWT(adminUser)}
	readerHeader := map[string]string{"Authorization": "Bearer " + signJWT(readerUser)}
	powerHeader := map[string]string{"Authorization": "Bearer " + signJWT(powerUser)}

	// Grant reader: files.read + console.read via PUT /users/{id}/permissions.
	grantReader := doJSONRequest(handler, http.MethodPut, "/users/"+readerUser.ID+"/permissions", []domain.Permission{
		{ServerID: srv.ID, Permissions: []string{domain.PermFilesRead, domain.PermConsoleRead}},
	}, adminHeader)
	if grantReader.Code != http.StatusOK {
		t.Fatalf("grant reader perms failed: %d %s", grantReader.Code, grantReader.Body.String())
	}

	// Grant power user: only power.control.
	grantPower := doJSONRequest(handler, http.MethodPut, "/users/"+powerUser.ID+"/permissions", []domain.Permission{
		{ServerID: srv.ID, Permissions: []string{domain.PermPowerControl}},
	}, adminHeader)
	if grantPower.Code != http.StatusOK {
		t.Fatalf("grant power perms failed: %d %s", grantPower.Code, grantPower.Body.String())
	}

	// Reader cannot write files (403) or start server (403).
	writeRR := doJSONRequest(handler, http.MethodPut, "/servers/"+srv.ID+"/files/content?path=/test.txt", "hello", readerHeader)
	if writeRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for reader writing file, got %d", writeRR.Code)
	}
	startRR := doJSONRequest(handler, http.MethodPost, "/servers/"+srv.ID+"/start", nil, readerHeader)
	if startRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for reader starting server, got %d", startRR.Code)
	}

	// Reader with console.read CAN access server audit logs; power-only user gets 403.
	readerAudit := doJSONRequest(handler, http.MethodGet, "/servers/"+srv.ID+"/audit-logs", nil, readerHeader)
	if readerAudit.Code != http.StatusOK {
		t.Fatalf("expected 200 for reader on server audit logs, got %d", readerAudit.Code)
	}
	powerAudit := doJSONRequest(handler, http.MethodGet, "/servers/"+srv.ID+"/audit-logs", nil, powerHeader)
	if powerAudit.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for power-only user on server audit logs, got %d", powerAudit.Code)
	}

	// Global /audit-logs: admin allowed, non-admin gets 403.
	nonAdminGlobalAudit := doJSONRequest(handler, http.MethodGet, "/audit-logs", nil, readerHeader)
	if nonAdminGlobalAudit.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin on /audit-logs, got %d", nonAdminGlobalAudit.Code)
	}
	adminGlobalAudit := doJSONRequest(handler, http.MethodGet, "/audit-logs?action=user.permissions_updated", nil, adminHeader)
	if adminGlobalAudit.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin on /audit-logs, got %d", adminGlobalAudit.Code)
	}
	var auditResp struct {
		Logs  []map[string]any `json:"logs"`
		Total int64            `json:"total"`
	}
	_ = json.NewDecoder(adminGlobalAudit.Body).Decode(&auditResp)
	if auditResp.Total < 2 || len(auditResp.Logs) < 2 {
		t.Fatalf("expected at least 2 user.permissions_updated audit logs, got total=%d logs=%d", auditResp.Total, len(auditResp.Logs))
	}
}
