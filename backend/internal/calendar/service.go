package calendar

import (
	"context"
	"encoding/json"
	"github.com/ATE826/Famigo/backend/internal/models"
	"gorm.io/gorm/clause"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ATE826/Famigo/backend/internal/database"
	"github.com/ATE826/Famigo/backend/internal/families"
	"github.com/ATE826/Famigo/backend/internal/httpx"
	"github.com/ATE826/Famigo/backend/internal/notifications"
)

type Service struct {
	db     *gorm.DB
	notify *notifications.Service
}

func NewService(db *gorm.DB, notify *notifications.Service) *Service {
	return &Service{db: db, notify: notify}
}

var errNotFound = httpx.NotFound("Событие не найдено")

func (s *Service) List(ctx context.Context, familyID uuid.UUID, from, to time.Time) ([]Event, error) {
	return list(s.db.WithContext(ctx), familyID, from, to)
}

func (s *Service) Create(ctx context.Context, familyID, userID uuid.UUID, in eventInput) (Event, error) {
	db := s.db.WithContext(ctx)
	var eventID uuid.UUID
	err := db.Transaction(func(tx *gorm.DB) error {
		found, err := countFamilyMembers(tx, familyID, in.MemberIDs)
		if err != nil {
			return err
		}
		if found != len(in.MemberIDs) {
			return httpx.Validation(map[string]string{"memberIds": "Участники должны быть из вашей семьи"})
		}
		eventID, err = insert(tx, familyID, userID, in)
		if err != nil {
			return err
		}
		others := make([]uuid.UUID, 0, len(in.MemberIDs))
		for _, id := range in.MemberIDs {
			if id != userID {
				others = append(others, id)
			}
		}
		return s.notify.NotifyUsers(tx, familyID, others, notifications.Notification{
			Type:  notifications.TypeCalendar,
			Title: "Новое событие: " + in.Title,
			Body:  "Вас добавили в событие",
			Link:  "/calendar",
		})
	})
	if err != nil {
		return Event{}, err
	}
	return get(db, familyID, eventID)
}

// Delete: событие удаляет его автор, владелец или администратор.
func (s *Service) Delete(ctx context.Context, familyID, userID uuid.UUID, role string, eventID uuid.UUID) error {
	db := s.db.WithContext(ctx)
	creator, err := creatorOf(db, familyID, eventID)
	if database.IsNotFound(err) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if (creator == nil || *creator != userID) && !families.CanManage(role) {
		return httpx.Forbidden("Удалить чужое событие могут только владелец и администраторы")
	}
	return remove(db, familyID, eventID)
}

func (s *Service) Update(ctx context.Context, familyID, userID uuid.UUID, role string, id uuid.UUID, in eventInput) (Event, error) {
	db := s.db.WithContext(ctx)
	err := db.Transaction(func(tx *gorm.DB) error {
		var row models.Event
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("family_id=? AND id=?", familyID, id).Take(&row).Error; err != nil {
			return errNotFound
		}
		if (row.CreatedBy == nil || *row.CreatedBy != userID) && !families.CanManage(role) {
			return httpx.Forbidden("Изменять событие может автор, администратор или владелец")
		}
		n, err := countFamilyMembers(tx, familyID, in.MemberIDs)
		if err != nil {
			return err
		}
		if n != len(in.MemberIDs) {
			return httpx.Validation(map[string]string{"memberIds": "Участники должны быть из вашей семьи"})
		}
		raw, _ := json.Marshal(in.Recurrence)
		if err = tx.Model(&row).Updates(map[string]any{"title": in.Title, "description": in.Description, "starts_at": in.StartsAt, "ends_at": in.EndsAt, "place": in.Place, "reminder_minutes": in.ReminderMinutes, "recurrence": string(raw)}).Error; err != nil {
			return err
		}
		if err = tx.Where("event_id=?", id).Delete(&models.EventMember{}).Error; err != nil {
			return err
		}
		for _, user := range in.MemberIDs {
			if err = tx.Create(&models.EventMember{EventID: id, UserID: user}).Error; err != nil {
				return err
			}
		}
		// Keep already delivered occurrences: editing a title must not resend reminders.
		return nil
	})
	if err != nil {
		return Event{}, err
	}
	return get(db, familyID, id)
}
