package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naviserver/internal/domain"
)

func TestHandleListServersReturnsEmptyArray(t *testing.T) {
	for _, role := range []string{"admin", "user"} {
		t.Run(role, func(t *testing.T) {
			handler, _, _ := newTestServerHandler(t)
			req := httptest.NewRequest(http.MethodGet, "/servers", nil)
			req = req.WithContext(context.WithValue(req.Context(), domain.UserContextKey, map[string]string{
				"id":   "test-user",
				"role": role,
			}))
			rec := httptest.NewRecorder()

			handler.HandleListServers(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d (%s)", http.StatusOK, rec.Code, rec.Body.String())
			}
			if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
				t.Fatalf("expected an empty JSON array, got %q", got)
			}
		})
	}
}
