package storage

import (
	"errors"
	"fmt"
	"naviserver/internal/config"
	"strconv"

	"gorm.io/gorm"
)

type Setting struct {
	Key   string `gorm:"primaryKey"`
	Value string
}

func (s *GormStore) initDefaultSettings() error {
	defaults := map[string]string{
		"port_range_start":                   "25565",
		"port_range_end":                     "25600",
		"log_buffer_size":                    strconv.Itoa(config.DefaultLogBufferSize),
		"sftp_enabled":                       "false",
		"sftp_bind_address":                  "0.0.0.0",
		"sftp_port":                          "2022",
		"plugin_update_check_enabled":        "true",
		"plugin_update_check_interval_hours": "24",
	}

	for key, value := range defaults {
		var setting Setting
		result := s.db.First(&setting, "key = ?", key)
		if result.Error != nil {
			if errors.Is(result.Error, gorm.ErrRecordNotFound) {
				if err := s.db.Create(&Setting{Key: key, Value: value}).Error; err != nil {
					return err
				}
			} else {
				return result.Error
			}
		}
	}

	return nil
}

func (s *GormStore) GetSetting(key string) (string, error) {
	var setting Setting
	result := s.db.First(&setting, "key = ?", key)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return "", fmt.Errorf("setting not found: %s", key)
		}
		return "", result.Error
	}
	return setting.Value, nil
}

func (s *GormStore) SetSetting(key, value string) error {
	var setting Setting
	result := s.db.First(&setting, "key = ?", key)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return s.db.Create(&Setting{Key: key, Value: value}).Error
		}
		return result.Error
	}

	return s.db.Model(&setting).Update("value", value).Error
}

func (s *GormStore) GetPortRange() (int, int, error) {
	startStr, err := s.GetSetting("port_range_start")
	if err != nil {
		return 0, 0, err
	}

	endStr, err := s.GetSetting("port_range_end")
	if err != nil {
		return 0, 0, err
	}

	start, err := strconv.Atoi(startStr)
	if err != nil {
		return 0, 0, fmt.Errorf("error parsing port_range_start: %w", err)
	}

	end, err := strconv.Atoi(endStr)
	if err != nil {
		return 0, 0, fmt.Errorf("error parsing port_range_end: %w", err)
	}

	return start, end, nil
}

func (s *GormStore) SetPortRange(start, end int) error {
	if start < 1 || end > 65535 || end < 1 || start > end {
		return fmt.Errorf("invalid port range: %d-%d", start, end)
	}

	if err := s.SetSetting("port_range_start", fmt.Sprintf("%d", start)); err != nil {
		return err
	}

	if err := s.SetSetting("port_range_end", fmt.Sprintf("%d", end)); err != nil {
		return err
	}

	return nil
}

func (s *GormStore) SetLogBufferSize(size int) error {
	if size < 0 {
		return fmt.Errorf("invalid log buffer size: %d", size)
	}
	return s.SetSetting("log_buffer_size", fmt.Sprintf("%d", size))
}
