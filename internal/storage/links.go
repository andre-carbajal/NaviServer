package storage

import (
	"errors"
	"naviserver/internal/domain"

	"gorm.io/gorm"
)

type PublicLink struct {
	Token    string `gorm:"primaryKey"`
	ServerID string
	Action   string
}

func (s *GormStore) CreatePublicLink(link *domain.PublicLink) error {
	return s.db.Create(&PublicLink{
		Token:    link.Token,
		ServerID: link.ServerID,
		Action:   link.Action,
	}).Error
}

func (s *GormStore) GetPublicLink(token string) (*domain.PublicLink, error) {
	var l PublicLink
	if err := s.db.Where("token = ?", token).First(&l).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &domain.PublicLink{
		Token:    l.Token,
		ServerID: l.ServerID,
		Action:   l.Action,
	}, nil
}

func (s *GormStore) GetPublicLinkByServerID(serverID string) (*domain.PublicLink, error) {
	var l PublicLink
	if err := s.db.Where("server_id = ?", serverID).First(&l).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &domain.PublicLink{
		Token:    l.Token,
		ServerID: l.ServerID,
		Action:   l.Action,
	}, nil
}

func (s *GormStore) DeletePublicLink(token string) error {
	return s.db.Delete(&PublicLink{}, "token = ?", token).Error
}
