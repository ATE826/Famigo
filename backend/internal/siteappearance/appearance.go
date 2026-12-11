// Package siteappearance manages settings shared by all Famigo users.
package siteappearance

import (
	"time"

	"github.com/ATE826/Famigo/backend/internal/httpx"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Service { return &Service{db: db} }

type appearanceRow struct {
	NewYearSince *time.Time
}

func (s *Service) Get(c *gin.Context) {
	var row appearanceRow
	if err := s.db.WithContext(c.Request.Context()).Table("site_appearance").Where("singleton").Take(&row).Error; err != nil {
		httpx.Respond(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	httpx.OK(c, gin.H{"newYear": row.NewYearSince != nil})
}

func (s *Service) Set(c *gin.Context) {
	var request struct {
		NewYear *bool `json:"newYear"`
	}
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Respond(c, err)
		return
	}
	if request.NewYear == nil {
		httpx.Respond(c, httpx.BadRequest("missing_appearance", "Укажите состояние новогоднего режима"))
		return
	}
	err := s.db.WithContext(c.Request.Context()).Exec(`
		UPDATE site_appearance
		SET new_year_since = CASE WHEN ? THEN COALESCE(new_year_since, clock_timestamp()) ELSE NULL END
		WHERE singleton`, *request.NewYear).Error
	if err != nil {
		httpx.Respond(c, err)
		return
	}
	httpx.OK(c, gin.H{"newYear": *request.NewYear})
}
