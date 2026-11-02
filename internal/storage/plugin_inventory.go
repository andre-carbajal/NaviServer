package storage

import (
	"errors"
	"gorm.io/gorm"
)

type PluginInventory struct {
	ID      string `gorm:"primaryKey"`
	Payload []byte
}

func (s *GormStore) LoadPluginInventory() ([]byte, error) {
	var row PluginInventory
	err := s.db.First(&row, "id = ?", "installed").Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return row.Payload, err
}
func (s *GormStore) SavePluginInventory(payload []byte) error {
	return s.db.Transaction(func(tx *gorm.DB) error { return tx.Save(&PluginInventory{ID: "installed", Payload: payload}).Error })
}
