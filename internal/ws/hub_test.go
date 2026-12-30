package ws

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestHubCheckOrigin(t *testing.T) {
	hub := NewHubWithHistorySize(10)
	hub.SetAllowedOrigins([]string{"https://panel.example.com"})

	cases := []struct {
		name   string
		host   string
		origin string
		want   bool
	}{
		{name: "empty origin", host: "example.com:23008", origin: "", want: true},
		{name: "same host", host: "example.com:23008", origin: "https://example.com:23008", want: true},
		{name: "same host different port", host: "example.com:23008", origin: "http://example.com:5173", want: true},
		{name: "configured allowed origin", host: "api.internal:23008", origin: "https://panel.example.com", want: true},
		{name: "localhost dev cross port", host: "127.0.0.1:23008", origin: "http://localhost:5173", want: true},
		{name: "evil cross origin", host: "example.com:23008", origin: "https://evil.example.net", want: false},
		{name: "localhost origin against remote host", host: "prod.example.com:23008", origin: "http://localhost:5173", want: false},
		{name: "malformed origin", host: "example.com", origin: "://not-a-url", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/ws/servers/1/console", nil)
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if got := hub.checkOrigin(req); got != tc.want {
				t.Fatalf("checkOrigin(%q, host=%q) = %v, want %v", tc.origin, tc.host, got, tc.want)
			}
		})
	}
}

func TestHubStopDoesNotBlockBroadcastOrReplay(t *testing.T) {
	hub := NewHubWithHistorySize(16)
	go hub.Run()

	hub.Broadcast([]byte("line-before-connect"))
	deadline := time.Now().Add(time.Second)
	for len(hub.GetHistorySnapshot()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.ServeWs(w, r)
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	defer func() { _ = conn.Close() }()

	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read replay: %v", err)
	}
	if string(msg) != "line-before-connect" {
		t.Fatalf("unexpected replay %q", msg)
	}

	hub.Stop()
	hub.Stop() // idempotent

	done := make(chan struct{})
	go func() {
		hub.Broadcast([]byte("after-stop"))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Broadcast blocked after hub.Stop()")
	}
}

func TestHubManagerScheduleRemoveProgressHub(t *testing.T) {
	manager := NewHubManager(8)
	_ = manager.GetProgressHub("user-1", "req-1")
	manager.ScheduleRemoveProgressHub("user-1", "req-1", 15*time.Millisecond)

	deadline := time.Now().Add(time.Second)
	key := ProgressHubKey("user-1", "req-1")
	for time.Now().Before(deadline) {
		manager.mu.Lock()
		_, exists := manager.hubs[key]
		manager.mu.Unlock()
		if !exists {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("progress hub was not removed after scheduled delay")
}
