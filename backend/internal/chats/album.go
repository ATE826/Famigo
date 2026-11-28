package chats

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/ATE826/Famigo/backend/internal/httpx"
	"github.com/ATE826/Famigo/backend/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func albumItems(d richDetails) []mediaInfo {
	if d.Media != nil {
		return []mediaInfo{*d.Media}
	}
	return d.MediaItems
}
func setAlbum(d *richDetails, items []mediaInfo) {
	d.Media = nil
	d.MediaItems = nil
	if len(items) == 1 {
		d.Media = &items[0]
	} else if len(items) > 1 {
		d.MediaItems = items
	}
}
func albumText(d richDetails) string {
	if d.Caption != "" {
		return d.Caption
	}
	names := []string{}
	for _, item := range albumItems(d) {
		names = append(names, item.Name)
	}
	return strings.Join(names, ", ")
}

// A supplied subset is strict: unknown, duplicate and empty selections are rejected.
func selectedMedia(items []mediaInfo, ids []uuid.UUID) ([]mediaInfo, error) {
	if len(ids) == 0 || len(ids) > 10 {
		return nil, httpx.BadRequest("invalid_media_selection", "Выберите вложения")
	}
	wanted := map[uuid.UUID]bool{}
	for _, id := range ids {
		if wanted[id] {
			return nil, httpx.BadRequest("invalid_media_selection", "Повторяющееся вложение")
		}
		wanted[id] = true
	}
	selected := []mediaInfo{}
	for _, item := range items {
		if wanted[item.ID] {
			selected = append(selected, item)
		}
	}
	if len(selected) != len(ids) {
		return nil, httpx.NotFound("Вложение не найдено")
	}
	return selected, nil
}

// Personal hiding is applied on reads, while the underlying album stays intact.
func filterHiddenMedia(db *gorm.DB, userID uuid.UUID, messages []Message) error {
	if len(messages) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(messages))
	for i, m := range messages {
		ids[i] = m.ID
	}
	var hidden []struct{ MessageID, MediaID uuid.UUID }
	if err := db.Table("hidden_chat_media").Where("user_id=? AND message_id IN ?", userID, ids).Find(&hidden).Error; err != nil {
		return err
	}
	byMessage := map[uuid.UUID][]uuid.UUID{}
	for _, row := range hidden {
		byMessage[row.MessageID] = append(byMessage[row.MessageID], row.MediaID)
	}
	for i := range messages {
		m := &messages[i]
		m.HiddenMediaIDs = byMessage[m.ID]
		if len(m.HiddenMediaIDs) == 0 || m.Deleted {
			continue
		}
		var d richDetails
		if err := json.Unmarshal(m.Details, &d); err != nil {
			return err
		}
		remaining := []mediaInfo{}
		for _, item := range albumItems(d) {
			found := false
			for _, id := range m.HiddenMediaIDs {
				if id == item.ID {
					found = true
					break
				}
			}
			if !found {
				remaining = append(remaining, item)
			}
		}
		setAlbum(&d, remaining)
		if len(remaining) == 0 {
			m.Deleted = true
			m.Text = ""
			m.Details = nil
			continue
		}
		m.Text = albumText(d)
		m.Details, _ = json.Marshal(d)
	}
	return nil
}

// RemoveMedia changes only the author's selected attachments. The message row lock
// serializes concurrent edits and deletion; all remaining fields stay encrypted.
func (s *Service) RemoveMedia(ctx context.Context, familyID, chatID, messageID, userID uuid.UUID, ids []uuid.UUID, scope string) (Message, error) {
	if err := s.access(ctx, familyID, chatID, userID); err != nil {
		return Message{}, err
	}
	var result Message
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row models.Message
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND chat_id=? AND user_id=? AND deleted_at IS NULL", messageID, chatID, userID).Take(&row).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return errChatNotFound
			}
			return err
		}
		plain, err := decryptDetails(s.cipher, row)
		if err != nil {
			return err
		}
		var d richDetails
		if err = json.Unmarshal([]byte(plain), &d); err != nil {
			return err
		}
		chosen, err := selectedMedia(albumItems(d), ids)
		if err != nil {
			return err
		}
		if scope == "me" {
			for _, item := range chosen {
				if err = tx.Exec("INSERT INTO hidden_chat_media(user_id,message_id,media_id) VALUES (?,?,?) ON CONFLICT DO NOTHING", userID, messageID, item.ID).Error; err != nil {
					return err
				}
			}
			views := []Message{toMessage(s.cipher, row)}
			if err = filterHiddenMedia(tx, userID, views); err != nil {
				return err
			}
			result = views[0]
			return nil
		}
		wanted := map[uuid.UUID]bool{}
		for _, item := range chosen {
			wanted[item.ID] = true
		}
		remaining := []mediaInfo{}
		for _, item := range albumItems(d) {
			if !wanted[item.ID] {
				remaining = append(remaining, item)
			}
		}
		if err = tx.Where("message_id=? AND chat_id=? AND id IN ?", messageID, chatID, ids).Delete(&mediaRow{}).Error; err != nil {
			return err
		}
		if len(remaining) == 0 {
			now := time.Now()
			row.DeletedAt = &now
			row.Text = ""
			row.Details = "{}"
		} else {
			setAlbum(&d, remaining)
			raw, _ := json.Marshal(d)
			row.Text, err = s.cipher.Encrypt(albumText(d), messageAAD(chatID, messageID))
			if err != nil {
				return err
			}
			row.Details, err = encryptDetails(s.cipher, row, string(raw))
			if err != nil {
				return err
			}
		}
		if err = tx.Model(&row).Updates(map[string]any{"text": row.Text, "details": row.Details, "deleted_at": row.DeletedAt}).Error; err != nil {
			return err
		}
		result = toMessage(s.cipher, row)
		return nil
	})
	if err != nil {
		return Message{}, err
	}
	event := messageEvent{Type: "updated", FamilyID: familyID, ChatID: chatID, Message: result}
	if scope == "me" {
		s.hub.SendTo([]uuid.UUID{userID}, event)
	} else {
		s.broadcast(ctx, chatID, event)
	}
	views := []Message{result}
	if err = filterHiddenMedia(s.db.WithContext(ctx), userID, views); err != nil {
		return Message{}, err
	}
	return views[0], nil
}
