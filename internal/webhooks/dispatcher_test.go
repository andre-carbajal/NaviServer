package webhooks

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/storage"
)

type staticWebhookResolver map[string][]string

func (r staticWebhookResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	ips := r[host]
	out := make([]net.IPAddr, 0, len(ips))
	for _, ip := range ips {
		out = append(out, net.IPAddr{IP: net.ParseIP(ip)})
	}
	return out, nil
}

func routeWebhookToServer(handler http.Handler) http.RoundTripper {
	return roundTripFunc(func(req *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Result(), nil
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newWebhookTestStore(t *testing.T) *storage.GormStore {
	t.Helper()
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestDispatcherJSONSignatureAndDiscordEmbed(t *testing.T) {
	store := newWebhookTestStore(t)

	var gotJSONBody []byte
	var gotSig string
	var gotEventHeader string
	var gotDiscord map[string]any

	mux := http.NewServeMux()
	mux.HandleFunc("/json", func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-NaviServer-Signature-256")
		gotEventHeader = r.Header.Get("X-NaviServer-Event")
		gotJSONBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/discord", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotDiscord)
		w.WriteHeader(http.StatusNoContent)
	})

	srvID := "srv-1"
	jsonHook := &domain.Webhook{
		Name:    "JSON Global",
		URL:     "https://hooks.example.test/json",
		Format:  domain.WebhookFormatJSON,
		Events:  []string{domain.WebhookEventServerStarted},
		Enabled: true,
		Secret:  "top-secret-key",
	}
	if err := store.CreateWebhook(jsonHook); err != nil {
		t.Fatal(err)
	}

	discordHook := &domain.Webhook{
		ServerID: &srvID,
		Name:     "Discord Server",
		URL:      "https://hooks.example.test/discord",
		Format:   domain.WebhookFormatDiscord,
		Events:   []string{domain.WebhookEventServerStarted},
		Enabled:  true,
	}
	if err := store.CreateWebhook(discordHook); err != nil {
		t.Fatal(err)
	}

	d := NewDispatcher(store)
	d.SetResolverAndTransport(staticWebhookResolver{"hooks.example.test": {"93.184.216.34"}}, routeWebhookToServer(mux))
	d.SetBackoffBase(time.Millisecond)
	d.Start(context.Background())

	d.Emit(domain.WebhookEventServerStarted, srvID, map[string]any{"server_name": "Survival"})

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := d.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}

	if gotEventHeader != domain.WebhookEventServerStarted {
		t.Fatalf("expected X-NaviServer-Event=%s, got %q", domain.WebhookEventServerStarted, gotEventHeader)
	}
	expectedSig := ComputeSignature("top-secret-key", gotJSONBody)
	if gotSig != expectedSig {
		t.Fatalf("HMAC signature mismatch: got %q want %q", gotSig, expectedSig)
	}

	embeds, ok := gotDiscord["embeds"].([]any)
	if !ok || len(embeds) != 1 {
		t.Fatalf("expected 1 Discord embed, got %#v", gotDiscord)
	}

	deliveries, err := store.ListWebhookDeliveries(jsonHook.ID, 10)
	if err != nil || len(deliveries) != 1 || !deliveries[0].Success || deliveries[0].Attempts != 1 {
		t.Fatalf("unexpected json deliveries: %+v err=%v", deliveries, err)
	}
}

func TestDispatcherRetriesOn5xxAndStopsOn4xx(t *testing.T) {
	store := newWebhookTestStore(t)

	var attempts5xx atomic.Int32
	var attempts4xx atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/5xx", func(w http.ResponseWriter, r *http.Request) {
		n := attempts5xx.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/4xx", func(w http.ResponseWriter, r *http.Request) {
		attempts4xx.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	})

	hook5xx := &domain.Webhook{
		Name:    "Flaky",
		URL:     "https://hooks.example.test/5xx",
		Format:  domain.WebhookFormatJSON,
		Events:  []string{domain.WebhookEventBackupFailed},
		Enabled: true,
	}
	hook4xx := &domain.Webhook{
		Name:    "BadRequest",
		URL:     "https://hooks.example.test/4xx",
		Format:  domain.WebhookFormatJSON,
		Events:  []string{domain.WebhookEventBackupFailed},
		Enabled: true,
	}
	if err := store.CreateWebhook(hook5xx); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateWebhook(hook4xx); err != nil {
		t.Fatal(err)
	}

	d := NewDispatcher(store)
	d.SetResolverAndTransport(staticWebhookResolver{"hooks.example.test": {"93.184.216.34"}}, routeWebhookToServer(mux))
	d.SetBackoffBase(time.Millisecond)
	d.SetMaxRetries(3)

	del5xx, err := d.SendTest(context.Background(), hook5xx)
	if err != nil {
		t.Fatal(err)
	}
	if !del5xx.Success || del5xx.Attempts != 3 || del5xx.StatusCode != 200 {
		t.Fatalf("expected 5xx retry to succeed on attempt 3, got %+v", del5xx)
	}

	del4xx, err := d.SendTest(context.Background(), hook4xx)
	if err != nil {
		t.Fatal(err)
	}
	if del4xx.Success || del4xx.Attempts != 1 || del4xx.StatusCode != 400 {
		t.Fatalf("expected 4xx to not retry (1 attempt), got %+v", del4xx)
	}
}

func TestDispatcherBlocksPrivateAndLoopbackTargets(t *testing.T) {
	store := newWebhookTestStore(t)
	d := NewDispatcher(store)
	d.SetResolverAndTransport(staticWebhookResolver{"internal.example": {"10.0.0.5"}}, routeWebhookToServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("private target should never be dialed")
	})))

	for _, targetURL := range []string{
		"http://127.0.0.1:8080/hook",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::1]/hook",
		"http://localhost/hook",
		"https://internal.example/hook",
	} {
		hook := &domain.Webhook{
			ID:      "hook-" + targetURL,
			Name:    "SSRF",
			URL:     targetURL,
			Format:  domain.WebhookFormatJSON,
			Events:  []string{domain.WebhookEventServerStarted},
			Enabled: true,
		}
		del, err := d.SendTest(context.Background(), hook)
		if err != nil {
			t.Fatalf("SendTest returned unexpected error for %s: %v", targetURL, err)
		}
		if del.Success {
			t.Fatalf("expected SSRF target %s to be blocked", targetURL)
		}
	}
}
