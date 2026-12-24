package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
