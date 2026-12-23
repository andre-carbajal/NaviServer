package domain

import "time"

const (
	WebhookFormatJSON    = "json"
	WebhookFormatDiscord = "discord"

	WebhookEventServerStarted     = "server.started"
	WebhookEventServerStopped     = "server.stopped"
	WebhookEventServerCrashed     = "server.crashed"
	WebhookEventBackupCompleted   = "backup.completed"
	WebhookEventBackupFailed      = "backup.failed"
	WebhookEventScheduleCompleted = "schedule.completed"
	WebhookEventScheduleFailed    = "schedule.failed"
	WebhookEventPluginUpdated     = "plugin.updated"
	WebhookEventAuthLoginFailed   = "auth.login_failed"
)

var AllWebhookEvents = []string{
	WebhookEventServerStarted,
	WebhookEventServerStopped,
	WebhookEventServerCrashed,
	WebhookEventBackupCompleted,
	WebhookEventBackupFailed,
	WebhookEventScheduleCompleted,
	WebhookEventScheduleFailed,
	WebhookEventPluginUpdated,
	WebhookEventAuthLoginFailed,
}

var validWebhookEventSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(AllWebhookEvents))
	for _, ev := range AllWebhookEvents {
		m[ev] = struct{}{}
	}
	return m
}()

func IsValidWebhookEvent(event string) bool {
	_, ok := validWebhookEventSet[event]
	return ok
}

func IsValidWebhookFormat(format string) bool {
	return format == WebhookFormatJSON || format == WebhookFormatDiscord
}

type Webhook struct {
	ID        string    `json:"id"`
	ServerID  *string   `json:"server_id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Format    string    `json:"format"`
	Events    []string  `json:"events"`
	Enabled   bool      `json:"enabled"`
	Secret    string    `json:"-"`
	HasSecret bool      `json:"has_secret"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type WebhookDelivery struct {
	ID           string    `json:"id"`
	WebhookID    string    `json:"webhook_id"`
	Event        string    `json:"event"`
	StatusCode   int       `json:"status_code"`
	Success      bool      `json:"success"`
	Attempts     int       `json:"attempts"`
	ErrorMessage string    `json:"error_message"`
	CreatedAt    time.Time `json:"created_at"`
}
