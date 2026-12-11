package notifications

import (
	"context"
	"time"

	"github.com/ATE826/Famigo/backend/internal/chatpreview"
	"github.com/ATE826/Famigo/backend/internal/fieldcrypt"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ATE826/Famigo/backend/internal/httpx"
	"github.com/ATE826/Famigo/backend/internal/models"
)

type Service struct {
	db     *gorm.DB
	cipher *fieldcrypt.Cipher
}

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func NewServiceWithChatPreviews(db *gorm.DB, cipher *fieldcrypt.Cipher) *Service {
	return &Service{db: db, cipher: cipher}
}

// NotifyFamily отправляет уведомление всем участникам семьи, кроме except
// (обычно кроме автора действия: себе уведомление о своём расходе не нужно).
// tx — транзакция действия: уведомление сохранится только вместе с самим действием.
func (s *Service) NotifyFamily(tx *gorm.DB, familyID uuid.UUID, except []uuid.UUID, n Notification) error {
	ids, err := recipients(tx, familyID, nil, except, n.Type)
	if err != nil {
		return err
	}
	return insert(tx, familyID, ids, n)
}

// NotifyUsers — только выбранным участникам семьи (например, участникам события).
// Человек не из этой семьи уведомление не получит, даже если его id есть в списке.
func (s *Service) NotifyUsers(tx *gorm.DB, familyID uuid.UUID, userIDs []uuid.UUID, n Notification) error {
	if len(userIDs) == 0 {
		return nil
	}
	ids, err := recipients(tx, familyID, userIDs, nil, n.Type)
	if err != nil {
		return err
	}
	return insert(tx, familyID, ids, n)
}

func (s *Service) List(ctx context.Context, userID uuid.UUID, before *time.Time, limit int) ([]Item, error) {
	db := s.db.WithContext(ctx)
	items, err := list(db, userID, before, limit)
	if err != nil || s.cipher == nil {
		return items, err
	}
	var ids []uuid.UUID
	for _, item := range items {
		if item.ChatMessageID != nil {
			ids = append(ids, *item.ChatMessageID)
		}
	}
	if len(ids) == 0 {
		return items, nil
	}
	previews, err := chatpreview.Load(db, s.cipher, userID, ids, false)
	if err != nil {
		return nil, err
	}
	for i := range items {
		item := &items[i]
		if item.ChatMessageID != nil {
			preview := previews[*item.ChatMessageID]
			item.Body = optional(preview.Text)
			item.PreviewKind = preview.Kind
		}
	}
	return items, nil
}

func (s *Service) UnreadCount(ctx context.Context, userID uuid.UUID) (int, error) {
	return unreadCount(s.db.WithContext(ctx), userID)
}

func (s *Service) MarkRead(ctx context.Context, userID, id uuid.UUID) error {
	ok, err := markRead(s.db.WithContext(ctx), userID, id)
	if err == nil && !ok {
		return httpx.NotFound("Уведомление не найдено")
	}
	return err
}

func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	return markAllRead(s.db.WithContext(ctx), userID)
}

func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	result := s.db.WithContext(ctx).Where("id=? AND user_id=?", id, userID).Delete(&models.Notification{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return httpx.NotFound("Уведомление не найдено")
	}
	return nil
}
func (s *Service) DeleteAll(ctx context.Context, userID uuid.UUID) error {
	return s.db.WithContext(ctx).Where("user_id=?", userID).Delete(&models.Notification{}).Error
}
