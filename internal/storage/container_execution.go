package storage

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

type ContainerExecutionRecord struct {
	ServerID      string `gorm:"primaryKey"`
	ExecutionID   string `gorm:"index;not null"`
	ContainerID   string `gorm:"index"`
	ImageDigest   string
	State         string
	InstallStage  string
	InstallDigest string
	UpdatedAt     time.Time
}

func (s *GormStore) SaveContainerExecution(record ContainerExecutionRecord) error {
	if record.ServerID == "" || record.ExecutionID == "" || record.ImageDigest == "" || record.State == "" {
		return errors.New("invalid container execution record")
	}
	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = time.Now().UTC()
	}
	return s.db.Save(&record).Error
}

func (s *GormStore) GetContainerExecution(serverID string) (*ContainerExecutionRecord, error) {
	var record ContainerExecutionRecord
	err := s.db.Where("server_id = ?", serverID).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (s *GormStore) ListContainerExecutions() ([]ContainerExecutionRecord, error) {
	var records []ContainerExecutionRecord
	if err := s.db.Order("server_id").Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}

func (s *GormStore) DeleteContainerExecution(serverID, executionID string) error {
	return s.db.Where("server_id = ? AND execution_id = ?", serverID, executionID).Delete(&ContainerExecutionRecord{}).Error
}
