package chats

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/ATE826/Famigo/backend/internal/database"
	"github.com/ATE826/Famigo/backend/internal/fieldcrypt"
	"github.com/ATE826/Famigo/backend/internal/models"
	"github.com/ATE826/Famigo/backend/internal/notifications"
	"github.com/google/uuid"
)

func TestMessageNotificationRecipients(t *testing.T) {
	dsn := os.Getenv("FAMIGO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated database required")
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Connect(context.Background(), dsn, log)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close(db)
	if err = database.Migrate(context.Background(), db, log); err != nil {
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
	family := models.Family{Name: "Push recipients test"}
	must(tx.Create(&family).Error)
	chat := models.Chat{FamilyID: family.ID, Kind: "family"}
	must(tx.Create(&chat).Error)
	users := make([]models.User, 5)
	for i := range users {
		users[i] = models.User{Email: uuid.NewString() + "@example.ru", Name: "Test", PasswordHash: "test", AvatarTone: "green"}
		must(tx.Create(&users[i]).Error)
		must(tx.Create(&models.FamilyMember{FamilyID: family.ID, UserID: users[i].ID, Role: "member"}).Error)
		if i != 4 {
			must(tx.Create(&models.ChatMember{ChatID: chat.ID, UserID: users[i].ID, Muted: i == 2}).Error)
		}
	}
	settings := models.DefaultSettings(users[3].ID)
	settings.NotifyChat = false
	must(tx.Create(&settings).Error)
	cipher, err := fieldcrypt.New([]fieldcrypt.Key{{ID: 1, Secret: bytes.Repeat([]byte{7}, 32)}})
	must(err)
	svc := &Service{}
	message, err := insertMessage(tx, cipher, chat.ID, users[0].ID, strings.Repeat("я", 150))
	must(err)
	must(svc.notifyMessage(tx, family.ID, chat.ID, users[0].ID, message.ID))
	var rows []models.Notification
	must(tx.Where("family_id=?", family.ID).Find(&rows).Error)
	if len(rows) != 1 || rows[0].UserID != users[1].ID || rows[0].Link == nil || *rows[0].Link != "/chats/family" ||
		rows[0].ChatMessageID == nil || *rows[0].ChatMessageID != message.ID || rows[0].Body != nil {
		t.Fatalf("wrong notification recipients or link: %+v", rows)
	}
	service := notifications.NewServiceWithChatPreviews(tx, cipher)
	items, err := service.List(context.Background(), users[1].ID, nil, 10)
	must(err)
	if len(items) != 1 || items[0].Body == nil || *items[0].Body != strings.Repeat("я", 119)+"…" {
		t.Fatal("notification did not include a shortened message preview")
	}
	must(tx.Exec("INSERT INTO hidden_chat_messages (user_id,message_id) VALUES (?,?)", users[1].ID, message.ID).Error)
	items, err = service.List(context.Background(), users[1].ID, nil, 10)
	must(err)
	if len(items) != 1 || items[0].Body != nil {
		t.Fatal("notification exposed hidden message text")
	}
}
