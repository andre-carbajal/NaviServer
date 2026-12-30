package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/logging"
	"naviserver/internal/recipes"
)

type Store interface {
	ListEnabledWebhooksForEvent(event string, serverID string) ([]domain.Webhook, error)
	CreateWebhookDelivery(d *domain.WebhookDelivery) error
}

type Event struct {
	Type      string         `json:"event"`
	ServerID  string         `json:"server_id,omitempty"`
	Timestamp time.Time      `json:"timestamp"`
	Data      map[string]any `json:"data,omitempty"`
}

type Dispatcher struct {
	store       Store
	httpClient  *http.Client
	resolver    recipes.IPResolver
	maxRetries  int
	backoffBase time.Duration
	workers     int

	queue  chan Event
	mu     sync.Mutex
	closed bool
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewDispatcher(store Store) *Dispatcher {
	d := &Dispatcher{
		store:       store,
		resolver:    net.DefaultResolver,
		maxRetries:  3,
		backoffBase: 500 * time.Millisecond,
		workers:     4,
		queue:       make(chan Event, 256),
	}
	d.httpClient = d.buildHTTPClient(recipes.NewSafeTransport(d.resolver, true))
	return d
}

func (d *Dispatcher) buildHTTPClient(transport http.RoundTripper) *http.Client {
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errors.New("too many webhook redirects")
			}
			return recipes.ValidateWebhookURL(req.Context(), d.EffectiveResolver(), req.URL.String())
		},
	}
}

func (d *Dispatcher) EffectiveResolver() recipes.IPResolver {
	if d == nil || d.resolver == nil {
		return net.DefaultResolver
	}
	return d.resolver
}

func (d *Dispatcher) SetResolverAndTransport(resolver recipes.IPResolver, transport http.RoundTripper) {
	if resolver != nil {
		d.resolver = resolver
	}
	if transport == nil {
		transport = recipes.NewSafeTransport(d.EffectiveResolver(), true)
	}
	d.httpClient = d.buildHTTPClient(transport)
}

func (d *Dispatcher) SetBackoffBase(dur time.Duration) {
	d.backoffBase = dur
}

func (d *Dispatcher) Start(parent context.Context) {
	d.mu.Lock()
	if d.cancel != nil {
		d.mu.Unlock()
		return
	}
	if parent == nil {
		parent = context.Background()
	}
	d.ctx, d.cancel = context.WithCancel(parent)
	d.closed = false
	workers := d.workers
	if workers <= 0 {
		workers = 4
	}
	for i := 0; i < workers; i++ {
		d.wg.Add(1)
		go d.worker()
	}
	d.mu.Unlock()
}

func (d *Dispatcher) Shutdown(ctx context.Context) error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	cancel := d.cancel
	close(d.queue)
	d.mu.Unlock()

	done := make(chan struct{})
	go func() {
		d.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		if cancel != nil {
			cancel()
		}
		return nil
	case <-ctx.Done():
		if cancel != nil {
			cancel()
		}
		<-done
		return ctx.Err()
	}
}

func (d *Dispatcher) Emit(eventType string, serverID string, data map[string]any) {
	if d == nil || d.store == nil {
		return
	}
	ev := Event{
		Type:      eventType,
		ServerID:  serverID,
		Timestamp: time.Now().UTC(),
		Data:      data,
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	if d.cancel == nil {
		// Not started yet: dispatch asynchronously in a standalone goroutine
		go d.processEvent(context.Background(), ev)
		return
	}
	select {
	case d.queue <- ev:
	default:
		logging.Component("webhook").Warn("queue full; dropping event", "event", eventType, "server", serverID)
	}
}

func (d *Dispatcher) worker() {
	defer d.wg.Done()
	for ev := range d.queue {
		ctx := d.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		d.processEvent(ctx, ev)
	}
}

func (d *Dispatcher) processEvent(ctx context.Context, ev Event) {
	hooks, err := d.store.ListEnabledWebhooksForEvent(ev.Type, ev.ServerID)
	if err != nil {
		logging.Component("webhook").Error("failed to list webhooks for event", "event", ev.Type, "error", err)
		return
	}
	for i := range hooks {
		hook := hooks[i]
		d.deliver(ctx, &hook, ev)
	}
}

func (d *Dispatcher) SendTest(ctx context.Context, webhook *domain.Webhook) (*domain.WebhookDelivery, error) {
	if webhook == nil {
		return nil, fmt.Errorf("webhook is required")
	}
	serverID := ""
	if webhook.ServerID != nil {
		serverID = *webhook.ServerID
	}
	ev := Event{
		Type:      "webhook.test",
		ServerID:  serverID,
		Timestamp: time.Now().UTC(),
		Data: map[string]any{
			"webhook_id":   webhook.ID,
			"webhook_name": webhook.Name,
			"message":      "Test notification from NaviServer",
		},
	}
	delivery := d.deliver(ctx, webhook, ev)
	return delivery, nil
}

func ComputeSignature(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func BuildPayload(format string, ev Event) ([]byte, error) {
	if format == domain.WebhookFormatDiscord {
		return buildDiscordPayload(ev)
	}
	return json.Marshal(ev)
}

func buildDiscordPayload(ev Event) ([]byte, error) {
	color := 0x3b82f6 // blue default
	switch ev.Type {
	case domain.WebhookEventServerStarted, domain.WebhookEventBackupCompleted, domain.WebhookEventScheduleCompleted:
		color = 0x22c55e // green
	case domain.WebhookEventServerCrashed, domain.WebhookEventBackupFailed, domain.WebhookEventScheduleFailed, domain.WebhookEventAuthLoginFailed:
		color = 0xef4444 // red
	case domain.WebhookEventServerStopped:
		color = 0xf59e0b // amber
	}

	type discordField struct {
		Name   string `json:"name"`
		Value  string `json:"value"`
		Inline bool   `json:"inline"`
	}
	fields := make([]discordField, 0, len(ev.Data)+1)
	if ev.ServerID != "" {
		fields = append(fields, discordField{
			Name:   "Server ID",
			Value:  ev.ServerID,
			Inline: true,
		})
	}
	if len(ev.Data) > 0 {
		keys := make([]string, 0, len(ev.Data))
		for k := range ev.Data {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			val := fmt.Sprintf("%v", ev.Data[k])
			if strings.TrimSpace(val) == "" {
				continue
			}
			if len(val) > 1000 {
				val = val[:1000] + "..."
			}
			fields = append(fields, discordField{
				Name:   k,
				Value:  val,
				Inline: true,
			})
		}
	}

	title := fmt.Sprintf("NaviServer: %s", ev.Type)
	description := fmt.Sprintf("Event `%s` occurred.", ev.Type)
	if msg, ok := ev.Data["message"].(string); ok && msg != "" {
		description = msg
	}

	embed := map[string]any{
		"title":       title,
		"description": description,
		"color":       color,
		"timestamp":   ev.Timestamp.UTC().Format(time.RFC3339),
	}
	if len(fields) > 0 {
		embed["fields"] = fields
	}

	payload := map[string]any{
		"embeds": []map[string]any{embed},
	}
	return json.Marshal(payload)
}

func (d *Dispatcher) deliver(ctx context.Context, webhook *domain.Webhook, ev Event) *domain.WebhookDelivery {
	body, err := BuildPayload(webhook.Format, ev)
	if err != nil {
		delivery := &domain.WebhookDelivery{
			WebhookID:    webhook.ID,
			Event:        ev.Type,
			StatusCode:   0,
			Success:      false,
			Attempts:     1,
			ErrorMessage: fmt.Sprintf("marshal payload: %v", err),
			CreatedAt:    time.Now().UTC(),
		}
		if d.store != nil {
			if err := d.store.CreateWebhookDelivery(delivery); err != nil {
				logging.Component("webhook").Warn("failed to persist webhook delivery", "webhook", webhook.ID, "event", ev.Type, "error", err)
			}
		}
		logging.Component("webhook").Error("failed to marshal webhook payload", "webhook", webhook.ID, "event", ev.Type, "error", err)
		return delivery
	}

	if err := recipes.ValidateWebhookURL(ctx, d.EffectiveResolver(), webhook.URL); err != nil {
		delivery := &domain.WebhookDelivery{
			WebhookID:    webhook.ID,
			Event:        ev.Type,
			StatusCode:   0,
			Success:      false,
			Attempts:     1,
			ErrorMessage: fmt.Sprintf("blocked webhook URL: %v", err),
			CreatedAt:    time.Now().UTC(),
		}
		if d.store != nil {
			if err := d.store.CreateWebhookDelivery(delivery); err != nil {
				logging.Component("webhook").Warn("failed to persist webhook delivery", "webhook", webhook.ID, "event", ev.Type, "error", err)
			}
		}
		logging.Component("webhook").Warn("blocked webhook delivery to non-public target", "webhook", webhook.ID, "event", ev.Type, "error", err)
		return delivery
	}

	maxAttempts := d.maxRetries + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}

	var statusCode int
	var lastErr string
	var success bool
	attempts := 0

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		attempts = attempt
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, webhook.URL, bytes.NewReader(body))
		if reqErr != nil {
			lastErr = reqErr.Error()
			break
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "NaviServer-Webhook/3.0")
		req.Header.Set("X-NaviServer-Event", ev.Type)
		if webhook.Format != domain.WebhookFormatDiscord && webhook.Secret != "" {
			req.Header.Set("X-NaviServer-Signature-256", ComputeSignature(webhook.Secret, body))
		}

		resp, doErr := d.httpClient.Do(req)
		if doErr != nil {
			statusCode = 0
			lastErr = doErr.Error()
		} else {
			statusCode = resp.StatusCode
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()

			if statusCode >= 200 && statusCode < 300 {
				success = true
				lastErr = ""
				break
			}
			lastErr = fmt.Sprintf("HTTP %d", statusCode)
			// Only retry on 5xx server errors; 4xx is a permanent client error.
			if statusCode < 500 {
				break
			}
		}

		if attempt < maxAttempts {
			wait := d.backoffBase * time.Duration(1<<(attempt-1))
			if wait > 0 {
				timer := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					timer.Stop()
					lastErr = ctx.Err().Error()
					goto done
				case <-timer.C:
				}
			}
		}
	}

done:
	delivery := &domain.WebhookDelivery{
		WebhookID:    webhook.ID,
		Event:        ev.Type,
		StatusCode:   statusCode,
		Success:      success,
		Attempts:     attempts,
		ErrorMessage: lastErr,
		CreatedAt:    time.Now().UTC(),
	}
	if !success {
		logging.Component("webhook").Warn("webhook delivery failed", "webhook", webhook.ID, "event", ev.Type, "status", statusCode, "attempts", attempts, "error", lastErr)
	}
	if d.store != nil {
		if err := d.store.CreateWebhookDelivery(delivery); err != nil {
			logging.Component("webhook").Warn("failed to persist webhook delivery", "webhook", webhook.ID, "event", ev.Type, "error", err)
		}
	}
	return delivery
}
