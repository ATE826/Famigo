package families

import (
	"github.com/ATE826/Famigo/backend/internal/httpx"
	"github.com/ATE826/Famigo/backend/internal/models"
	"github.com/ATE826/Famigo/backend/internal/users"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (h *Handler) RegisterAvatarRoute(upload *gin.RouterGroup, dir string) {
	upload.PUT("/avatar", func(c *gin.Context) {
		if Role(c) != RoleOwner && Role(c) != RoleAdmin {
			httpx.Respond(c, httpx.Forbidden("Менять фото может владелец или администратор"))
			return
		}
		if c.Request.MultipartForm != nil {
			defer c.Request.MultipartForm.RemoveAll()
		}
		file, _, err := c.Request.FormFile("avatar")
		if c.Request.MultipartForm != nil {
			defer c.Request.MultipartForm.RemoveAll()
		}
		if err != nil {
			httpx.Respond(c, httpx.BadRequest("no_file", "Выберите картинку"))
			return
		}
		defer file.Close()
		url, err := users.SaveAvatarImage(dir, file)
		if err != nil {
			httpx.Respond(c, err)
			return
		}
		var old *string
		err = h.service.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			var row models.Family
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row, "id=?", FamilyID(c)).Error; err != nil {
				return err
			}
			old = row.AvatarURL
			return tx.Model(&row).Update("avatar_url", url).Error
		})
		if err != nil {
			users.RemoveAvatarImage(dir, &url)
			httpx.Respond(c, err)
			return
		}
		users.RemoveAvatarImage(dir, old)
		httpx.OK(c, gin.H{"avatarUrl": url})
	})
}
