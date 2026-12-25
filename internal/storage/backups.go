package storage

import (
	"errors"
	"naviserver/internal/domain"
	"slices"
	"time"

	"gorm.io/gorm"
)

type Backup struct {
	ID             string `gorm:"primaryKey"`
	Name           string `gorm:"uniqueIndex"`
	FileName       string
	ServerID       string `gorm:"index"`
	ServerName     string `gorm:"column:server_name;->"`
	Size           int64
	StorageBackend string `gorm:"not null;default:'local'"`
	CreatedAt      time.Time
	CreatedBy      string
}

func normalizeStorageBackend(backend string) string {
	if backend == "" {
		return "local"
	}
	return backend
}

func (s *GormStore) SaveBackup(backup *domain.Backup) error {
	backend := normalizeStorageBackend(backup.StorageBackend)
	backup.StorageBackend = backend
	gormBackup := &Backup{
		ID:             backup.ID,
		Name:           backup.Name,
		FileName:       backup.FileName,
		ServerID:       backup.ServerID,
		Size:           backup.Size,
		StorageBackend: backend,
		CreatedAt:      backup.CreatedAt,
		CreatedBy:      backup.CreatedBy,
	}
	return s.db.Save(gormBackup).Error
}

func (s *GormStore) UpdateBackup(name, serverID string) error {
	return s.db.Model(&Backup{}).Where("name = ?", name).Update("server_id", serverID).Error
}

func (s *GormStore) ListBackups(serverID, userID, role string) ([]domain.Backup, error) {
	var gormBackups []Backup
	query := s.db.Model(&Backup{}).
		Select("backups.*, servers.name as server_name").
		Joins("left join servers on backups.server_id = servers.id")

	if role != "admin" {
		perms, err := s.GetPermissions(userID)
		if err != nil {
			return nil, err
		}
		permittedServerIDs := make([]string, 0, len(perms))
		for _, p := range perms {
			if p.Has(domain.PermBackupsRead) || p.Has(domain.PermBackupsManage) {
				permittedServerIDs = append(permittedServerIDs, p.ServerID)
			}
		}

		if serverID != "" {
			isPermitted := slices.Contains(permittedServerIDs, serverID)
			if !isPermitted {
				return []domain.Backup{}, nil
			}
			query = query.Where("backups.server_id = ?", serverID)
		} else {
			if len(permittedServerIDs) == 0 {
				return []domain.Backup{}, nil
			}
			query = query.Where("backups.server_id IN ?", permittedServerIDs)
		}
	} else {
		if serverID != "" {
			query = query.Where("backups.server_id = ?", serverID)
		}
	}

	query = query.Order("backups.created_at desc")

	if err := query.Scan(&gormBackups).Error; err != nil {
		return nil, err
	}

	var backups []domain.Backup
	for _, b := range gormBackups {
		backups = append(backups, domain.Backup{
			ID:             b.ID,
			Name:           b.Name,
			FileName:       b.FileName,
			ServerID:       b.ServerID,
			ServerName:     b.ServerName,
			Size:           b.Size,
			StorageBackend: normalizeStorageBackend(b.StorageBackend),
			CreatedAt:      b.CreatedAt,
			CreatedBy:      b.CreatedBy,
		})
	}
	return backups, nil
}

func (s *GormStore) GetBackupByName(name string) (*domain.Backup, error) {
	var b Backup
	if err := s.db.Where("name = ?", name).First(&b).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &domain.Backup{
		ID:             b.ID,
		Name:           b.Name,
		FileName:       b.FileName,
		ServerID:       b.ServerID,
		Size:           b.Size,
		StorageBackend: normalizeStorageBackend(b.StorageBackend),
		CreatedAt:      b.CreatedAt,
		CreatedBy:      b.CreatedBy,
	}, nil
}

func (s *GormStore) DeleteBackup(name string) error {
	return s.db.Delete(&Backup{}, "name = ?", name).Error
}

func (s *GormStore) ListAllBackups() ([]domain.Backup, error) {
	var gormBackups []Backup
	err := s.db.Model(&Backup{}).
		Select("backups.*, servers.name as server_name").
		Joins("left join servers on backups.server_id = servers.id").
		Order("backups.created_at desc").
		Scan(&gormBackups).Error

	if err != nil {
		return nil, err
	}
	var backups []domain.Backup
	for _, b := range gormBackups {
		backups = append(backups, domain.Backup{
			ID:             b.ID,
			Name:           b.Name,
			FileName:       b.FileName,
			ServerID:       b.ServerID,
			ServerName:     b.ServerName,
			Size:           b.Size,
			StorageBackend: normalizeStorageBackend(b.StorageBackend),
			CreatedAt:      b.CreatedAt,
			CreatedBy:      b.CreatedBy,
		})
	}
	return backups, nil
}

func (s *GormStore) ListBackupsByServerID(serverID string) ([]domain.Backup, error) {
	var gormBackups []Backup
	if err := s.db.
		Where("server_id = ?", serverID).
		Order("created_at asc").
		Find(&gormBackups).Error; err != nil {
		return nil, err
	}

	backups := make([]domain.Backup, 0, len(gormBackups))
	for _, b := range gormBackups {
		backups = append(backups, domain.Backup{
			ID:             b.ID,
			Name:           b.Name,
			FileName:       b.FileName,
			ServerID:       b.ServerID,
			ServerName:     b.ServerName,
			Size:           b.Size,
			StorageBackend: normalizeStorageBackend(b.StorageBackend),
			CreatedAt:      b.CreatedAt,
			CreatedBy:      b.CreatedBy,
		})
	}

	return backups, nil
}
