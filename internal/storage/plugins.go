package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"naviserver/internal/domain"
)

func validPluginConfiguration(raw json.RawMessage) bool {
	var configuration map[string]json.RawMessage
	return json.Unmarshal(raw, &configuration) == nil && configuration != nil
}

// MigrateJavaAssociations is additive and idempotent. It never touches game files.
func (s *GormStore) MigrateJavaAssociations() error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		hasLegacyCols := tx.Migrator().HasColumn(&Server{}, "loader") &&
			tx.Migrator().HasColumn(&Server{}, "ram") &&
			tx.Migrator().HasColumn(&Server{}, "custom_args") &&
			tx.Migrator().HasColumn(&Server{}, "java_version")
		if hasLegacyCols {
			type legacyRow struct {
				ID          string
				Version     string
				Port        int
				Loader      string
				RAM         int
				CustomArgs  string
				JavaVersion int
			}
			var records []legacyRow
			if err := tx.Table("servers").Select("id, version, port, loader, ram, custom_args, java_version").Where("plugin_id = '' OR plugin_id IS NULL").Find(&records).Error; err != nil {
				return err
			}
			for _, record := range records {
				config, err := json.Marshal(map[string]any{"loader": record.Loader, "version": record.Version, "ram": record.RAM, "port": record.Port, "javaVersion": record.JavaVersion, "customArgs": record.CustomArgs})
				if err != nil {
					return err
				}
				if err := tx.Model(&Server{}).Where("id = ? AND (plugin_id = '' OR plugin_id IS NULL)", record.ID).Updates(map[string]any{"plugin_id": "minecraft-java", "type_id": "minecraft-java", "configuration": string(config)}).Error; err != nil {
					return err
				}
			}
			return nil
		}
		var records []Server
		if err := tx.Where("plugin_id = '' OR plugin_id IS NULL").Find(&records).Error; err != nil {
			return err
		}
		for _, record := range records {
			cfg := map[string]any{"version": record.Version, "port": record.Port}
			if len(record.Configuration) > 0 {
				var existing map[string]any
				if json.Unmarshal([]byte(record.Configuration), &existing) == nil && existing != nil {
					for k, v := range existing {
						cfg[k] = v
					}
				}
			}
			config, err := json.Marshal(cfg)
			if err != nil {
				return err
			}
			if err := tx.Model(&Server{}).Where("id = ? AND (plugin_id = '' OR plugin_id IS NULL)", record.ID).Updates(map[string]any{"plugin_id": "minecraft-java", "type_id": "minecraft-java", "configuration": string(config)}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
func (s *GormStore) UpdatePluginConfiguration(id string, configuration json.RawMessage) error {
	if !json.Valid(configuration) {
		return fmt.Errorf("invalid configuration JSON")
	}
	return s.db.Model(&Server{}).Where("id = ?", id).Updates(map[string]any{"configuration": string(configuration), "configuration_revision": gorm.Expr("configuration_revision + 1")}).Error
}

func (s *GormStore) UpdatePluginConfigurationAndEndpoints(id string, configuration json.RawMessage, endpoints []sdk.Endpoint, primaryPort int) error {
	if !json.Valid(configuration) || primaryPort < 0 || primaryPort > 65535 {
		return fmt.Errorf("invalid plugin configuration or primary port")
	}
	return s.db.Model(&Server{}).Where("id = ?", id).Updates(map[string]any{
		"configuration": string(configuration), "configuration_revision": gorm.Expr("configuration_revision + 1"),
		"endpoints": encodeEndpoints(endpoints), "port": primaryPort,
	}).Error
}

func (s *GormStore) GetPluginConfiguration(pluginID string) (json.RawMessage, uint64, error) {
	if strings.TrimSpace(pluginID) == "" {
		return nil, 0, fmt.Errorf("plugin id is required")
	}
	record := PluginConfiguration{PluginID: pluginID, Configuration: "{}"}
	if err := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&record).Error; err != nil {
		return nil, 0, err
	}
	if err := s.db.First(&record, "plugin_id = ?", pluginID).Error; err != nil {
		return nil, 0, err
	}
	if !validPluginConfiguration(json.RawMessage(record.Configuration)) {
		return nil, 0, fmt.Errorf("invalid stored plugin configuration")
	}
	return json.RawMessage(record.Configuration), record.ConfigurationRevision, nil
}

func (s *GormStore) UpdatePluginGlobalConfiguration(pluginID string, revision uint64, configuration json.RawMessage) error {
	if strings.TrimSpace(pluginID) == "" || !validPluginConfiguration(configuration) {
		return fmt.Errorf("invalid plugin configuration")
	}
	if _, _, err := s.GetPluginConfiguration(pluginID); err != nil {
		return err
	}
	result := s.db.Model(&PluginConfiguration{}).
		Where("plugin_id = ? AND configuration_revision = ?", pluginID, revision).
		Updates(map[string]any{"configuration": string(configuration), "configuration_revision": gorm.Expr("configuration_revision + 1")})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrStalePluginConfiguration
	}
	return nil
}

// MigrateSettingToPluginConfiguration copies a legacy secret before deleting its old global setting.
// If the destination already has a different non-empty value, both values are retained.
func (s *GormStore) MigrateSettingToPluginConfiguration(settingKey, pluginID, property string) error {
	if settingKey == "" || strings.TrimSpace(pluginID) == "" || property == "" {
		return fmt.Errorf("invalid plugin configuration migration")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var legacy Setting
		if err := tx.First(&legacy, "key = ?", settingKey).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		value := strings.TrimSpace(legacy.Value)
		if value == "" {
			return tx.Delete(&Setting{}, "key = ?", settingKey).Error
		}

		configuration := PluginConfiguration{PluginID: pluginID, Configuration: "{}"}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&configuration).Error; err != nil {
			return err
		}
		if err := tx.First(&configuration, "plugin_id = ?", pluginID).Error; err != nil {
			return err
		}
		var settings map[string]any
		if err := json.Unmarshal([]byte(configuration.Configuration), &settings); err != nil || settings == nil {
			return fmt.Errorf("invalid stored plugin configuration")
		}
		if current, ok := settings[property]; ok {
			if text, ok := current.(string); !ok || (text != "" && text != value) {
				return ErrPluginConfigurationConflict
			}
			if current == value {
				return tx.Delete(&Setting{}, "key = ?", settingKey).Error
			}
		}
		settings[property] = value
		encoded, err := json.Marshal(settings)
		if err != nil {
			return err
		}
		if err = tx.Model(&PluginConfiguration{}).Where("plugin_id = ?", pluginID).Updates(map[string]any{
			"configuration": string(encoded), "configuration_revision": gorm.Expr("configuration_revision + 1"),
		}).Error; err != nil {
			return err
		}
		return tx.Delete(&Setting{}, "key = ?", settingKey).Error
	})
}

func (s *GormStore) ServersForPlugin(id string) ([]domain.Server, error) {
	records, err := s.ListServers()
	if err != nil {
		return nil, err
	}
	result := make([]domain.Server, 0)
	for _, record := range records {
		if record.PluginID == id {
			result = append(result, record)
		}
	}
	return result, nil
}

// UpdatePluginSettings commits server display metadata and the plugin configuration together.
func (s *GormStore) UpdatePluginSettings(id, name string, folderName *string, configuration json.RawMessage) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		transaction := &GormStore{db: tx}
		if err := transaction.UpdateServer(id, &name, folderName); err != nil {
			return err
		}
		return transaction.UpdatePluginConfiguration(id, configuration)
	})
}

func encodeEndpoints(endpoints []sdk.Endpoint) string {
	raw, _ := json.Marshal(endpoints)
	return string(raw)
}
func decodeEndpoints(raw string) []sdk.Endpoint {
	var endpoints []sdk.Endpoint
	_ = json.Unmarshal([]byte(raw), &endpoints)
	return endpoints
}
func (s *GormStore) UpdateServerEndpoints(id string, endpoints []sdk.Endpoint) error {
	updates := map[string]any{"endpoints": encodeEndpoints(endpoints)}
	if len(endpoints) > 0 {
		// New allocations set the declared primary legacy port at create/save.
		// Preserve it on start; only backfill old records with no endpoint JSON.
		updates["port"] = gorm.Expr("CASE WHEN endpoints IS NULL OR endpoints = '' OR endpoints = 'null' THEN ? ELSE port END", endpoints[0].Port)
	}
	return s.db.Model(&Server{}).Where("id = ?", id).Updates(updates).Error
}
