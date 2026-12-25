package backup

import (
	"context"
	"errors"
	"fmt"
	"naviserver/internal/logging"
	"time"
)

const (
	MinAutoBackupIntervalMinutes = 5
	MaxAutoBackupIntervalMinutes = 30 * 24 * 60
)

func ParseAutoBackupInterval(intervalValue int, intervalUnit string) (time.Duration, error) {
	if intervalValue <= 0 {
		return 0, fmt.Errorf("interval value must be greater than 0")
	}

	var multiplier time.Duration
	switch intervalUnit {
	case "minute":
		multiplier = time.Minute
	case "hour":
		multiplier = time.Hour
	case "day":
		multiplier = 24 * time.Hour
	default:
		return 0, fmt.Errorf("invalid interval unit: %s", intervalUnit)
	}

	duration := time.Duration(intervalValue) * multiplier
	minDuration := time.Duration(MinAutoBackupIntervalMinutes) * time.Minute
	maxDuration := time.Duration(MaxAutoBackupIntervalMinutes) * time.Minute

	if duration < minDuration {
		return 0, fmt.Errorf("interval must be at least %d minutes", MinAutoBackupIntervalMinutes)
	}
	if duration > maxDuration {
		return 0, fmt.Errorf("interval cannot exceed 30 days")
	}

	return duration, nil
}

func (m *Manager) UpdateAutoBackupConfig(serverID string, enabled bool, intervalValue int, intervalUnit string, maxBackups int) error {
	if maxBackups <= 0 {
		return fmt.Errorf("max backups must be greater than 0")
	}

	if _, err := ParseAutoBackupInterval(intervalValue, intervalUnit); err != nil {
		return err
	}

	srv, err := m.Store.GetServerByID(serverID)
	if err != nil {
		return err
	}
	if srv == nil {
		return fmt.Errorf("server not found")
	}

	lastRunAt := srv.AutoBackupLastRunAt
	if enabled {
		now := time.Now().UTC()
		lastRunAt = &now
	}

	return m.Store.UpdateServerAutoBackupConfig(serverID, enabled, intervalValue, intervalUnit, maxBackups, lastRunAt)
}

func (m *Manager) StartAutoBackupScheduler(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)

	go func() {
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.runAutoBackupCycle(ctx)
			}
		}
	}()
}

func (m *Manager) runAutoBackupCycle(ctx context.Context) {
	servers, err := m.Store.ListServers()
	if err != nil {
		logging.Component("backup").Warn("auto backup cycle: list servers failed", "err", err)
		return
	}

	now := time.Now().UTC()
	for _, srv := range servers {
		if !srv.AutoBackupEnabled || (srv.Status != "STOPPED" && srv.Status != "RUNNING") {
			continue
		}

		interval, err := ParseAutoBackupInterval(
			srv.AutoBackupIntervalValue,
			srv.AutoBackupIntervalUnit,
		)
		if err != nil {
			logging.Component("backup").Warn("auto backup cycle: invalid config", "server_id", srv.ID, "err", err)
			continue
		}

		if srv.AutoBackupLastRunAt != nil && now.Before(srv.AutoBackupLastRunAt.Add(interval)) {
			continue
		}

		if !m.acquireAutoBackupLock(srv.ID) {
			continue
		}

		go func(serverID string) {
			defer m.releaseAutoBackupLock(serverID)

			_, err := m.CreateBackup(ctx, serverID, "", "auto", nil)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				logging.Component("backup").Warn("auto backup failed", "server_id", serverID, "err", err)
				return
			}

			if err := m.Store.UpdateServerAutoBackupLastRun(serverID, time.Now().UTC()); err != nil {
				logging.Component("backup").Warn("auto backup last_run update failed", "server_id", serverID, "err", err)
			}
		}(srv.ID)
	}
}

func (m *Manager) acquireAutoBackupLock(serverID string) bool {
	m.activeAutoBackupsMu.Lock()
	defer m.activeAutoBackupsMu.Unlock()

	if _, exists := m.activeAutoBackups[serverID]; exists {
		return false
	}
	m.activeAutoBackups[serverID] = struct{}{}
	return true
}

func (m *Manager) releaseAutoBackupLock(serverID string) {
	m.activeAutoBackupsMu.Lock()
	defer m.activeAutoBackupsMu.Unlock()
	delete(m.activeAutoBackups, serverID)
}
