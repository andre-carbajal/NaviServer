package storage

import (
	"errors"
	"time"

	"naviserver/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrDuplicateSSHKey = errors.New("ssh key already registered")

type UserSSHKeyRecord struct {
	ID          string     `gorm:"primaryKey"`
	UserID      string     `gorm:"index;uniqueIndex:idx_user_ssh_key_user_fp;not null"`
	Name        string     `gorm:"not null"`
	PublicKey   string     `gorm:"not null"`
	Fingerprint string     `gorm:"index;uniqueIndex:idx_user_ssh_key_user_fp;not null"`
	LastUsedAt  *time.Time
	CreatedAt   time.Time  `gorm:"not null"`
}

func (UserSSHKeyRecord) TableName() string {
	return "user_ssh_keys"
}

func toDomainSSHKey(rec UserSSHKeyRecord) domain.UserSSHKey {
	return domain.UserSSHKey{
		ID:          rec.ID,
		UserID:      rec.UserID,
		Name:        rec.Name,
		PublicKey:   rec.PublicKey,
		Fingerprint: rec.Fingerprint,
		LastUsedAt:  rec.LastUsedAt,
		CreatedAt:   rec.CreatedAt,
	}
}

func (s *GormStore) CreateUserSSHKey(key *domain.UserSSHKey) error {
	if key.ID == "" {
		key.ID = uuid.NewString()
	}
	if key.CreatedAt.IsZero() {
		key.CreatedAt = time.Now().UTC()
	}

	existing, err := s.GetUserSSHKeyByFingerprint(key.UserID, key.Fingerprint)
	if err != nil {
		return err
	}
	if existing != nil {
		return ErrDuplicateSSHKey
	}

	rec := &UserSSHKeyRecord{
		ID:          key.ID,
		UserID:      key.UserID,
		Name:        key.Name,
		PublicKey:   key.PublicKey,
		Fingerprint: key.Fingerprint,
		LastUsedAt:  key.LastUsedAt,
		CreatedAt:   key.CreatedAt,
	}
	if err := s.db.Create(rec).Error; err != nil {
		return err
	}
	return nil
}

func (s *GormStore) ListUserSSHKeys(userID string) ([]domain.UserSSHKey, error) {
	var recs []UserSSHKeyRecord
	if err := s.db.Where("user_id = ?", userID).Order("created_at desc").Find(&recs).Error; err != nil {
		return nil, err
	}
	keys := make([]domain.UserSSHKey, 0, len(recs))
	for _, rec := range recs {
		keys = append(keys, toDomainSSHKey(rec))
	}
	return keys, nil
}

func (s *GormStore) GetUserSSHKeyByID(id string) (*domain.UserSSHKey, error) {
	var rec UserSSHKeyRecord
	err := s.db.Where("id = ?", id).First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	key := toDomainSSHKey(rec)
	return &key, nil
}

func (s *GormStore) GetUserSSHKeyByFingerprint(userID, fingerprint string) (*domain.UserSSHKey, error) {
	var rec UserSSHKeyRecord
	err := s.db.Where("user_id = ? AND fingerprint = ?", userID, fingerprint).First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	key := toDomainSSHKey(rec)
	return &key, nil
}

func (s *GormStore) TouchUserSSHKey(id string, at time.Time) error {
	return s.db.Model(&UserSSHKeyRecord{}).Where("id = ?", id).Update("last_used_at", &at).Error
}

func (s *GormStore) DeleteUserSSHKey(id string) error {
	res := s.db.Delete(&UserSSHKeyRecord{}, "id = ?", id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("ssh key not found")
	}
	return nil
}
