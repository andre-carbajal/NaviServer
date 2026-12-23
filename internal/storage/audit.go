package storage

import (
	"encoding/json"
	"strings"
	"time"

	"naviserver/internal/audit"
)

type ActivityLogRecord struct {
	ID            string    `gorm:"primaryKey"`
	Timestamp     time.Time `gorm:"index;not null"`
	ActorUserID   string    `gorm:"index;not null;default:''"`
	ActorUsername string    `gorm:"index;not null;default:''"`
	ActorIP       string    `gorm:"not null;default:''"`
	Action        string    `gorm:"index;not null"`
	ResourceType  string    `gorm:"not null;default:''"`
	ResourceID    string    `gorm:"not null;default:''"`
	ServerID      string    `gorm:"index;not null;default:''"`
	Metadata      string    `gorm:"not null;default:''"`
}

func (ActivityLogRecord) TableName() string {
	return "activity_logs"
}

func (s *GormStore) CreateActivityLog(entry *audit.ActivityLog) error {
	if entry == nil {
		return nil
	}
	metaJSON := ""
	if len(entry.Metadata) > 0 {
		if raw, err := json.Marshal(entry.Metadata); err == nil {
			metaJSON = string(raw)
		}
	}
	ts := entry.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	rec := &ActivityLogRecord{
		ID:            entry.ID,
		Timestamp:     ts,
		ActorUserID:   entry.ActorUserID,
		ActorUsername: entry.ActorUsername,
		ActorIP:       entry.ActorIP,
		Action:        entry.Action,
		ResourceType:  entry.ResourceType,
		ResourceID:    entry.ResourceID,
		ServerID:      entry.ServerID,
		Metadata:      metaJSON,
	}
	return s.db.Create(rec).Error
}

func (s *GormStore) ListActivityLogs(filter audit.Filter) ([]audit.ActivityLog, int64, error) {
	query := s.db.Model(&ActivityLogRecord{})

	if action := strings.TrimSpace(filter.Action); action != "" {
		query = query.Where("action = ?", action)
	}
	if actor := strings.TrimSpace(filter.Actor); actor != "" {
		query = query.Where("actor_user_id = ? OR LOWER(actor_username) = LOWER(?)", actor, actor)
	}
	if serverID := strings.TrimSpace(filter.ServerID); serverID != "" {
		query = query.Where("server_id = ?", serverID)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	var recs []ActivityLogRecord
	if err := query.Order("timestamp desc").Limit(limit).Offset(offset).Find(&recs).Error; err != nil {
		return nil, 0, err
	}

	logs := make([]audit.ActivityLog, 0, len(recs))
	for _, rec := range recs {
		var meta map[string]any
		if rec.Metadata != "" {
			_ = json.Unmarshal([]byte(rec.Metadata), &meta)
		}
		logs = append(logs, audit.ActivityLog{
			ID:            rec.ID,
			Timestamp:     rec.Timestamp,
			ActorUserID:   rec.ActorUserID,
			ActorUsername: rec.ActorUsername,
			ActorIP:       rec.ActorIP,
			Action:        rec.Action,
			ResourceType:  rec.ResourceType,
			ResourceID:    rec.ResourceID,
			ServerID:      rec.ServerID,
			Metadata:      meta,
		})
	}
	return logs, total, nil
}
