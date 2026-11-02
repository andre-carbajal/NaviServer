package storage

import (
	"gorm.io/gorm"
	"naviserver/internal/domain"
)

// RestorePluginSnapshots changes only records already associated with the plugin;
// identifiers, permissions, links and backup references are never recreated.
func (s *GormStore) RestorePluginSnapshots(id string, records []domain.Server) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, record := range records {
			result := tx.Model(&Server{}).Where("id = ? AND plugin_id = ?", record.ID, id).Updates(map[string]any{
				"endpoints": encodeEndpoints(record.Endpoints), "name": record.Name, "folder_name": record.FolderName, "version": record.Version, "loader": record.Loader, "port": record.Port, "ram": record.RAM, "custom_args": record.CustomArgs, "java_version": record.JavaVersion, "type_id": record.TypeID, "recipe_id": record.RecipeID, "recipe_version": record.RecipeVersion, "recipe_digest": record.RecipeDigest, "configuration": string(record.Configuration), "configuration_revision": record.ConfigurationRevision, "consent": string(record.Consent), "status": "STOPPED",
			})
			if result.Error != nil {
				return result.Error
			}
		}
		return nil
	})
}
