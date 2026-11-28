package calendar

import (
	"context"
	"fmt"
	"github.com/ATE826/Famigo/backend/internal/httpx"
	"github.com/ATE826/Famigo/backend/internal/models"
	"github.com/ATE826/Famigo/backend/internal/notifications"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"log/slog"
	"time"
	_ "time/tzdata"
)

type Rule struct {
	Frequency string `json:"frequency,omitempty"`
	Interval  int    `json:"interval,omitempty"`
	Weekdays  []int  `json:"weekdays,omitempty"`
	Until     string `json:"until,omitempty"`
	TimeZone  string `json:"timeZone,omitempty"`
}

func validateSchedule(r Rule, reminder *int, start time.Time) error {
	if reminder != nil {
		ok := false
		for _, n := range []int{30, 60, 120, 1440, 2880, 10080} {
			if *reminder == n {
				ok = true
			}
		}
		if !ok {
			return httpx.BadRequest("invalid_reminder", "Неверное время напоминания")
		}
	}
	if r.Frequency == "" {
		return nil
	}
	if r.Frequency != "daily" && r.Frequency != "weekly" && r.Frequency != "monthly" && r.Frequency != "yearly" {
		return httpx.BadRequest("invalid_recurrence", "Неверный повтор")
	}
	if r.Interval < 1 || r.Interval > 365 {
		return httpx.BadRequest("invalid_recurrence", "Интервал от 1 до 365")
	}
	loc, err := time.LoadLocation(r.TimeZone)
	if err != nil || r.TimeZone == "" {
		return httpx.BadRequest("invalid_recurrence", "Укажите часовой пояс")
	}
	if len(r.Weekdays) > 7 {
		return httpx.BadRequest("invalid_recurrence", "Слишком много дней недели")
	}
	for _, d := range r.Weekdays {
		if d < 0 || d > 6 {
			return httpx.BadRequest("invalid_recurrence", "Неверный день недели")
		}
	}
	if r.Until != "" {
		end, err := time.ParseInLocation("2006-01-02", r.Until, loc)
		if err != nil || end.Year() > 2100 || end.AddDate(0, 0, 1).Before(start) {
			return httpx.BadRequest("invalid_recurrence", "Неверная дата окончания")
		}
	}
	return nil
}
func occurrences(e Event, from, to time.Time) []time.Time {
	out := []time.Time{}
	r := e.Recurrence
	if r.Frequency == "" {
		if !e.StartsAt.Before(from) && e.StartsAt.Before(to) {
			out = append(out, e.StartsAt)
		}
		return out
	}
	loc, err := time.LoadLocation(r.TimeZone)
	if err != nil || r.Interval < 1 {
		return out
	}
	start := e.StartsAt.In(loc)
	a := from.In(loc)
	day := time.Date(a.Year(), a.Month(), a.Day(), start.Hour(), start.Minute(), start.Second(), 0, loc)
	base := time.Date(start.Year(), start.Month(), start.Day(), 12, 0, 0, 0, time.UTC)
	for ; day.Before(to); day = time.Date(day.Year(), day.Month(), day.Day()+1, start.Hour(), start.Minute(), start.Second(), 0, loc) {
		if day.Before(from) || day.Before(start) {
			continue
		}
		if r.Until != "" && day.Format("2006-01-02") > r.Until {
			break
		}
		stamp := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
		days := int(stamp.Sub(base).Hours() / 24)
		match := false
		switch r.Frequency {
		case "daily":
			match = days%r.Interval == 0
		case "weekly":
			weeks := (days + (int(start.Weekday())+6)%7) / 7
			match = weeks%r.Interval == 0
			found := day.Weekday() == start.Weekday()
			if len(r.Weekdays) > 0 {
				found = false
				for _, d := range r.Weekdays {
					if int(day.Weekday()) == d {
						found = true
					}
				}
			}
			match = match && found
		case "monthly":
			months := (day.Year()-start.Year())*12 + int(day.Month()-start.Month())
			match = months%r.Interval == 0 && day.Day() == start.Day()
		case "yearly":
			match = (day.Year()-start.Year())%r.Interval == 0 && day.Month() == start.Month() && day.Day() == start.Day()
		}
		if match {
			out = append(out, day)
		}
	}
	return out
}

// DeliverDue uses a persistent ledger and row locks; restarting or two workers do not duplicate reminders.
func (s *Service) DeliverDue(ctx context.Context, now time.Time) error {
	var rows []models.Event
	if err := s.db.WithContext(ctx).Where("reminder_minutes IS NOT NULL AND starts_at < ? AND (starts_at >= ? OR recurrence <> '{}'::jsonb)", now.Add(8*24*time.Hour), now).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var current models.Event
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Members").Where("id=?", row.ID).Take(&current).Error; err != nil {
				if err == gorm.ErrRecordNotFound {
					return nil
				}
				return err
			}
			if current.ReminderMinutes == nil {
				return nil
			}
			event := toEvent(current)
			for _, at := range occurrences(event, now, now.Add(8*24*time.Hour)) {
				if at.Add(-time.Duration(*current.ReminderMinutes) * time.Minute).After(now) {
					continue
				}
				result := tx.Exec("INSERT INTO event_reminder_deliveries(event_id,occurs_at) VALUES (?,?) ON CONFLICT DO NOTHING", event.ID, at)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					continue
				}
				if err := s.notify.NotifyUsers(tx, current.FamilyID, event.MemberIDs, notifications.Notification{Type: notifications.TypeCalendar, Title: "Напоминание: " + event.Title, Body: at.In(time.UTC).Format(time.RFC3339), Link: fmt.Sprintf("/calendar/event/%s?at=%s", event.ID, at.UTC().Format(time.RFC3339))}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) RunReminders(ctx context.Context, log *slog.Logger) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if err := s.DeliverDue(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Error("calendar reminders", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
