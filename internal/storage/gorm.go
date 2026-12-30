package storage

import (
	"errors"
	"fmt"
	"naviserver/internal/logging"
	"net/url"
	"path/filepath"
	"strings"
	"sync"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type PluginConfiguration struct {
	PluginID              string `gorm:"primaryKey"`
	Configuration         string `gorm:"not null;default:'{}'"`
	ConfigurationRevision uint64 `gorm:"not null;default:0"`
}

var ErrStalePluginConfiguration = errors.New("plugin configuration changed; reload before saving")
var ErrPluginConfigurationConflict = errors.New("legacy and plugin configuration values conflict")

type GormStore struct {
	db        *gorm.DB
	secretMu  sync.RWMutex
	secretKey []byte
}

func (s *GormStore) SetSecretKey(key string) {
	s.secretMu.Lock()
	defer s.secretMu.Unlock()
	if key == "" {
		s.secretKey = nil
		return
	}
	s.secretKey = []byte(key)
}

func (s *GormStore) Close() error {
	db, err := s.db.DB()
	if err != nil {
		return err
	}
	return db.Close()
}

func NewGormStore(path string) (*GormStore, error) {
	newLogger := gormlogger.New(
		logging.GormWriter(),
		gormlogger.Config{
			IgnoreRecordNotFoundError: true,
			ParameterizedQueries:      true,
			LogLevel:                  gormlogger.Error,
		},
	)

	dsn, err := sqliteDSN(path)
	if err != nil {
		return nil, err
	}
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: newLogger})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)

	err = db.AutoMigrate(&Server{}, &Setting{}, &PluginConfiguration{}, &User{}, &Permission{}, &PublicLink{}, &Backup{}, &PluginInventory{}, &OperationRecord{}, &OperationIdempotencyRecord{}, &UserSession{}, &UserAPIKey{}, &UserSSHKeyRecord{}, &ActivityLogRecord{}, &ScheduleRecord{}, &ScheduleTaskRecord{}, &ScheduleRunRecord{}, &WebhookRecord{}, &WebhookDeliveryRecord{}, &PlayitAgentModel{}, &TunnelRecord{})
	if err != nil {
		return nil, fmt.Errorf("error migrating database: %w", err)
	}

	store := &GormStore{db: db}

	if err := store.initDefaultSettings(); err != nil {
		return nil, fmt.Errorf("error initializing settings: %w", err)
	}
	if err := store.migrateLegacyPermissions(); err != nil {
		return nil, fmt.Errorf("error migrating legacy permissions: %w", err)
	}

	return store, nil
}

func sqliteDSN(databasePath string) (string, error) {
	if strings.HasPrefix(databasePath, "file:") {
		dsn, err := url.Parse(databasePath)
		if err != nil {
			return "", fmt.Errorf("invalid SQLite database URI: %w", err)
		}
		query := dsn.Query()
		query.Add("_pragma", "busy_timeout(5000)")
		if !strings.Contains(strings.ToLower(databasePath), ":memory:") {
			query.Add("_pragma", "journal_mode(WAL)")
		}
		dsn.RawQuery = query.Encode()
		return dsn.String(), nil
	}
	if databasePath == ":memory:" {
		return "file::memory:?cache=shared&_pragma=busy_timeout(5000)", nil
	}
	absolutePath, err := filepath.Abs(databasePath)
	if err != nil {
		return "", fmt.Errorf("resolve SQLite database path: %w", err)
	}
	dsn := &url.URL{Scheme: "file", Path: filepath.ToSlash(absolutePath)}
	query := dsn.Query()
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "journal_mode(WAL)")
	dsn.RawQuery = query.Encode()
	return dsn.String(), nil
}
