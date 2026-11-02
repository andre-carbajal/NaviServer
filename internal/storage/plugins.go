package storage

import (
	"encoding/json"
	"fmt"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"gorm.io/gorm"
	"naviserver/internal/domain"
)

// MigrateJavaAssociations is additive and idempotent. It never touches game files.
func (s *GormStore) MigrateJavaAssociations() error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var records []Server
		if err := tx.Where("plugin_id = '' OR plugin_id IS NULL").Find(&records).Error; err != nil {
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
	})
}
func (s *GormStore) UpdatePluginConfiguration(id string, configuration json.RawMessage) error {
	if !json.Valid(configuration) {
		return fmt.Errorf("invalid configuration JSON")
	}
	return s.db.Model(&Server{}).Where("id = ?", id).Updates(map[string]any{"configuration": string(configuration), "configuration_revision": gorm.Expr("configuration_revision + 1")}).Error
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

// UpdatePluginSettings commits compatibility DTO fields and the plugin configuration together.
func (s *GormStore) UpdatePluginSettings(id, name string, ram int, args string, javaVersion int, folderName *string, configuration json.RawMessage) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		transaction := &GormStore{db: tx}
		if err := transaction.UpdateServer(id, &name, &ram, &args, &javaVersion, folderName); err != nil {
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
		updates["port"] = endpoints[0].Port
	}
	return s.db.Model(&Server{}).Where("id = ?", id).Updates(updates).Error
}
