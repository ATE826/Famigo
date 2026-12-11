package siteappearance

import (
	"context"
	"log/slog"
	"time"
	_ "time/tzdata"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	GreetingTitle = "С Новым годом!"
	GreetingBody  = "Пусть новый год принесёт вашей семье больше тёплых встреч и радостных моментов. Команда Famigo"
)

var moscow = func() *time.Location {
	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return time.FixedZone("MSK", 3*60*60)
	}
	return location
}()

func newYear(year int) time.Time {
	return time.Date(year, time.January, 1, 0, 0, 0, 0, moscow)
}

// SendGreeting can catch up on January 1 after a restart. The marker and
// notifications commit together, including the existing Web Push trigger.
func (s *Service) SendGreeting(ctx context.Context, now time.Time) (int64, error) {
	year := now.In(moscow).Year()
	due := newYear(year)
	if !now.Before(due.AddDate(0, 0, 1)) {
		return 0, nil
	}
	var sent int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row appearanceRow
		err := tx.Table("site_appearance").Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("singleton").Take(&row).Error
		if err != nil {
			return err
		}
		if row.NewYearSince == nil || row.NewYearSince.After(due) {
			return nil
		}
		marker := tx.Exec("INSERT INTO site_new_year_greetings(year) VALUES (?) ON CONFLICT DO NOTHING", year)
		if marker.Error != nil || marker.RowsAffected == 0 {
			return marker.Error
		}
		result := tx.Exec(`
			INSERT INTO notifications(user_id, type, title, body, link)
			SELECT id, 'family', ?, ?, '/main' FROM users WHERE created_at <= ?`, GreetingTitle, GreetingBody, due)
		sent = result.RowsAffected
		return result.Error
	})
	return sent, err
}

func (s *Service) RunGreetings(ctx context.Context, log *slog.Logger) {
	handledYear := 0
	for ctx.Err() == nil {
		now := time.Now().In(moscow)
		year := now.Year()
		delay := min(time.Until(newYear(year+1)), time.Minute)
		if handledYear != year && now.Month() == time.January && now.Day() == 1 {
			count, err := s.SendGreeting(ctx, now)
			if err != nil {
				if ctx.Err() == nil {
					log.Error("не удалось отправить новогоднее поздравление", "err", err)
				}
				delay = 5 * time.Second
			} else {
				handledYear = year
				if count > 0 {
					log.Info("новогоднее поздравление отправлено", "получателей", count)
				}
			}
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
