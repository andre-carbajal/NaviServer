package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	openapispec "naviserver/api"
	"naviserver/internal/config"

	"gopkg.in/yaml.v3"
)

func TestOpenAPISpecValidAndCoversAllPhases(t *testing.T) {
	var doc struct {
		OpenAPI string         `yaml:"openapi"`
		Info    map[string]any `yaml:"info"`
		Paths   map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(openapispec.OpenAPISpec, &doc); err != nil {
		t.Fatalf("openapi.yaml is not valid YAML: %v", err)
	}
	if doc.OpenAPI != "3.1.0" {
		t.Fatalf("expected openapi version 3.1.0, got %q", doc.OpenAPI)
	}

	requiredPaths := []string{
		// Phase 1: Health, Auth, 2FA, Sessions, API Keys, Audit Logs, Uploads
		"/health",
		"/auth/login",
		"/auth/2fa/verify",
		"/auth/sessions",
		"/auth/api-keys",
		"/audit-logs",
		"/servers/{id}/audit-logs",
		"/uploads",
		// Phase 2: Schedules, Webhooks, S3 Backup Storage
		"/servers/{id}/schedules",
		"/servers/{id}/schedules/{scheduleId}/run",
		"/webhooks",
		"/servers/{id}/webhooks",
		"/settings/backup-storage",
		// Phase 3: SFTP, SSH Keys
		"/auth/ssh-keys",
		"/settings/sftp",
		"/servers/{id}/sftp-info",
		// Phase 4: Tunnels
		"/tunnels/agents",
		"/tunnels/agents/claim",
		"/tunnels/agents/claim/poll",
		"/servers/{id}/playit",
		"/servers/{id}/consent",
		// Phase 5: OpenAPI, Docs, Metrics History
		"/api/openapi.yaml",
		"/api/docs",
		"/servers/{id}/stats/history",
		// Core Servers, Files, Backups, Addons, Plugins, Public Links
		"/servers",
		"/servers/{id}/stats",
		"/servers/{id}/files",
		"/backups",
		"/servers/{id}/addons",
		"/public-links",
		"/plugins",
		"/recipes",
	}

	for _, p := range requiredPaths {
		if _, ok := doc.Paths[p]; !ok {
			t.Errorf("openapi.yaml is missing required path %q", p)
		}
	}
}

func TestOpenAPIAndDocsEndpoints(t *testing.T) {
	srv := &Server{
		Config: &config.Config{
			JWTSecret: "test-secret",
		},
	}
	httpSrv := srv.CreateHTTPServer(":0")

	t.Run("GET /api/openapi.yaml", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/openapi.yaml", nil)
		rec := httptest.NewRecorder()
		httpSrv.Handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/yaml; charset=utf-8" {
			t.Fatalf("unexpected Content-Type: %q", ct)
		}
		if !strings.Contains(rec.Body.String(), `openapi: "3.1.0"`) {
			t.Fatalf("response body missing openapi 3.1.0 header")
		}
	})

	t.Run("GET /api/openapi.json", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/openapi.json", nil)
		rec := httptest.NewRecorder()
		httpSrv.Handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Fatalf("unexpected Content-Type: %q", ct)
		}
		if !strings.Contains(rec.Body.String(), `"openapi":"3.1.0"`) {
			t.Fatalf("response body missing openapi 3.1.0 JSON field")
		}
	})

	t.Run("GET /api/docs", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/docs", nil)
		rec := httptest.NewRecorder()
		httpSrv.Handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Fatalf("unexpected Content-Type: %q", ct)
		}
		if !strings.Contains(rec.Body.String(), "/api/openapi.yaml") {
			t.Fatalf("docs HTML does not reference /api/openapi.yaml")
		}
	})
}
