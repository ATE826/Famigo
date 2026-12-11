package siteappearance

import (
	"errors"

	"github.com/ATE826/Famigo/backend/internal/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type releaseDraft struct {
	ID         uuid.UUID `json:"id"`
	ReleaseKey string    `json:"releaseKey"`
	Body       string    `json:"body"`
	Status     string    `json:"-"`
}

func (s *Service) GetReleaseNotifications(c *gin.Context) {
	db := s.db.WithContext(c.Request.Context())
	var enabled bool
	if err := db.Raw("SELECT release_notifications_enabled FROM site_appearance WHERE singleton").Row().Scan(&enabled); err != nil {
		httpx.Respond(c, err)
		return
	}
	drafts := make([]releaseDraft, 0)
	err := db.Table("site_release_notifications").Where("status = 'pending'").Order("created_at DESC, id DESC").Find(&drafts).Error
	if err != nil {
		httpx.Respond(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	httpx.OK(c, gin.H{"enabled": enabled, "drafts": drafts})
}

func (s *Service) SetReleaseNotifications(c *gin.Context) {
	var request struct {
		Enabled *bool `json:"enabled"`
	}
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Respond(c, err)
		return
	}
	if request.Enabled == nil {
		httpx.Respond(c, httpx.BadRequest("missing_release_setting", "Укажите состояние уведомлений об обновлениях"))
		return
	}
	err := s.db.WithContext(c.Request.Context()).Exec(
		"UPDATE site_appearance SET release_notifications_enabled = ? WHERE singleton", *request.Enabled,
	).Error
	if err != nil {
		httpx.Respond(c, err)
		return
	}
	httpx.OK(c, gin.H{"enabled": *request.Enabled})
}

func (s *Service) DecideReleaseNotification(c *gin.Context) {
	id, err := httpx.ParamUUID(c, "id")
	if err != nil {
		httpx.Respond(c, err)
		return
	}
	var request struct {
		Publish *bool `json:"publish"`
	}
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Respond(c, err)
		return
	}
	if request.Publish == nil {
		httpx.Respond(c, httpx.BadRequest("missing_release_decision", "Выберите, отправлять ли уведомление"))
		return
	}

	status := "skipped"
	if *request.Publish {
		status = "published"
	}
	err = s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var enabled bool
		// Hold the setting until the decision and any notifications commit.
		if err := tx.Raw("SELECT release_notifications_enabled FROM site_appearance WHERE singleton FOR UPDATE").Row().Scan(&enabled); err != nil {
			return err
		}
		var draft releaseDraft
		err := tx.Table("site_release_notifications").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&draft).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NotFound("Выпуск не найден")
		}
		if err != nil {
			return err
		}
		if draft.Status == status {
			return nil
		}
		if draft.Status != "pending" {
			return httpx.Conflict("release_decided", "Решение по этому выпуску уже сохранено")
		}
		if *request.Publish {
			if !enabled {
				return httpx.Conflict("release_notifications_disabled", "Уведомления об обновлениях отключены")
			}
			if err := tx.Exec(`
				INSERT INTO notifications(user_id, type, title, body, link)
				SELECT id, 'family', 'Famigo', ?, '/notifications' FROM users`, draft.Body).Error; err != nil {
				return err
			}
		}
		return tx.Table("site_release_notifications").Where("id = ?", id).Update("status", status).Error
	})
	if err != nil {
		httpx.Respond(c, err)
		return
	}
	httpx.NoContent(c)
}
