package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	backupstorage "naviserver/internal/backup/storage"
	"strings"
)

const backupStorageSettingKey = "backup_storage_config"

func (m *Manager) GetStorageConfig() (backupstorage.Config, error) {
	cfg := backupstorage.Config{Provider: backupstorage.ProviderLocal}
	if m == nil || m.Store == nil {
		return cfg, nil
	}
	raw, err := m.Store.GetSetting(backupStorageSettingKey)
	if err != nil || strings.TrimSpace(raw) == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return backupstorage.Config{Provider: backupstorage.ProviderLocal}, err
	}
	if cfg.Provider == "" {
		cfg.Provider = backupstorage.ProviderLocal
	}
	return cfg, nil
}

func (m *Manager) SetStorageConfig(cfg backupstorage.Config) error {
	if m == nil || m.Store == nil {
		return errors.New("store is unavailable")
	}
	if cfg.Provider == "" {
		cfg.Provider = backupstorage.ProviderLocal
	}
	if cfg.Provider != backupstorage.ProviderLocal && cfg.Provider != backupstorage.ProviderS3 {
		return fmt.Errorf("unsupported backup storage provider %q", cfg.Provider)
	}
	existing, _ := m.GetStorageConfig()
	if strings.TrimSpace(cfg.SecretAccessKey) == "" {
		cfg.SecretAccessKey = existing.SecretAccessKey
	}
	if cfg.Provider == backupstorage.ProviderS3 {
		if _, err := backupstorage.NewS3Adapter(cfg); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return m.Store.SetSetting(backupStorageSettingKey, string(raw))
}

func (m *Manager) ActiveStorageAdapter() (backupstorage.BackupStorageAdapter, error) {
	if m.StorageAdapterOverride != nil {
		return m.StorageAdapterOverride, nil
	}
	cfg, err := m.GetStorageConfig()
	if err != nil {
		return backupstorage.NewLocalAdapter(m.BackupsPath), nil
	}
	if cfg.Provider == backupstorage.ProviderS3 {
		return backupstorage.NewS3Adapter(cfg)
	}
	return backupstorage.NewLocalAdapter(m.BackupsPath), nil
}

func (m *Manager) AdapterForBackend(backend string) (backupstorage.BackupStorageAdapter, error) {
	if m.StorageAdapterOverride != nil && (backend == "" || backend == m.StorageAdapterOverride.Provider()) {
		return m.StorageAdapterOverride, nil
	}
	if backend == backupstorage.ProviderS3 {
		cfg, err := m.GetStorageConfig()
		if err != nil {
			return nil, err
		}
		return backupstorage.NewS3Adapter(cfg)
	}
	return backupstorage.NewLocalAdapter(m.BackupsPath), nil
}

func (m *Manager) TestStorageConnectivity(ctx context.Context) error {
	adapter, err := m.ActiveStorageAdapter()
	if err != nil {
		return err
	}
	return adapter.TestConnectivity(ctx)
}

func (m *Manager) TestStorageConfig(ctx context.Context, cfg backupstorage.Config) error {
	if strings.TrimSpace(cfg.Provider) == "" {
		return m.TestStorageConnectivity(ctx)
	}
	switch cfg.Provider {
	case backupstorage.ProviderLocal:
		return backupstorage.NewLocalAdapter(m.BackupsPath).TestConnectivity(ctx)
	case backupstorage.ProviderS3:
		if strings.TrimSpace(cfg.SecretAccessKey) == "" {
			if existing, err := m.GetStorageConfig(); err == nil {
				cfg.SecretAccessKey = existing.SecretAccessKey
			}
		}
		adapter, err := backupstorage.NewS3Adapter(cfg)
		if err != nil {
			return err
		}
		return adapter.TestConnectivity(ctx)
	default:
		return fmt.Errorf("unsupported backup storage provider %q", cfg.Provider)
	}
}

func (m *Manager) OpenBackup(ctx context.Context, name string) (io.ReadCloser, int64, error) {
	if strings.Contains(name, "..") {
		return nil, 0, fmt.Errorf("invalid backup name")
	}
	backend := backupstorage.ProviderLocal
	if m.Store != nil {
		if b, err := m.Store.GetBackupByName(name); err == nil && b != nil && b.StorageBackend != "" {
			backend = b.StorageBackend
		}
	}
	adapter, err := m.AdapterForBackend(backend)
	if err != nil {
		return nil, 0, err
	}
	return adapter.Download(ctx, name)
}
