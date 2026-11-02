package handlers

import (
	"context"
	"net/http/httptest"
	"testing"

	"naviserver/internal/domain"
	"naviserver/internal/ws"
)

func TestWebSocketRequiresScopedConsolePermissionAndAuthentication(t *testing.T) {
	h, _ := pluginHandlerFixture(t)
	h.HubManager = ws.NewHubManager(10)
	handler := &WSHandler{BaseHandler: h.BaseHandler}

	r := httptest.NewRequest("GET", "/ws/servers/denied/console", nil)
	r.SetPathValue("id", "denied")
	r = r.WithContext(context.WithValue(r.Context(), domain.UserContextKey, map[string]string{"id": "user", "role": "user"}))
	w := httptest.NewRecorder()
	handler.HandleWebSocket(w, r)
	if w.Code != 403 {
		t.Fatalf("user without console permission received %d", w.Code)
	}

	r = httptest.NewRequest("GET", "/ws/servers/allowed/console?token=public-link-token", nil)
	r.SetPathValue("id", "allowed")
	w = httptest.NewRecorder()
	handler.HandleWebSocket(w, r)
	if w.Code != 401 {
		t.Fatalf("public-link token was accepted as websocket auth: %d", w.Code)
	}
}
