package storage

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"naviserver/internal/audit"
	"naviserver/internal/domain"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type legacyPermissionRow struct {
	UserID          string `gorm:"primaryKey"`
	ServerID        string `gorm:"primaryKey"`
	CanViewConsole  bool
	CanControlPower bool
}

func (legacyPermissionRow) TableName() string { return "permissions" }

func TestLegacyPermissionMigrationIsIdempotentAndPreservesCustomGranularPerms(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "rbac_migration.db")

	// Seed a legacy database without the permissions JSON column.
	legacyDB, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	if err := legacyDB.AutoMigrate(&legacyPermissionRow{}); err != nil {
		t.Fatalf("migrate legacy table: %v", err)
	}
	legacyRows := []legacyPermissionRow{
		{UserID: "u-console", ServerID: "srv-1", CanViewConsole: true, CanControlPower: false},
		{UserID: "u-power", ServerID: "srv-1", CanViewConsole: false, CanControlPower: true},
		{UserID: "u-both", ServerID: "srv-1", CanViewConsole: true, CanControlPower: true},
		{UserID: "u-none", ServerID: "srv-1", CanViewConsole: false, CanControlPower: false},
	}
	for _, row := range legacyRows {
		if err := legacyDB.Create(&row).Error; err != nil {
			t.Fatalf("seed legacy permission: %v", err)
		}
	}
	sqlDB, _ := legacyDB.DB()
	_ = sqlDB.Close()

	// Run NewGormStore twice to verify idempotency.
	for pass := 1; pass <= 2; pass++ {
		store, err := NewGormStore(dbPath)
		if err != nil {
			t.Fatalf("pass %d NewGormStore: %v", pass, err)
		}

		perms, err := store.GetPermissions("u-console")
		if err != nil || len(perms) != 1 {
			t.Fatalf("pass %d u-console perms: %#v %v", pass, perms, err)
		}
		wantConsole := []string{
			domain.PermConsoleRead,
			domain.PermConsoleWrite,
			domain.PermFilesRead,
			domain.PermFilesWrite,
			domain.PermAddonsManage,
			domain.PermLinksManage,
		}
		if !slices.Equal(perms[0].Permissions, wantConsole) {
			t.Fatalf("pass %d u-console permissions = %v, want %v", pass, perms[0].Permissions, wantConsole)
		}

		powerPerms, err := store.GetPermissions("u-power")
		if err != nil || len(powerPerms) != 1 {
			t.Fatalf("pass %d u-power perms: %#v %v", pass, powerPerms, err)
		}
		wantPower := []string{
			domain.PermPowerControl,
			domain.PermBackupsRead,
			domain.PermBackupsManage,
		}
		if !slices.Equal(powerPerms[0].Permissions, wantPower) {
			t.Fatalf("pass %d u-power permissions = %v, want %v", pass, powerPerms[0].Permissions, wantPower)
		}

		nonePerms, err := store.GetPermissions("u-none")
		if err != nil || len(nonePerms) != 1 || len(nonePerms[0].Permissions) != 0 {
			t.Fatalf("pass %d u-none perms = %#v %v", pass, nonePerms, err)
		}

		// On pass 1, set custom granular permissions and ensure pass 2 preserves them.
		if pass == 1 {
			if err := store.SetUserPermissions("u-custom", []domain.Permission{
				{UserID: "u-custom", ServerID: "srv-1", Permissions: []string{domain.PermFilesRead, domain.PermSettingsEdit}},
			}); err != nil {
				t.Fatalf("SetUserPermissions: %v", err)
			}
		} else {
			customPerms, err := store.GetPermissions("u-custom")
			if err != nil || len(customPerms) != 1 {
				t.Fatalf("pass 2 u-custom perms: %#v %v", customPerms, err)
			}
			wantCustom := []string{domain.PermFilesRead, domain.PermSettingsEdit}
			if !slices.Equal(customPerms[0].Permissions, wantCustom) {
				t.Fatalf("pass 2 u-custom = %v, want %v", customPerms[0].Permissions, wantCustom)
			}
		}

		_ = store.Close()
	}
}

func TestSessionsAPIKeysAndAuditLogsStorage(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "security_store.db")
	store, err := NewGormStore(dbPath)
	if err != nil {
		t.Fatalf("NewGormStore: %v", err)
	}
	defer store.Close()

	now := time.Now().UTC()
	sess := &domain.UserSession{
		ID:         "jti-1",
		UserID:     "user-1",
		UserAgent:  "TestAgent/1.0",
		IPAddress:  "127.0.0.1",
		CreatedAt:  now,
		LastUsedAt: now,
		ExpiresAt:  now.Add(24 * time.Hour),
	}
	if err := store.CreateSession(sess); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	revoked, err := store.IsSessionRevoked("jti-1")
	if err != nil || revoked {
		t.Fatalf("expected active session, got revoked=%v err=%v", revoked, err)
	}
	active, err := store.ListActiveSessions("user-1")
	if err != nil || len(active) != 1 {
		t.Fatalf("expected 1 active session, got %#v %v", active, err)
	}
	if err := store.RevokeSession("jti-1"); err != nil {
		t.Fatalf("RevokeSession: %v", err)
	}
	revoked, err = store.IsSessionRevoked("jti-1")
	if err != nil || !revoked {
		t.Fatalf("expected revoked session, got revoked=%v err=%v", revoked, err)
	}
	active, _ = store.ListActiveSessions("user-1")
	if len(active) != 0 {
		t.Fatalf("expected 0 active sessions after revoke, got %d", len(active))
	}

	// API Keys
	apiKey := &domain.UserAPIKey{
		ID:        "key-1",
		UserID:    "user-1",
		Name:      "CI Deploy",
		Prefix:    "nvs_12345678",
		KeyHash:   "deadbeef",
		Scopes:    []string{domain.PermFilesRead, domain.PermPowerControl},
		CreatedAt: now,
	}
	if err := store.CreateAPIKey(apiKey); err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	found, err := store.GetAPIKeyByHash("deadbeef")
	if err != nil || found == nil || found.ID != "key-1" || len(found.Scopes) != 2 {
		t.Fatalf("GetAPIKeyByHash = %#v %v", found, err)
	}
	if err := store.DeleteAPIKey("key-1"); err != nil {
		t.Fatalf("DeleteAPIKey: %v", err)
	}
	found, _ = store.GetAPIKeyByHash("deadbeef")
	if found != nil {
		t.Fatalf("expected deleted API key to return nil, got %#v", found)
	}

	// Audit logs
	_ = store.CreateActivityLog(&audit.ActivityLog{
		ID:            "log-1",
		Timestamp:     now.Add(-time.Minute),
		ActorUserID:   "user-1",
		ActorUsername: "alice",
		ActorIP:       "10.0.0.1",
		Action:        "server.start",
		ResourceType:  "server",
		ResourceID:    "srv-1",
		ServerID:      "srv-1",
	})
	_ = store.CreateActivityLog(&audit.ActivityLog{
		ID:            "log-2",
		Timestamp:     now,
		ActorUserID:   "user-2",
		ActorUsername: "bob",
		ActorIP:       "10.0.0.2",
		Action:        "file.write",
		ResourceType:  "file",
		ResourceID:    "/server.properties",
		ServerID:      "srv-2",
		Metadata:      map[string]any{"path": "/server.properties"},
	})

	logs, total, err := store.ListActivityLogs(audit.Filter{Action: "file.write"})
	if err != nil || total != 1 || len(logs) != 1 || logs[0].ActorUsername != "bob" {
		t.Fatalf("filtered audit logs = %#v total=%d err=%v", logs, total, err)
	}
	logs, total, err = store.ListActivityLogs(audit.Filter{ServerID: "srv-1"})
	if err != nil || total != 1 || len(logs) != 1 || logs[0].Action != "server.start" {
		t.Fatalf("server audit logs = %#v total=%d err=%v", logs, total, err)
	}
}
