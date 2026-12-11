// Package chatpreview builds short, authorized previews from stored messages.
package chatpreview

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/ATE826/Famigo/backend/internal/fieldcrypt"
	"github.com/ATE826/Famigo/backend/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Preview struct {
	Text string
	Kind string
}

func MessageAAD(chatID, messageID uuid.UUID) string {
	return "message|" + chatID.String() + "|" + messageID.String()
}

// Load rechecks access at read/delivery time. A missing row has no preview.
func Load(db *gorm.DB, cipher *fieldcrypt.Cipher, userID uuid.UUID, ids []uuid.UUID, forPush bool) (map[uuid.UUID]Preview, error) {
	q := db.Model(&models.Message{}).
		Select("messages.id, messages.chat_id, messages.text, messages.details").
		Joins("JOIN chats c ON c.id=messages.chat_id").
		Joins("JOIN family_members f ON f.family_id=c.family_id AND f.user_id=?", userID).
		Joins("JOIN chat_members m ON m.chat_id=messages.chat_id AND m.user_id=?", userID).
		Where("messages.id IN ? AND messages.deleted_at IS NULL", ids).
		Where("NOT EXISTS (SELECT 1 FROM hidden_chat_messages h WHERE h.message_id=messages.id AND h.user_id=?)", userID)
	if forPush {
		q = q.Where("m.muted=false AND messages.created_at>m.last_read_at")
	}
	var rows []models.Message
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	previews := make(map[uuid.UUID]Preview, len(rows))
	for _, row := range rows {
		previews[row.ID] = decode(cipher, row)
	}
	return previews, nil
}

func decode(cipher *fieldcrypt.Cipher, row models.Message) Preview {
	aad := MessageAAD(row.ChatID, row.ID)
	var details struct {
		Caption    string
		Media      *struct{ Kind string }
		MediaItems []json.RawMessage
	}
	if err := decodeDetails(cipher, row.Details, aad, &details); err != nil {
		return Preview{}
	}
	if details.Media != nil || len(details.MediaItems) > 0 {
		kind := "attachment"
		if details.Media != nil && (details.Media.Kind == "voice" || details.Media.Kind == "round") {
			kind = details.Media.Kind
		}
		return Preview{Text: abbreviate(details.Caption), Kind: kind}
	}
	text, err := cipher.Decrypt(row.Text, aad)
	if err != nil {
		return Preview{}
	}
	return Preview{Text: abbreviate(text)}
}

func decodeDetails(cipher *fieldcrypt.Cipher, stored, aad string, dst any) error {
	if stored == "" || stored == "{}" {
		return nil
	}
	if !cipher.Enabled() {
		return json.Unmarshal([]byte(stored), dst)
	}
	var sealed string
	if err := json.Unmarshal([]byte(stored), &sealed); err != nil {
		return err
	}
	if !strings.HasPrefix(sealed, fieldcrypt.Prefix) {
		return errors.New("invalid encrypted message details")
	}
	plain, err := cipher.Decrypt(sealed, aad+"|details")
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(plain), dst)
}

func abbreviate(text string) string {
	const limit = 120
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) <= limit {
		return string(runes)
	}
	return strings.TrimSpace(string(runes[:limit-1])) + "…"
}
