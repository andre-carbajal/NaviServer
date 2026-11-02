package storage

import (
	"encoding/json"

	"gorm.io/gorm"
	"naviserver/internal/operations"
)

type OperationRecord struct {
	ID        string `gorm:"primaryKey"`
	Kind      string
	PluginID  string
	ServerID  string
	OwnerID   string
	State     string
	Progress  float64
	Message   string
	ErrorCode string
	Error     string
	Result    string `gorm:"type:text"`
}

type OperationIdempotencyRecord struct {
	OwnerID     string `gorm:"primaryKey"`
	Kind        string `gorm:"primaryKey"`
	RequestID   string `gorm:"primaryKey"`
	Fingerprint string
	JobID       string
}

func (s *GormStore) LoadOperations() ([]operations.Job, []operations.IdempotencyRecord, error) {
	var rows []OperationRecord
	if err := s.db.Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	jobs := make([]operations.Job, 0, len(rows))
	for _, row := range rows {
		job := operations.Job{ID: row.ID, Kind: row.Kind, PluginID: row.PluginID, ServerID: row.ServerID, OwnerID: row.OwnerID, State: row.State, Progress: row.Progress, Message: row.Message, ErrorCode: row.ErrorCode, Error: row.Error}
		if row.Result != "" {
			if err := json.Unmarshal([]byte(row.Result), &job.Result); err != nil {
				return nil, nil, err
			}
		}
		jobs = append(jobs, job)
	}
	var keys []OperationIdempotencyRecord
	if err := s.db.Find(&keys).Error; err != nil {
		return nil, nil, err
	}
	idempotency := make([]operations.IdempotencyRecord, 0, len(keys))
	for _, key := range keys {
		idempotency = append(idempotency, operations.IdempotencyRecord{OwnerID: key.OwnerID, Kind: key.Kind, RequestID: key.RequestID, Fingerprint: key.Fingerprint, JobID: key.JobID})
	}
	return jobs, idempotency, nil
}

func (s *GormStore) SaveOperation(job operations.Job, key *operations.IdempotencyRecord) error {
	result := ""
	if job.Result != nil {
		encoded, err := json.Marshal(job.Result)
		if err != nil {
			return err
		}
		result = string(encoded)
	}
	row := OperationRecord{ID: job.ID, Kind: job.Kind, PluginID: job.PluginID, ServerID: job.ServerID, OwnerID: job.OwnerID, State: job.State, Progress: job.Progress, Message: job.Message, ErrorCode: job.ErrorCode, Error: job.Error, Result: result}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		if key == nil {
			return nil
		}
		idempotency := OperationIdempotencyRecord{OwnerID: key.OwnerID, Kind: key.Kind, RequestID: key.RequestID, Fingerprint: key.Fingerprint, JobID: key.JobID}
		return tx.Save(&idempotency).Error
	})
}
