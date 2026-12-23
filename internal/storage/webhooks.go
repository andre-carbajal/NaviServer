package storage

import (
	"encoding/json"
	"errors"
	"time"

	"naviserver/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type WebhookRecord struct {
	ID        string    `gorm:"primaryKey"`
	ServerID  *string   `gorm:"index"`
	Name      string    `gorm:"not null"`
	URL       string    `gorm:"not null"`
	Format    string    `gorm:"not null;default:'json'"`
	Events    string    `gorm:"not null;default:'[]'"`
	Enabled   bool      `gorm:"not null;default:true"`
	Secret    string    `gorm:"not null;default:''"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (WebhookRecord) TableName() string {
	return "webhooks"
}

type WebhookDeliveryRecord struct {
	ID           string    `gorm:"primaryKey"`
	WebhookID    string    `gorm:"index;not null"`
	Event        string    `gorm:"not null"`
	StatusCode   int       `gorm:"not null;default:0"`
	Success      bool      `gorm:"not null;default:false"`
	Attempts     int       `gorm:"not null;default:1"`
	ErrorMessage string    `gorm:"not null;default:''"`
	CreatedAt    time.Time `gorm:"index;not null"`
}

func (WebhookDeliveryRecord) TableName() string {
	return "webhook_deliveries"
}

func (s *GormStore) CreateWebhook(w *domain.Webhook) error {
	now := time.Now().UTC()
	if w.ID == "" {
		w.ID = uuid.NewString()
	}
	if w.Format == "" {
		w.Format = domain.WebhookFormatJSON
	}
	if w.CreatedAt.IsZero() {
		w.CreatedAt = now
	}
	w.UpdatedAt = now
	w.HasSecret = w.Secret != ""

	eventsJSON, err := json.Marshal(w.Events)
	if err != nil {
		return err
	}

	rec := &WebhookRecord{
		ID:        w.ID,
		ServerID:  w.ServerID,
		Name:      w.Name,
		URL:       w.URL,
		Format:    w.Format,
		Events:    string(eventsJSON),
		Enabled:   w.Enabled,
		Secret:    w.Secret,
		CreatedAt: w.CreatedAt,
		UpdatedAt: w.UpdatedAt,
	}
	return s.db.Create(rec).Error
}

func (s *GormStore) GetWebhook(id string) (*domain.Webhook, error) {
	var rec WebhookRecord
	if err := s.db.First(&rec, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return webhookRecordToDomain(rec), nil
}

func (s *GormStore) ListWebhooks(serverID *string) ([]domain.Webhook, error) {
	var recs []WebhookRecord
	query := s.db.Model(&WebhookRecord{})
	if serverID == nil {
		query = query.Where("server_id IS NULL")
	} else {
		query = query.Where("server_id = ?", *serverID)
	}
	if err := query.Order("created_at asc").Find(&recs).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Webhook, 0, len(recs))
	for _, r := range recs {
		out = append(out, *webhookRecordToDomain(r))
	}
	return out, nil
}

func (s *GormStore) ListEnabledWebhooksForEvent(event string, serverID string) ([]domain.Webhook, error) {
	var recs []WebhookRecord
	query := s.db.Where("enabled = ?", true)
	if serverID != "" {
		query = query.Where("server_id IS NULL OR server_id = ?", serverID)
	} else {
		query = query.Where("server_id IS NULL")
	}
	if err := query.Find(&recs).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Webhook, 0, len(recs))
	for _, r := range recs {
		w := webhookRecordToDomain(r)
		for _, ev := range w.Events {
			if ev == event {
				out = append(out, *w)
				break
			}
		}
	}
	return out, nil
}

func (s *GormStore) UpdateWebhook(w *domain.Webhook, updateSecret bool) error {
	w.UpdatedAt = time.Now().UTC()
	eventsJSON, err := json.Marshal(w.Events)
	if err != nil {
		return err
	}
	updates := map[string]any{
		"name":       w.Name,
		"url":        w.URL,
		"format":     w.Format,
		"events":     string(eventsJSON),
		"enabled":    w.Enabled,
		"updated_at": w.UpdatedAt,
	}
	if updateSecret {
		updates["secret"] = w.Secret
	}
	res := s.db.Model(&WebhookRecord{}).Where("id = ?", w.ID).Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("webhook not found")
	}
	if !updateSecret {
		existing, err := s.GetWebhook(w.ID)
		if err == nil && existing != nil {
			w.Secret = existing.Secret
			w.HasSecret = existing.HasSecret
		}
	} else {
		w.HasSecret = w.Secret != ""
	}
	return nil
}

func (s *GormStore) DeleteWebhook(id string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&WebhookDeliveryRecord{}, "webhook_id = ?", id).Error; err != nil {
			return err
		}
		res := tx.Delete(&WebhookRecord{}, "id = ?", id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("webhook not found")
		}
		return nil
	})
}

func (s *GormStore) CreateWebhookDelivery(d *domain.WebhookDelivery) error {
	if d.ID == "" {
		d.ID = uuid.NewString()
	}
	if d.CreatedAt.IsZero() {
		d.CreatedAt = time.Now().UTC()
	}
	rec := &WebhookDeliveryRecord{
		ID:           d.ID,
		WebhookID:    d.WebhookID,
		Event:        d.Event,
		StatusCode:   d.StatusCode,
		Success:      d.Success,
		Attempts:     d.Attempts,
		ErrorMessage: d.ErrorMessage,
		CreatedAt:    d.CreatedAt,
	}
	return s.db.Create(rec).Error
}

func (s *GormStore) ListWebhookDeliveries(webhookID string, limit int) ([]domain.WebhookDelivery, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var recs []WebhookDeliveryRecord
	if err := s.db.Where("webhook_id = ?", webhookID).Order("created_at desc").Limit(limit).Find(&recs).Error; err != nil {
		return nil, err
	}
	out := make([]domain.WebhookDelivery, 0, len(recs))
	for _, r := range recs {
		out = append(out, domain.WebhookDelivery{
			ID:           r.ID,
			WebhookID:    r.WebhookID,
			Event:        r.Event,
			StatusCode:   r.StatusCode,
			Success:      r.Success,
			Attempts:     r.Attempts,
			ErrorMessage: r.ErrorMessage,
			CreatedAt:    r.CreatedAt,
		})
	}
	return out, nil
}

func webhookRecordToDomain(rec WebhookRecord) *domain.Webhook {
	var events []string
	if rec.Events != "" {
		_ = json.Unmarshal([]byte(rec.Events), &events)
	}
	if events == nil {
		events = []string{}
	}
	format := rec.Format
	if format == "" {
		format = domain.WebhookFormatJSON
	}
	return &domain.Webhook{
		ID:        rec.ID,
		ServerID:  rec.ServerID,
		Name:      rec.Name,
		URL:       rec.URL,
		Format:    format,
		Events:    events,
		Enabled:   rec.Enabled,
		Secret:    rec.Secret,
		HasSecret: rec.Secret != "",
		CreatedAt: rec.CreatedAt,
		UpdatedAt: rec.UpdatedAt,
	}
}
