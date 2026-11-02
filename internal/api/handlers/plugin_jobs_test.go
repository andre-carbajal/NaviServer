package handlers

import (
	"context"
	"encoding/json"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/domain"
	"naviserver/internal/operations"
	"naviserver/internal/server"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPluginJobsOwnerAdminScopeAndCancellation(t *testing.T) {
	registry := operations.New(context.Background())
	defer registry.Close()
	h := &PluginHandler{BaseHandler: &BaseHandler{Manager: &server.Manager{Jobs: registry}}}
	release := make(chan struct{})
	job, err := registry.Start("install", "p", "owner", func(ctx context.Context, _ string) (any, error) { <-ctx.Done(); <-release; return nil, ctx.Err() })
	if err != nil {
		t.Fatal(err)
	}
	defer close(release)
	for _, tc := range []struct {
		id, role, method string
		want             int
	}{{"other", "user", "GET", 403}, {"other", "user", "DELETE", 403}, {"owner", "user", "GET", 200}, {"other", "admin", "GET", 200}, {"owner", "user", "DELETE", 202}} {
		r := httptest.NewRequest(tc.method, "/plugin-jobs/"+job.ID, nil)
		r.SetPathValue("id", job.ID)
		r = r.WithContext(context.WithValue(r.Context(), domain.UserContextKey, map[string]string{"id": tc.id, "role": tc.role}))
		w := httptest.NewRecorder()
		h.Job(w, r)
		if w.Code != tc.want {
			t.Fatalf("%+v got %d", tc, w.Code)
		}
		if tc.want == 200 {
			var out map[string]any
			if json.Unmarshal(w.Body.Bytes(), &out) != nil || out["ownerId"] != nil {
				t.Fatal(w.Body.String())
			}
		}
	}
	r := httptest.NewRequest("GET", "/plugin-jobs/missing", nil)
	r.SetPathValue("id", "missing")
	w := httptest.NewRecorder()
	h.Job(w, r)
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestPluginProvisionReturnsJobDetachedFromHTTPRequest(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	h.Manager.Jobs = operations.New(context.Background())
	defer h.Manager.Jobs.Close()
	ctx, cancel := context.WithCancel(context.Background())
	ctx = context.WithValue(ctx, domain.UserContextKey, map[string]string{"id": "owner", "role": "admin"})
	r := httptest.NewRequest("POST", "/plugin-servers", strings.NewReader(`{"name":"Async","pluginId":"test-plugin","typeId":"game","configuration":{"label":"value"}}`)).WithContext(ctx)
	w := httptest.NewRecorder()
	h.Provision(w, r)
	cancel()
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var body map[string]string
	if json.Unmarshal(w.Body.Bytes(), &body) != nil || body["id"] == "" {
		t.Fatal(w.Body.String())
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j, _ := h.Manager.Jobs.Get(body["id"])
		if j.State == "succeeded" {
			return
		}
		if j.State != "running" {
			t.Fatalf("HTTP cancellation affected job: %+v", j)
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("async provision did not complete")
}

func TestPluginProvisionRejectsLegacyImportPathPayload(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	for _, importPath := range []string{`"/servers/existing"`, `""`, `null`} {
		r := httptest.NewRequest("POST", "/plugin-servers", strings.NewReader(`{"name":"N","pluginId":"test-plugin","typeId":"game","configuration":{"label":"value"},"importPath":`+importPath+`}`))
		r = r.WithContext(context.WithValue(r.Context(), domain.UserContextKey, map[string]string{"id": "owner", "role": "admin"}))
		w := httptest.NewRecorder()
		h.Provision(w, r)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "importPath") {
			t.Fatalf("legacy importPath payload was not explicitly rejected: %d %s", w.Code, w.Body.String())
		}
	}
}

func TestPluginProvisionRequiresCreationContributionButLegacyPluginRemainsUsable(t *testing.T) {
	h, host := pluginHandlerFixture(t)
	h.Manager.Jobs = operations.New(context.Background())
	defer h.Manager.Jobs.Close()
	newOperationRequest := func() *http.Request {
		request := pluginRequest("POST", "/plugins/test-plugin/operations", `{"pluginVersion":"1.0.0","resourcePath":"ui/index.html","contributionId":"server","serverId":"allowed","method":"extension.echo","params":{"message":"still available"}}`, "user")
		request.SetPathValue("id", "test-plugin")
		return request
	}
	request := newOperationRequest()
	warmup := httptest.NewRecorder()
	h.Operations(warmup, request)
	if warmup.Code != http.StatusOK {
		t.Fatalf("legacy plugin fixture did not initialize: %d %s", warmup.Code, warmup.Body.String())
	}
	host.Manifest.UI = host.Manifest.UI[1:]

	provision := httptest.NewRequest("POST", "/plugin-servers", strings.NewReader(`{"name":"N","pluginId":"test-plugin","typeId":"game","configuration":{"label":"value"}}`))
	provision = provision.WithContext(context.WithValue(provision.Context(), domain.UserContextKey, map[string]string{"id": "owner", "role": "admin"}))
	response := httptest.NewRecorder()
	h.Provision(response, provision)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "creation") {
		t.Fatalf("legacy plugin creation was not rejected: %d %s", response.Code, response.Body.String())
	}

	request = newOperationRequest()
	response = httptest.NewRecorder()
	h.Operations(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("legacy plugin could no longer manage its existing server UI: %d %s", response.Code, response.Body.String())
	}
}

func TestPluginProvisionReusesIdempotentRequestAndRejectsChangedPayload(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	h.Manager.Jobs = operations.New(context.Background())
	defer h.Manager.Jobs.Close()
	newRequest := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/plugin-servers", strings.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), domain.UserContextKey, map[string]string{"id": "owner", "role": "admin"}))
		w := httptest.NewRecorder()
		h.Provision(w, r)
		return w
	}
	body := `{"requestId":"retry-1","name":"Async","pluginId":"test-plugin","typeId":"game","configuration":{"label":"value"}}`
	first := newRequest(body)
	if first.Code != 202 {
		t.Fatalf("initial request returned %d: %s", first.Code, first.Body.String())
	}
	var firstResult map[string]string
	if err := json.Unmarshal(first.Body.Bytes(), &firstResult); err != nil {
		t.Fatal(err)
	}
	second := newRequest(body)
	var secondResult map[string]string
	if second.Code != 202 || json.Unmarshal(second.Body.Bytes(), &secondResult) != nil || secondResult["id"] != firstResult["id"] {
		t.Fatalf("identical retry was not reused: %d %s", second.Code, second.Body.String())
	}
	deadline := time.Now().Add(2 * time.Second)
	completed := false
	for time.Now().Before(deadline) {
		job, _ := h.Manager.Jobs.Get(firstResult["id"])
		if job != nil && job.State == "succeeded" {
			completed = true
			break
		}
		if job != nil && job.State != "running" {
			t.Fatalf("provision operation failed: %+v", job)
		}
		time.Sleep(time.Millisecond)
	}
	if !completed {
		t.Fatal("idempotent provision operation did not complete")
	}
	changed := newRequest(strings.Replace(body, `"Async"`, `"Changed"`, 1))
	if changed.Code != http.StatusConflict {
		t.Fatalf("changed request did not conflict: %d %s", changed.Code, changed.Body.String())
	}
}

func TestProvisionFingerprintIgnoresServerStampedConsentMetadata(t *testing.T) {
	first := server.ProvisionRequest{Name: "N", PluginID: "p", TypeID: "t", Configuration: map[string]any{"port": 1234}, Consent: []sdk.ConsentReceipt{{ID: "terms", Version: "1", UserID: "user-a", AcceptedAt: "2026-10-12T10:00:00Z"}}}
	second := first
	second.Consent = []sdk.ConsentReceipt{{ID: "terms", Version: "1", UserID: "user-a", AcceptedAt: "2026-10-12T10:01:00Z"}}
	a, err := provisionFingerprint(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := provisionFingerprint(second)
	if err != nil || a != b {
		t.Fatalf("server timestamps changed request identity: %s %s %v", a, b, err)
	}
	second.Configuration = map[string]any{"port": 1235}
	c, err := provisionFingerprint(second)
	if err != nil || a == c {
		t.Fatalf("changed payload retained request identity: %s %s %v", a, c, err)
	}
}
