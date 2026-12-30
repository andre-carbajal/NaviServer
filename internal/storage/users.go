package storage

import (
	"encoding/json"
	"errors"
	"naviserver/internal/domain"

	"gorm.io/gorm"
)

type User struct {
	ID            string `gorm:"primaryKey"`
	Username      string `gorm:"uniqueIndex"`
	Password      string
	Role          string
	TOTPEnabled   bool   `gorm:"not null;default:false"`
	TOTPSecret    string `gorm:"not null;default:''"`
	RecoveryCodes string `gorm:"not null;default:''"`
}

type Permission struct {
	UserID          string `gorm:"primaryKey"`
	ServerID        string `gorm:"primaryKey"`
	CanViewConsole  bool
	CanControlPower bool
	Permissions     string `gorm:"not null;default:''"`
}

var ErrSetupAlreadyCompleted = errors.New("setup already completed")

func (s *GormStore) CreateUser(user *domain.User) error {
	return createUserTx(s.db, user)
}

func (s *GormStore) CreateInitialAdminUser(user *domain.User) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&User{}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrSetupAlreadyCompleted
		}
		return createUserTx(tx, user)
	})
}

func createUserTx(db *gorm.DB, user *domain.User) error {
	recoveryJSON := ""
	if len(user.RecoveryCodes) > 0 {
		if b, err := json.Marshal(user.RecoveryCodes); err == nil {
			recoveryJSON = string(b)
		}
	}
	gormUser := &User{
		ID:            user.ID,
		Username:      user.Username,
		Password:      user.Password,
		Role:          user.Role,
		TOTPEnabled:   user.TOTPEnabled,
		TOTPSecret:    user.TOTPSecret,
		RecoveryCodes: recoveryJSON,
	}
	return db.Create(gormUser).Error
}

func toDomainUser(gormUser User, includeSecrets bool) *domain.User {
	u := &domain.User{
		ID:          gormUser.ID,
		Username:    gormUser.Username,
		Role:        gormUser.Role,
		TOTPEnabled: gormUser.TOTPEnabled,
	}
	if includeSecrets {
		u.Password = gormUser.Password
		u.TOTPSecret = gormUser.TOTPSecret
		if gormUser.RecoveryCodes != "" {
			var codes []string
			if err := json.Unmarshal([]byte(gormUser.RecoveryCodes), &codes); err == nil {
				u.RecoveryCodes = codes
			}
		}
	}
	return u
}

func (s *GormStore) GetUserByUsername(username string) (*domain.User, error) {
	var gormUser User
	err := s.db.Where("username = ?", username).First(&gormUser).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toDomainUser(gormUser, true), nil
}

func (s *GormStore) GetUserByID(id string) (*domain.User, error) {
	var gormUser User
	err := s.db.Where("id = ?", id).First(&gormUser).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return toDomainUser(gormUser, true), nil
}

func (s *GormStore) ListUsers() ([]domain.User, error) {
	var gormUsers []User
	if err := s.db.Find(&gormUsers).Error; err != nil {
		return nil, err
	}
	var users []domain.User
	for _, u := range gormUsers {
		users = append(users, *toDomainUser(u, false))
	}
	return users, nil
}

func (s *GormStore) DeleteUser(id string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&User{}, "id = ?", id).Error; err != nil {
			return err
		}
		if err := tx.Delete(&Permission{}, "user_id = ?", id).Error; err != nil {
			return err
		}
		if err := tx.Delete(&UserSession{}, "user_id = ?", id).Error; err != nil {
			return err
		}
		if err := tx.Delete(&UserAPIKey{}, "user_id = ?", id).Error; err != nil {
			return err
		}
		if err := tx.Delete(&UserSSHKeyRecord{}, "user_id = ?", id).Error; err != nil {
			return err
		}
		return nil
	})
}

func (s *GormStore) UpdatePassword(userID, hashedPassword string) error {
	return s.db.Model(&User{}).Where("id = ?", userID).Update("password", hashedPassword).Error
}

func (s *GormStore) SetPermissions(permissions []domain.Permission) error {
	if len(permissions) == 0 {
		return nil
	}
	grouped := make(map[string][]domain.Permission)
	userOrder := make([]string, 0)
	for _, p := range permissions {
		if _, exists := grouped[p.UserID]; !exists {
			userOrder = append(userOrder, p.UserID)
		}
		grouped[p.UserID] = append(grouped[p.UserID], p)
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		for _, userID := range userOrder {
			if err := replaceUserPermissionsTx(tx, userID, grouped[userID]); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *GormStore) SetUserPermissions(userID string, permissions []domain.Permission) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return replaceUserPermissionsTx(tx, userID, permissions)
	})
}

func replaceUserPermissionsTx(tx *gorm.DB, userID string, permissions []domain.Permission) error {
	if err := tx.Delete(&Permission{}, "user_id = ?", userID).Error; err != nil {
		return err
	}

	for _, p := range permissions {
		if p.UserID == "" {
			p.UserID = userID
		}
		p.Normalize()
		rawPerms, err := json.Marshal(p.Permissions)
		if err != nil {
			return err
		}
		gormPerm := Permission{
			UserID:          p.UserID,
			ServerID:        p.ServerID,
			CanViewConsole:  p.CanViewConsole,
			CanControlPower: p.CanControlPower,
			Permissions:     string(rawPerms),
		}
		if err := tx.Save(&gormPerm).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *GormStore) GetPermissions(userID string) ([]domain.Permission, error) {
	var gormPerms []Permission
	if err := s.db.Where("user_id = ?", userID).Find(&gormPerms).Error; err != nil {
		return nil, err
	}
	perms := make([]domain.Permission, 0, len(gormPerms))
	for _, p := range gormPerms {
		dp := domain.Permission{
			UserID:          p.UserID,
			ServerID:        p.ServerID,
			CanViewConsole:  p.CanViewConsole,
			CanControlPower: p.CanControlPower,
		}
		if p.Permissions != "" {
			var list []string
			if err := json.Unmarshal([]byte(p.Permissions), &list); err == nil {
				dp.Permissions = list
			}
		}
		dp.Normalize()
		perms = append(perms, dp)
	}
	return perms, nil
}
