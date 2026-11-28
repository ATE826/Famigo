package chats

import (
	"github.com/ATE826/Famigo/backend/internal/auth"
	"github.com/ATE826/Famigo/backend/internal/families"
	"github.com/ATE826/Famigo/backend/internal/httpx"
	"github.com/ATE826/Famigo/backend/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"slices"
)

type Reaction struct {
	Emoji   string      `json:"emoji"`
	UserIDs []uuid.UUID `json:"userIds"`
}
type reactionRow struct {
	MessageID uuid.UUID
	UserID    uuid.UUID
	Emoji     string
}

func (reactionRow) TableName() string { return "message_reactions" }
func populateReactions(db *gorm.DB, messages []Message) error {
	ids := []uuid.UUID{}
	for _, m := range messages {
		if !m.Deleted {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var rows []reactionRow
	if err := db.Where("message_id IN ?", ids).Order("emoji,user_id").Find(&rows).Error; err != nil {
		return err
	}
	grouped := map[uuid.UUID][]Reaction{}
	for _, r := range rows {
		list := grouped[r.MessageID]
		i := slices.IndexFunc(list, func(x Reaction) bool { return x.Emoji == r.Emoji })
		if i < 0 {
			list = append(list, Reaction{Emoji: r.Emoji, UserIDs: []uuid.UUID{r.UserID}})
		} else {
			list[i].UserIDs = append(list[i].UserIDs, r.UserID)
		}
		grouped[r.MessageID] = list
	}
	for i := range messages {
		messages[i].Reactions = grouped[messages[i].ID]
	}
	return nil
}
func (h *Handler) reaction(c *gin.Context) {
	chatID, err := httpx.ParamUUID(c, "chatID")
	if err != nil {
		httpx.Respond(c, err)
		return
	}
	messageID, err := httpx.ParamUUID(c, "messageID")
	if err != nil {
		httpx.Respond(c, err)
		return
	}
	uid := auth.UserID(c)
	fid := families.FamilyID(c)
	if err = h.service.access(c.Request.Context(), fid, chatID, uid); err != nil {
		httpx.Respond(c, err)
		return
	}
	if !h.service.commandLimiter.Allow("reaction:" + uid.String()) {
		httpx.Respond(c, httpx.TooManyRequests())
		return
	}
	var req struct {
		Emoji string `json:"emoji"`
	}
	if err = httpx.DecodeJSON(c, &req); err != nil {
		httpx.Respond(c, err)
		return
	}
	if !slices.Contains([]string{"👍", "❤️", "😂", "😮", "😢", "🙏", "🔥", "🎉"}, req.Emoji) {
		httpx.Respond(c, httpx.BadRequest("invalid_reaction", "Выберите реакцию"))
		return
	}
	views := []Message{{ID: messageID}}
	err = h.service.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var m models.Message
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND chat_id=? AND deleted_at IS NULL", messageID, chatID).Where("NOT EXISTS(SELECT 1 FROM hidden_chat_messages h WHERE h.message_id=messages.id AND h.user_id=?)", uid).Take(&m).Error != nil {
			return errChatNotFound
		}
		var old reactionRow
		err := tx.Where("message_id=? AND user_id=?", messageID, uid).Take(&old).Error
		if err != nil && err != gorm.ErrRecordNotFound {
			return err
		}
		if err == nil && old.Emoji == req.Emoji {
			if err = tx.Where("message_id=? AND user_id=?", messageID, uid).Delete(&reactionRow{}).Error; err != nil {
				return err
			}
		} else {
			row := reactionRow{MessageID: messageID, UserID: uid, Emoji: req.Emoji}
			if err = tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "message_id"}, {Name: "user_id"}}, DoUpdates: clause.AssignmentColumns([]string{"emoji"})}).Create(&row).Error; err != nil {
				return err
			}
		}
		views[0].ReactionVersion = m.ReactionVersion + 1
		if err = tx.Model(&m).Update("reaction_version", views[0].ReactionVersion).Error; err != nil {
			return err
		}
		return populateReactions(tx, views)
	})
	if err != nil {
		httpx.Respond(c, err)
		return
	}
	event := gin.H{"type": "reactions", "familyId": fid, "chatId": chatID, "messageId": messageID, "reactions": views[0].Reactions, "reactionVersion": views[0].ReactionVersion}
	h.service.broadcast(c.Request.Context(), chatID, event)
	httpx.OK(c, event)
}
