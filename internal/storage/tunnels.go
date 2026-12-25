package storage

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"naviserver/internal/domain"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const encryptedSecretPrefix = "enc:v1:"

type TunnelRecord struct {
	ID         string    `gorm:"primaryKey"`
	Name       string    `gorm:"not null"`
	Provider   string    `gorm:"not null"`
	ServerID   *string   `gorm:"index"`
	BinaryPath string    `gorm:"not null;default:''"`
	LocalPort  int       `gorm:"not null;default:0"`
	Hostname   string    `gorm:"not null;default:''"`
	Args       string    `gorm:"not null;default:'[]'"`
	Enabled    bool      `gorm:"not null;default:true"`
	AutoStart  bool      `gorm:"not null;default:false"`
	Secret     string    `gorm:"not null;default:''"`
	CreatedAt  time.Time `gorm:"not null"`
	UpdatedAt  time.Time `gorm:"not null"`
}

func (TunnelRecord) TableName() string {
	return "tunnels"
}

func (s *GormStore) tunnelEncryptionKey() [32]byte {
	s.secretMu.RLock()
	raw := s.secretKey
	s.secretMu.RUnlock()
	if len(raw) == 0 {
		raw = []byte("naviserver-default-tunnel-secret-key")
	}
	return sha256.Sum256(raw)
}

func (s *GormStore) encryptTunnelSecret(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	key := s.tunnelEncryptionKey()
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return encryptedSecretPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func (s *GormStore) decryptTunnelSecret(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if !strings.HasPrefix(stored, encryptedSecretPrefix) {
		return stored, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, encryptedSecretPrefix))
	if err != nil {
		return "", fmt.Errorf("invalid encrypted secret encoding: %w", err)
	}
	key := s.tunnelEncryptionKey()
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("invalid encrypted secret payload")
	}
	plaintext, err := gcm.Open(nil, raw[:nonceSize], raw[nonceSize:], nil)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt tunnel secret: %w", err)
	}
	return string(plaintext), nil
}

func (s *GormStore) CreateTunnel(t *domain.Tunnel) error {
	now := time.Now().UTC()
	if t.ID == "" {
		t.ID = uuid.NewString()
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	if t.Args == nil {
		t.Args = []string{}
	}
	t.HasSecret = t.Secret != ""

	argsJSON, err := json.Marshal(t.Args)
	if err != nil {
		return err
	}

	encSecret, err := s.encryptTunnelSecret(t.Secret)
	if err != nil {
		return err
	}

	rec := &TunnelRecord{
		ID:         t.ID,
		Name:       t.Name,
		Provider:   t.Provider,
		ServerID:   t.ServerID,
		BinaryPath: t.BinaryPath,
		LocalPort:  t.LocalPort,
		Hostname:   t.Hostname,
		Args:       string(argsJSON),
		Enabled:    t.Enabled,
		AutoStart:  t.AutoStart,
		Secret:     encSecret,
		CreatedAt:  t.CreatedAt,
		UpdatedAt:  t.UpdatedAt,
	}
	return s.db.Create(rec).Error
}

func (s *GormStore) GetTunnel(id string) (*domain.Tunnel, error) {
	var rec TunnelRecord
	if err := s.db.First(&rec, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return s.tunnelRecordToDomain(rec)
}

func (s *GormStore) ListTunnels() ([]domain.Tunnel, error) {
	var recs []TunnelRecord
	if err := s.db.Order("created_at asc").Find(&recs).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Tunnel, 0, len(recs))
	for _, r := range recs {
		t, err := s.tunnelRecordToDomain(r)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, nil
}

func (s *GormStore) ListTunnelsByServerID(serverID string) ([]domain.Tunnel, error) {
	var recs []TunnelRecord
	if err := s.db.Where("server_id = ?", serverID).Order("created_at asc").Find(&recs).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Tunnel, 0, len(recs))
	for _, r := range recs {
		t, err := s.tunnelRecordToDomain(r)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, nil
}

func (s *GormStore) ListAutoStartTunnels() ([]domain.Tunnel, error) {
	var recs []TunnelRecord
	if err := s.db.Where("enabled = ? AND auto_start = ?", true, true).Order("created_at asc").Find(&recs).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Tunnel, 0, len(recs))
	for _, r := range recs {
		t, err := s.tunnelRecordToDomain(r)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, nil
}

func (s *GormStore) UpdateTunnel(t *domain.Tunnel, updateSecret bool) error {
	t.UpdatedAt = time.Now().UTC()
	if t.Args == nil {
		t.Args = []string{}
	}
	argsJSON, err := json.Marshal(t.Args)
	if err != nil {
		return err
	}
	updates := map[string]any{
		"name":        t.Name,
		"provider":    t.Provider,
		"server_id":   t.ServerID,
		"binary_path": t.BinaryPath,
		"local_port":  t.LocalPort,
		"hostname":    t.Hostname,
		"args":        string(argsJSON),
		"enabled":     t.Enabled,
		"auto_start":  t.AutoStart,
		"updated_at":  t.UpdatedAt,
	}
	if updateSecret {
		encSecret, err := s.encryptTunnelSecret(t.Secret)
		if err != nil {
			return err
		}
		updates["secret"] = encSecret
	}

	res := s.db.Model(&TunnelRecord{}).Where("id = ?", t.ID).Updates(updates)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("tunnel not found")
	}

	if !updateSecret {
		existing, err := s.GetTunnel(t.ID)
		if err == nil && existing != nil {
			t.Secret = existing.Secret
			t.HasSecret = existing.HasSecret
			t.CreatedAt = existing.CreatedAt
		}
	} else {
		t.HasSecret = t.Secret != ""
	}
	return nil
}

func (s *GormStore) DeleteTunnel(id string) error {
	res := s.db.Delete(&TunnelRecord{}, "id = ?", id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return errors.New("tunnel not found")
	}
	return nil
}

func (s *GormStore) DeleteTunnelsByServerID(serverID string) error {
	if strings.TrimSpace(serverID) == "" {
		return nil
	}
	return s.db.Delete(&TunnelRecord{}, "server_id = ?", serverID).Error
}

func (s *GormStore) tunnelRecordToDomain(rec TunnelRecord) (*domain.Tunnel, error) {
	var args []string
	if rec.Args != "" {
		_ = json.Unmarshal([]byte(rec.Args), &args)
	}
	if args == nil {
		args = []string{}
	}
	secret, err := s.decryptTunnelSecret(rec.Secret)
	if err != nil {
		return nil, err
	}
	return &domain.Tunnel{
		ID:         rec.ID,
		Name:       rec.Name,
		Provider:   rec.Provider,
		ServerID:   rec.ServerID,
		BinaryPath: rec.BinaryPath,
		LocalPort:  rec.LocalPort,
		Hostname:   rec.Hostname,
		Args:       args,
		Enabled:    rec.Enabled,
		AutoStart:  rec.AutoStart,
		Secret:     secret,
		HasSecret:  secret != "",
		CreatedAt:  rec.CreatedAt,
		UpdatedAt:  rec.UpdatedAt,
	}, nil
}
