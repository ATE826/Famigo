package families

import (
	"github.com/ATE826/Famigo/backend/internal/auth"
	"github.com/ATE826/Famigo/backend/internal/httpx"
	"github.com/ATE826/Famigo/backend/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"time"
)

// A visible browser refreshes a shared lease. Closing one device cannot mark
// another device offline. The timestamp survives server restarts.
func (h *Handler) RegisterPresence(authed, family *gin.RouterGroup) {
	authed.POST("/me/presence", func(c *gin.Context) {
		err := h.service.db.WithContext(c.Request.Context()).Model(&models.User{}).Where("id=?", auth.UserID(c)).Update("last_seen_at", gorm.Expr("now()")).Error
		if err != nil {
			httpx.Respond(c, err)
			return
		}
		httpx.NoContent(c)
	})
	family.GET("/presence", func(c *gin.Context) {
		var rows []struct {
			UserID     string     `json:"userId"`
			LastSeenAt *time.Time `json:"lastSeenAt"`
			Online     bool       `json:"online"`
		}
		err := h.service.db.WithContext(c.Request.Context()).Table("users u").Select("u.id AS user_id,u.last_seen_at,COALESCE(u.last_seen_at > now()-interval '60 seconds',false) AS online").Joins("JOIN family_members m ON m.user_id=u.id").Where("m.family_id=?", FamilyID(c)).Scan(&rows).Error
		if err != nil {
			httpx.Respond(c, err)
			return
		}
		httpx.OK(c, gin.H{"items": rows})
	})
}
