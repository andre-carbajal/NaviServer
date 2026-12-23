package storage

import (
	"encoding/json"
	"errors"
	"time"

	"naviserver/internal/domain"

	"gorm.io/gorm"
)

type UserSession struct {
	ID         string     `gorm:"primaryKey"`
	UserID     string     `gorm:"index;not null"`
	UserAgent  string     `gorm:"not null;default:''"`
	IPAddress  string     `gorm:"not null;default:''"`
	CreatedAt  time.Time  `gorm:"not null"`
	LastUsedAt time.Time  `gorm:"not null"`
	ExpiresAt  time.Time  `gorm:"not null"`
	RevokedAt  *time.Time `gorm:"index"`
}

type UserAPIKey struct {
	ID         string     `gorm:"primaryKey"`
	UserID     string     `gorm:"index;not null"`
	Name       string     `gorm:"not null"`
	Prefix     string     `gorm:"not null"`
	KeyHash    string     `gorm:"uniqueIndex;not null"`
	Scopes     string     `gorm:"not null;default:'[]'"`
	ExpiresAt  *time.Time
	LastUsedAt *time.Time
	CreatedAt  time.Time `gorm:"not null"`
}

// migrateLegacyPermissions idempotently populates the granular permissions JSON
// column for any legacy permission rows where permissions is empty/null.
func (s *GormStore) migrateLegacyPermissions() error {
	var rows []Permission
	if err := s.db.Where("permissions = '' OR permissions IS NULL").Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			granular := domain.LegacyToGranularPermissions(row.CanViewConsole, row.CanControlPower)
			raw, err := json.Marshal(granular)
			if err != nil {
				return err
			}
			if err := tx.Model(&Permission{}).
				Where("user_id = ? AND server_id = ?", row.UserID, row.ServerID).
				Update("permissions", string(raw)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// --- 2FA / TOTP ---

func (s *GormStore) SetUserTOTPSecret(userID, secret string) error {
	return s.db.Model(&User{}).Where("id = ?", userID).Updates(map[string]any{
		"totp_secret":  secret,
		"totp_enabled": false,
	}).Error
}

func (s *GormStore) EnableUserTOTP(userID string, recoveryCodeHashes []string) error {
	raw, err := json.Marshal(recoveryCodeHashes)
	if err != nil {
		return err
	}
	return s.db.Model(&User{}).Where("id = ?", userID).Updates(map[string]any{
		"totp_enabled":   true,
		"recovery_codes": string(raw),
	}).Error
}

func (s *GormStore) UpdateUserRecoveryCodes(userID string, recoveryCodeHashes []string) error {
	raw, err := json.Marshal(recoveryCodeHashes)
	if err != nil {
		return err
	}
	return s.db.Model(&User{}).Where("id = ?", userID).Update("recovery_codes", string(raw)).Error
}

func (s *GormStore) DisableUserTOTP(userID string) error {
	return s.db.Model(&User{}).Where("id = ?", userID).Updates(map[string]any{
		"totp_enabled":   false,
		"totp_secret":    "",
		"recovery_codes": "",
	}).Error
}

// --- User Sessions ---

func (s *GormStore) CreateSession(session *domain.UserSession) error {
	rec := &UserSession{
		ID:         session.ID,
		UserID:     session.UserID,
		UserAgent:  session.UserAgent,
		IPAddress:  session.IPAddress,
		CreatedAt:  session.CreatedAt,
		LastUsedAt: session.LastUsedAt,
		ExpiresAt:  session.ExpiresAt,
		RevokedAt:  session.RevokedAt,
	}
	return s.db.Create(rec).Error
}

func (s *GormStore) GetSession(id string) (*domain.UserSession, error) {
	var rec UserSession
	err := s.db.Where("id = ?", id).First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &domain.UserSession{
		ID:         rec.ID,
		UserID:     rec.UserID,
		UserAgent:  rec.UserAgent,
		IPAddress:  rec.IPAddress,
		CreatedAt:  rec.CreatedAt,
		LastUsedAt: rec.LastUsedAt,
		ExpiresAt:  rec.ExpiresAt,
		RevokedAt:  rec.RevokedAt,
	}, nil
}

func (s *GormStore) ListActiveSessions(userID string) ([]domain.UserSession, error) {
	var recs []UserSession
	now := time.Now().UTC()
	if err := s.db.
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, now).
		Order("last_used_at desc").
		Find(&recs).Error; err != nil {
		return nil, err
	}
	sessions := make([]domain.UserSession, 0, len(recs))
	for _, rec := range recs {
		sessions = append(sessions, domain.UserSession{
			ID:         rec.ID,
			UserID:     rec.UserID,
			UserAgent:  rec.UserAgent,
			IPAddress:  rec.IPAddress,
			CreatedAt:  rec.CreatedAt,
			LastUsedAt: rec.LastUsedAt,
			ExpiresAt:  rec.ExpiresAt,
			RevokedAt:  rec.RevokedAt,
		})
	}
	return sessions, nil
}

func (s *GormStore) TouchSession(id string, at time.Time) error {
	return s.db.Model(&UserSession{}).Where("id = ? AND revoked_at IS NULL", id).Update("last_used_at", at).Error
}

func (s *GormStore) RevokeSession(id string) error {
	now := time.Now().UTC()
	return s.db.Model(&UserSession{}).Where("id = ?", id).Update("revoked_at", &now).Error
}

func (s *GormStore) IsSessionRevoked(id string) (bool, error) {
	sess, err := s.GetSession(id)
	if err != nil {
		return true, err
	}
	if sess == nil {
		return true, nil
	}
	if sess.RevokedAt != nil {
		return true, nil
	}
	if !sess.ExpiresAt.IsZero() && time.Now().UTC().After(sess.ExpiresAt) {
		return true, nil
	}
	return false, nil
}

// --- Personal API Keys ---

func (s *GormStore) CreateAPIKey(key *domain.UserAPIKey) error {
	scopes := key.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	rawScopes, err := json.Marshal(scopes)
	if err != nil {
		return err
	}
	rec := &UserAPIKey{
		ID:         key.ID,
		UserID:     key.UserID,
		Name:       key.Name,
		Prefix:     key.Prefix,
		KeyHash:    key.KeyHash,
		Scopes:     string(rawScopes),
		ExpiresAt:  key.ExpiresAt,
		LastUsedAt: key.LastUsedAt,
		CreatedAt:  key.CreatedAt,
	}
	return s.db.Create(rec).Error
}

func toDomainAPIKey(rec UserAPIKey) domain.UserAPIKey {
	var scopes []string
	if rec.Scopes != "" {
		_ = json.Unmarshal([]byte(rec.Scopes), &scopes)
	}
	if scopes == nil {
		scopes = []string{}
	}
	return domain.UserAPIKey{
		ID:         rec.ID,
		UserID:     rec.UserID,
		Name:       rec.Name,
		Prefix:     rec.Prefix,
		KeyHash:    rec.KeyHash,
		Scopes:     scopes,
		ExpiresAt:  rec.ExpiresAt,
		LastUsedAt: rec.LastUsedAt,
		CreatedAt:  rec.CreatedAt,
	}
}

func (s *GormStore) GetAPIKeyByHash(hash string) (*domain.UserAPIKey, error) {
	var rec UserAPIKey
	err := s.db.Where("key_hash = ?", hash).First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	key := toDomainAPIKey(rec)
	return &key, nil
}

func (s *GormStore) GetAPIKeyByID(id string) (*domain.UserAPIKey, error) {
	var rec UserAPIKey
	err := s.db.Where("id = ?", id).First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	key := toDomainAPIKey(rec)
	return &key, nil
}

func (s *GormStore) ListAPIKeys(userID string) ([]domain.UserAPIKey, error) {
	var recs []UserAPIKey
	if err := s.db.Where("user_id = ?", userID).Order("created_at desc").Find(&recs).Error; err != nil {
		return nil, err
	}
	keys := make([]domain.UserAPIKey, 0, len(recs))
	for _, rec := range recs {
		keys = append(keys, toDomainAPIKey(rec))
	}
	return keys, nil
}

func (s *GormStore) TouchAPIKey(id string, at time.Time) error {
	return s.db.Model(&UserAPIKey{}).Where("id = ?", id).Update("last_used_at", &at).Error
}

func (s *GormStore) DeleteAPIKey(id string) error {
	return s.db.Delete(&UserAPIKey{}, "id = ?", id).Error
}
