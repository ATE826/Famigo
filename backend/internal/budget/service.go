package budget

import (
	"context"
	"fmt"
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
	service := &Service{
		db:     db,
		notify: notify,
	}
	return service
}

var (
	errNotFound     = httpx.NotFound("Операция не найдена")
	errHomeNotFound = httpx.NotFound("Дом не найден")
)

// monthRange возвращает границы выбранного месяца.
func monthRange(month time.Time) (time.Time, time.Time) {
	start := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	return start, end
}

// List возвращает финансовые операции за указанный период.
func (s *Service) List(ctx context.Context, familyID uuid.UUID, fromMonth, toMonth time.Time, limit int) ([]Transaction, error) {
	db := s.db.WithContext(ctx)

	from, _ := monthRange(fromMonth)
	_, to := monthRange(toMonth)

	return list(db, familyID, from, to, limit)
}

func (s *Service) Summary(ctx context.Context, familyID uuid.UUID, month time.Time) (Summary, error) {
	from, to := monthRange(month)

	result, err := summary(s.db.WithContext(ctx), familyID, from, to)
	result.Month = from.Format("2006-01")

	if result.Categories == nil {
		result.Categories = []CategoryTotal{}
	}

	return result, err
}

// Add добавляет финансовую операцию и уведомляет остальных участников семьи
// в рамках одной транзакции.
func (s *Service) Add(ctx context.Context, familyID, userID uuid.UUID, in transactionInput) (Transaction, error) {
	var transaction Transaction

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if in.HomeID != nil {
			exists, err := homeInFamily(tx, familyID, *in.HomeID)
			if err != nil {
				return err
			}
			if !exists {
				return errHomeNotFound
			}
		}

		created, err := insert(tx, familyID, userID, in)
		if database.IsForeignKeyViolation(err) {
			return errHomeNotFound
		}
		if err != nil {
			return err
		}
		transaction = created

		operationType := "расход"
		if in.Type == "income" {
			operationType = "доход"
		}

		notification := notifications.Notification{
			Type:  notifications.TypeBudget,
			Title: "Новый " + operationType,
			Body:  fmt.Sprintf("%s ₽", formatRubles(in.Amount)),
			Link:  "/budget/history",
		}

		return s.notify.NotifyFamily(tx, familyID, []uuid.UUID{userID}, notification)
	})

	return transaction, err
}

// Delete позволяет автору удалить свою операцию,
// а владельцу или администратору — любую операцию семьи.
func (s *Service) Delete(ctx context.Context, familyID, userID uuid.UUID, role string, id uuid.UUID) error {
	db := s.db.WithContext(ctx)

	authorID, err := authorOf(db, familyID, id)
	if database.IsNotFound(err) {
		return errNotFound
	}
	if err != nil {
		return err
	}

	isAuthor := authorID != nil && *authorID == userID
	if !isAuthor && !families.CanManage(role) {
		return httpx.Forbidden("Удалить чужую операцию могут только владелец и администраторы")
	}

	return remove(db, familyID, id)
}

// formatRubles преобразует сумму из копеек в строку с рублями.
func formatRubles(kopecks int64) string {
	rubles := kopecks / 100
	kopecksRest := kopecks % 100

	digits := fmt.Sprint(rubles)
	var formatted []byte

	for index := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			formatted = append(formatted, ' ')
		}
		formatted = append(formatted, digits[index])
	}

	if kopecksRest > 0 {
		return fmt.Sprintf("%s,%02d", formatted, kopecksRest)
	}

	return string(formatted)
}
