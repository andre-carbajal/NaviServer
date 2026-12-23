package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/runner"
)

func TestHandleGetServerStatsHistoryPermissionsAndPayload(t *testing.T) {
	sup := runner.NewSupervisor(nil, nil, nil, t.TempDir())
	now := time.Now().UTC().Truncate(time.Second)
	sup.RecordStatsSample("srv-1", domain.ServerStatsSample{
		Timestamp:     now,
		CPUPercent:    12.5,
		MemoryBytes:   1024 * 1024,
		DiskBytes:     2048 * 1024,
		PlayersOnline: 3,
		PlayersMax:    20,
	})

	h := &ServerHandler{
		BaseHandler: &BaseHandler{
			Supervisor: sup,
		},
	}

	t.Run("admin gets samples", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/servers/srv-1/stats/history", nil)
		req.SetPathValue("id", "srv-1")
		req = req.WithContext(context.WithValue(req.Context(), domain.UserContextKey, map[string]string{
			"id":   "admin-1",
			"role": "admin",
		}))

		rec := httptest.NewRecorder()
		h.HandleGetServerStatsHistory(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Samples []domain.ServerStatsSample `json:"samples"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if len(body.Samples) != 1 || body.Samples[0].CPUPercent != 12.5 || body.Samples[0].PlayersOnline != 3 {
			t.Fatalf("unexpected samples: %+v", body.Samples)
		}
	})

	t.Run("non-admin without permissions gets 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/servers/srv-1/stats/history", nil)
		req.SetPathValue("id", "srv-1")
		req = req.WithContext(context.WithValue(req.Context(), domain.UserContextKey, map[string]string{
			"id":   "user-1",
			"role": "user",
		}))

		rec := httptest.NewRecorder()
		h.HandleGetServerStatsHistory(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})
}

func TestHandleImportEgg(t *testing.T) {
	h := &RecipesHandler{BaseHandler: &BaseHandler{}}

	t.Run("valid PTDL egg returns 200", func(t *testing.T) {
		payload := map[string]string{
			"format": "json",
			"content": `{
				"meta": {"version": "PTDL_v2"},
				"name": "Demo Game",
				"startup": "./demo --port {{SERVER_PORT}}",
				"scripts": {"installation": {"script": "echo hi"}},
				"config": {"stop": "quit"}
			}`,
		}
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/recipes/import-egg", strings.NewReader(string(raw)))
		rec := httptest.NewRecorder()

		h.HandleImportEgg(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}

		var resp struct {
			Recipe          map[string]any `json:"recipe"`
			Warnings        []string       `json:"warnings"`
			ConvertedFields []string       `json:"converted_fields"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.Recipe["id"] != "demo-game" {
			t.Fatalf("unexpected recipe id: %v", resp.Recipe["id"])
		}
		if len(resp.Warnings) == 0 || len(resp.ConvertedFields) == 0 {
			t.Fatalf("expected warnings and converted_fields, got warnings=%v fields=%v", resp.Warnings, resp.ConvertedFields)
		}
	})

	t.Run("invalid input returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/recipes/import-egg", strings.NewReader(`{"content":""}`))
		rec := httptest.NewRecorder()
		h.HandleImportEgg(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})
}
