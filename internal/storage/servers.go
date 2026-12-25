package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"naviserver/internal/domain"
	"time"

	"gorm.io/gorm"
)

type Server struct {
	Endpoints             string
	Consent               string
	ConfigurationRevision uint64 `gorm:"not null;default:0"`
	PluginID              string `gorm:"index"`
	TypeID                string
	RecipeID              string `gorm:"index"`
	RecipeVersion         string
	RecipeDigest          string
	Configuration         string
	ID                    string `gorm:"primaryKey"`
	Name                  string
	FolderName            string
	Version               string
	Loader                string
	Port                  int
	RAM                   int
	Status                string
	CustomArgs            string
	JavaVersion           int `gorm:"not null;default:0"`
	CreatedAt             time.Time

	AutoBackupEnabled       bool   `gorm:"not null;default:false"`
	AutoBackupIntervalValue int    `gorm:"not null;default:24"`
	AutoBackupIntervalUnit  string `gorm:"not null;default:hour"`
	AutoBackupMaxBackups    int    `gorm:"not null;default:10"`
	AutoBackupLastRunAt     *time.Time
}

const (
	defaultAutoBackupIntervalValue = 24
	defaultAutoBackupIntervalUnit  = "hour"
	defaultAutoBackupMaxBackups    = 10
)

func normalizeAutoBackupConfig(enabled bool, intervalValue int, intervalUnit string, maxBackups int) (bool, int, string, int) {
	normalizedUnit := intervalUnit
	switch normalizedUnit {
	case "minute", "hour", "day":
	default:
		normalizedUnit = defaultAutoBackupIntervalUnit
	}

	if intervalValue <= 0 {
		intervalValue = defaultAutoBackupIntervalValue
	}

	if maxBackups <= 0 {
		maxBackups = defaultAutoBackupMaxBackups
	}

	return enabled, intervalValue, normalizedUnit, maxBackups
}

func (s *GormStore) SaveServer(srv *domain.Server) error {
	enabled, intervalValue, intervalUnit, maxBackups := normalizeAutoBackupConfig(
		srv.AutoBackupEnabled,
		srv.AutoBackupIntervalValue,
		srv.AutoBackupIntervalUnit,
		srv.AutoBackupMaxBackups,
	)

	gormServer := &Server{
		ID:                      srv.ID,
		Endpoints:               encodeEndpoints(srv.Endpoints),
		Consent:                 string(srv.Consent),
		ConfigurationRevision:   srv.ConfigurationRevision,
		PluginID:                srv.PluginID,
		TypeID:                  srv.TypeID,
		RecipeID:                srv.RecipeID,
		RecipeVersion:           srv.RecipeVersion,
		RecipeDigest:            srv.RecipeDigest,
		Configuration:           string(srv.Configuration),
		Name:                    srv.Name,
		FolderName:              srv.FolderName,
		Version:                 srv.Version,
		Loader:                  srv.Loader,
		Port:                    srv.Port,
		RAM:                     srv.RAM,
		Status:                  srv.Status,
		CustomArgs:              srv.CustomArgs,
		JavaVersion:             srv.JavaVersion,
		CreatedAt:               srv.CreatedAt,
		AutoBackupEnabled:       enabled,
		AutoBackupIntervalValue: intervalValue,
		AutoBackupIntervalUnit:  intervalUnit,
		AutoBackupMaxBackups:    maxBackups,
		AutoBackupLastRunAt:     srv.AutoBackupLastRunAt,
	}

	return s.db.Create(gormServer).Error
}

func (s *GormStore) UpdateServer(id string, name *string, ram *int, customArgs *string, javaVersion *int, folderName *string) error {
	if name == nil && ram == nil && customArgs == nil && javaVersion == nil && folderName == nil {
		return errors.New("no fields to update")
	}

	updates := make(map[string]any)
	if name != nil {
		updates["name"] = *name
	}
	if ram != nil {
		updates["ram"] = *ram
	}
	if customArgs != nil {
		updates["custom_args"] = *customArgs
	}
	if javaVersion != nil {
		updates["java_version"] = *javaVersion
	}
	if folderName != nil {
		updates["folder_name"] = *folderName
	}

	result := s.db.Model(&Server{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("server not found")
	}
	return nil
}

func (s *GormStore) UpdateServerPort(id string, port int) error {
	return s.db.Model(&Server{}).Where("id = ?", id).Update("port", port).Error
}

func (s *GormStore) UpdateServerConsent(id string, consent json.RawMessage) error {
	result := s.db.Model(&Server{}).Where("id = ?", id).Update("consent", string(consent))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("server not found")
	}
	return nil
}

func (s *GormStore) UpdateServerAutoBackupConfig(id string, enabled bool, intervalValue int, intervalUnit string, maxBackups int, lastRunAt *time.Time) error {
	_, normalizedIntervalValue, normalizedIntervalUnit, normalizedMaxBackups := normalizeAutoBackupConfig(
		enabled,
		intervalValue,
		intervalUnit,
		maxBackups,
	)

	updates := map[string]any{
		"auto_backup_enabled":        enabled,
		"auto_backup_interval_value": normalizedIntervalValue,
		"auto_backup_interval_unit":  normalizedIntervalUnit,
		"auto_backup_max_backups":    normalizedMaxBackups,
		"auto_backup_last_run_at":    lastRunAt,
	}

	return s.db.Model(&Server{}).Where("id = ?", id).Updates(updates).Error
}

func (s *GormStore) UpdateServerAutoBackupLastRun(id string, lastRunAt time.Time) error {
	return s.db.Model(&Server{}).Where("id = ?", id).Update("auto_backup_last_run_at", &lastRunAt).Error
}

func (s *GormStore) UpdateServerVersion(id, version string) error {
	return s.db.Model(&Server{}).Where("id = ?", id).Update("version", version).Error
}

func (s *GormStore) ListServers() ([]domain.Server, error) {
	var gormServers []Server
	if err := s.db.Find(&gormServers).Error; err != nil {
		return nil, err
	}

	var servers []domain.Server
	for _, gs := range gormServers {
		enabled, intervalValue, intervalUnit, maxBackups := normalizeAutoBackupConfig(
			gs.AutoBackupEnabled,
			gs.AutoBackupIntervalValue,
			gs.AutoBackupIntervalUnit,
			gs.AutoBackupMaxBackups,
		)

		servers = append(servers, domain.Server{
			ID:                      gs.ID,
			Endpoints:               decodeEndpoints(gs.Endpoints),
			Consent:                 json.RawMessage(gs.Consent),
			ConfigurationRevision:   gs.ConfigurationRevision,
			PluginID:                gs.PluginID,
			TypeID:                  gs.TypeID,
			RecipeID:                gs.RecipeID,
			RecipeVersion:           gs.RecipeVersion,
			RecipeDigest:            gs.RecipeDigest,
			Configuration:           json.RawMessage(gs.Configuration),
			Name:                    gs.Name,
			FolderName:              gs.FolderName,
			Version:                 gs.Version,
			Loader:                  gs.Loader,
			Port:                    gs.Port,
			RAM:                     gs.RAM,
			Status:                  gs.Status,
			CustomArgs:              gs.CustomArgs,
			JavaVersion:             gs.JavaVersion,
			CreatedAt:               gs.CreatedAt,
			AutoBackupEnabled:       enabled,
			AutoBackupIntervalValue: intervalValue,
			AutoBackupIntervalUnit:  intervalUnit,
			AutoBackupMaxBackups:    maxBackups,
			AutoBackupLastRunAt:     gs.AutoBackupLastRunAt,
		})
	}
	return servers, nil
}

func (s *GormStore) GetServerByID(id string) (*domain.Server, error) {
	var gormServer Server
	result := s.db.First(&gormServer, "id = ?", id)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("error querying server: %w", result.Error)
	}

	enabled, intervalValue, intervalUnit, maxBackups := normalizeAutoBackupConfig(
		gormServer.AutoBackupEnabled,
		gormServer.AutoBackupIntervalValue,
		gormServer.AutoBackupIntervalUnit,
		gormServer.AutoBackupMaxBackups,
	)

	return &domain.Server{
		ID:                      gormServer.ID,
		Endpoints:               decodeEndpoints(gormServer.Endpoints),
		Consent:                 json.RawMessage(gormServer.Consent),
		ConfigurationRevision:   gormServer.ConfigurationRevision,
		PluginID:                gormServer.PluginID,
		TypeID:                  gormServer.TypeID,
		RecipeID:                gormServer.RecipeID,
		RecipeVersion:           gormServer.RecipeVersion,
		RecipeDigest:            gormServer.RecipeDigest,
		Configuration:           json.RawMessage(gormServer.Configuration),
		Name:                    gormServer.Name,
		FolderName:              gormServer.FolderName,
		Version:                 gormServer.Version,
		Loader:                  gormServer.Loader,
		Port:                    gormServer.Port,
		RAM:                     gormServer.RAM,
		Status:                  gormServer.Status,
		CustomArgs:              gormServer.CustomArgs,
		JavaVersion:             gormServer.JavaVersion,
		CreatedAt:               gormServer.CreatedAt,
		AutoBackupEnabled:       enabled,
		AutoBackupIntervalValue: intervalValue,
		AutoBackupIntervalUnit:  intervalUnit,
		AutoBackupMaxBackups:    maxBackups,
		AutoBackupLastRunAt:     gormServer.AutoBackupLastRunAt,
	}, nil
}

func (s *GormStore) DeleteServer(id string) error {
	_ = s.DeleteTunnelsByServerID(id)
	return s.db.Delete(&Server{}, "id = ?", id).Error
}

func (s *GormStore) UpdateStatus(id, status string) error {
	return s.db.Model(&Server{}).Where("id = ?", id).Update("status", status).Error
}
