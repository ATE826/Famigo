package siteappearance

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/ATE826/Famigo/backend/internal/database"
	"github.com/ATE826/Famigo/backend/internal/models"
	"github.com/google/uuid"
)

func TestNewYearGreetingIntegration(t *testing.T) {
	dsn := os.Getenv("FAMIGO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated FAMIGO_TEST_DATABASE_URL")
	}
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Connect(ctx, dsn, log)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close(db)
	if err := database.Migrate(ctx, db, log); err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	defer tx.Rollback()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(tx.Error)
	due := time.Date(2026, 12, 31, 21, 0, 0, 0, time.UTC) // 1 января 2027, 00:00 МСК
	account := func(created time.Time) uuid.UUID {
		user := models.User{Email: uuid.NewString() + "@example.test", Name: "Holiday test", PasswordHash: "test", AvatarTone: "green"}
		must(tx.Create(&user).Error)
		must(tx.Model(&user).Update("created_at", created).Error)
		return user.ID
	}
	recipient := account(due.Add(-time.Hour))
	lateAccount := account(due.Add(time.Hour))
	appearance := New(tx)
	send := func(when time.Time, wantAny bool) {
		t.Helper()
		n, err := appearance.SendGreeting(ctx, when)
		must(err)
		if (n > 0) != wantAny {
			t.Fatalf("SendGreeting(%v) created %d rows", when, n)
		}
	}
	must(tx.Exec("UPDATE site_appearance SET new_year_since=NULL").Error)
	send(due, false)
	must(tx.Exec("UPDATE site_appearance SET new_year_since=?", due.Add(time.Second)).Error)
	send(due.Add(time.Minute), false)
	must(tx.Exec("UPDATE site_appearance SET new_year_since=?", due.Add(-time.Hour)).Error)
	send(due.Add(-time.Nanosecond), false)
	send(due.Add(24*time.Hour), false)
	send(due, true)
	send(due.Add(time.Hour), false)

	var rows []models.Notification
	must(tx.Where("user_id IN ? AND title=?", []uuid.UUID{recipient, lateAccount}, GreetingTitle).Find(&rows).Error)
	if len(rows) != 1 || rows[0].UserID != recipient {
		t.Fatal("expected exactly one greeting for the account present at midnight")
	}
}
