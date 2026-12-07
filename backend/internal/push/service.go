// Package push delivers optional, encrypted Web Push for existing notification records.
package push

import (
	"context"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ATE826/Famigo/backend/internal/auth"
	"github.com/ATE826/Famigo/backend/internal/chatpreview"
	"github.com/ATE826/Famigo/backend/internal/fieldcrypt"
	"github.com/ATE826/Famigo/backend/internal/httpx"
	"github.com/ATE826/Famigo/backend/internal/models"
	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const ConsentVersion = "push-2026-11-26.1"

type Config struct {
	Enabled                        bool
	PublicKey, PrivateKey, Subject string
}

func (cfg Config) Validate() error {
	if !cfg.Enabled {
		return nil
	}
	private, e := base64.RawURLEncoding.DecodeString(cfg.PrivateKey)
	if e != nil {
		return errors.New("Web Push: invalid private key")
	}
	key, e := ecdh.P256().NewPrivateKey(private)
	if e != nil {
		return errors.New("Web Push: invalid private key")
	}
	if base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()) != cfg.PublicKey {
		return errors.New("Web Push: VAPID keys do not match")
	}
	subject, e := url.Parse(cfg.Subject)
	if e != nil || subject.Scheme != "mailto" || subject.Opaque == "" {
		return errors.New("Web Push: set VAPID_SUBJECT=mailto:contact@example.ru")
	}
	return nil
}

type Subscription struct {
	PreviewChat                                                    bool
	ID, UserID, SessionID                                          uuid.UUID
	EndpointHash, Endpoint, P256dh, Auth, Language, ConsentVersion string
	ConsentAt, CreatedAt                                           time.Time
}

func (Subscription) TableName() string { return "push_subscriptions" }

type Delivery struct {
	NotificationID uuid.UUID `gorm:"primaryKey"`
	SubscriptionID uuid.UUID `gorm:"primaryKey"`
	Attempts       int
	NextAttempt    time.Time
	FinishedAt     *time.Time
	LastStatus     int
}

func (Delivery) TableName() string { return "push_deliveries" }

type Service struct {
	db          *gorm.DB
	cfg         Config
	cipher      *fieldcrypt.Cipher
	client      webpush.HTTPClient
	testLimiter *httpx.RateLimiter
}

func New(db *gorm.DB, cfg Config, cipher *fieldcrypt.Cipher) *Service {
	return &Service{db: db, cfg: cfg, cipher: cipher, testLimiter: httpx.NewRateLimiter(2, 2), client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func AllowedEndpoint(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || (u.Port() != "" && u.Port() != "443") || len(raw) > 4096 {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "fcm.googleapis.com" || host == "updates.push.services.mozilla.com" || strings.HasSuffix(host, ".push.apple.com") || strings.HasSuffix(host, ".notify.windows.com")
}
func Hash(endpoint string) string {
	sum := sha256.Sum256([]byte(endpoint))
	return hex.EncodeToString(sum[:])
}
func (s *Service) seal(row *Subscription, encrypt bool) error {
	for name, pointer := range map[string]*string{"endpoint": &row.Endpoint, "p256dh": &row.P256dh, "auth": &row.Auth} {
		var value string
		var err error
		if encrypt {
			value, err = s.cipher.Encrypt(*pointer, "push|"+row.ID.String()+"|"+name)
		} else {
			value, err = s.cipher.Decrypt(*pointer, "push|"+row.ID.String()+"|"+name)
		}
		if err != nil {
			return err
		}
		*pointer = value
	}
	return nil
}
func (s *Service) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/push/config", func(c *gin.Context) {
		httpx.OK(c, gin.H{"enabled": s.cfg.Enabled, "publicKey": s.cfg.PublicKey, "consentVersion": ConsentVersion})
	})
	group.POST("/push/subscriptions", s.subscribe)
	group.DELETE("/push/subscriptions", s.unsubscribe)
	group.GET("/push/subscriptions/:hash", s.status)
	group.PATCH("/push/subscriptions/:hash", s.setChatPreview)
	group.POST("/push/test", s.testPush)
	group.GET("/push/test/:id", s.testStatus)
}

func (s *Service) testPush(c *gin.Context) {
	if !s.cfg.Enabled {
		httpx.Respond(c, httpx.BadRequest("push_disabled", "Push is not configured"))
		return
	}
	if !s.testLimiter.Allow(auth.UserID(c).String()) {
		httpx.Respond(c, httpx.TooManyRequests())
		return
	}
	var count int64
	if err := s.db.Model(&Subscription{}).Where("user_id=? AND session_id=?", auth.UserID(c), auth.SessionID(c)).Count(&count).Error; err != nil {
		httpx.Respond(c, err)
		return
	}
	if count == 0 {
		httpx.Respond(c, httpx.BadRequest("push_not_subscribed", "Enable push on this device first"))
		return
	}
	row := models.Notification{UserID: auth.UserID(c), Type: "push_test", Title: "Famigo", Link: nil}
	if err := s.db.Create(&row).Error; err != nil {
		httpx.Respond(c, err)
		return
	}
	httpx.Created(c, gin.H{"id": row.ID})
}
func (s *Service) testStatus(c *gin.Context) {
	var jobs []Delivery
	err := s.db.Where("notification_id IN (SELECT id FROM notifications WHERE id=? AND user_id=? AND type='push_test') AND subscription_id IN (SELECT id FROM push_subscriptions WHERE user_id=? AND session_id=?)", c.Param("id"), auth.UserID(c), auth.UserID(c), auth.SessionID(c)).Find(&jobs).Error
	if err != nil {
		httpx.Respond(c, err)
		return
	}
	status := "pending"
	if len(jobs) == 0 {
		status = "failed"
	}
	for _, j := range jobs {
		if j.LastStatus >= 200 && j.LastStatus < 300 {
			status = "accepted"
			break
		}
		if j.FinishedAt != nil || j.LastStatus != 0 {
			status = "failed"
		}
	}
	httpx.OK(c, gin.H{"status": status})
}
func (s *Service) status(c *gin.Context) {
	var row Subscription
	err := s.currentSubscription(c).Select("preview_chat").Take(&row).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		httpx.Respond(c, err)
		return
	}
	httpx.OK(c, gin.H{"enabled": err == nil, "previewChat": row.PreviewChat})
}

func (s *Service) currentSubscription(c *gin.Context) *gorm.DB {
	return s.db.WithContext(c.Request.Context()).Model(&Subscription{}).
		Where("user_id=? AND session_id=? AND endpoint_hash=? AND consent_at>? AND consent_version=?",
			auth.UserID(c), auth.SessionID(c), c.Param("hash"), time.Now().Add(-90*24*time.Hour), ConsentVersion)
}

func (s *Service) setChatPreview(c *gin.Context) {
	var request struct {
		Enabled *bool `json:"enabled"`
	}
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Respond(c, err)
		return
	}
	if request.Enabled == nil {
		httpx.Respond(c, httpx.BadRequest("invalid_push_preview", "Missing preview setting"))
		return
	}
	result := s.currentSubscription(c).Update("preview_chat", *request.Enabled)
	if result.Error != nil {
		httpx.Respond(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		httpx.Respond(c, httpx.NotFound("Push subscription not found"))
		return
	}
	httpx.NoContent(c)
}
func (s *Service) subscribe(c *gin.Context) {
	if !s.cfg.Enabled {
		httpx.Respond(c, httpx.BadRequest("push_disabled", "Push is not configured"))
		return
	}
	var request struct {
		Endpoint       string       `json:"endpoint"`
		ExpirationTime *float64     `json:"expirationTime"`
		Keys           webpush.Keys `json:"keys"`
		Language       string       `json:"language"`
		Consent        bool         `json:"consent"`
		ConsentVersion string       `json:"consentVersion"`
		PreviousHash   string       `json:"previousHash"`
	}
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Respond(c, err)
		return
	}
	key, e := base64.RawURLEncoding.DecodeString(request.Keys.P256dh)
	if e == nil {
		_, e = ecdh.P256().NewPublicKey(key)
	}
	secret, e2 := base64.RawURLEncoding.DecodeString(request.Keys.Auth)
	if !AllowedEndpoint(request.Endpoint) || e != nil || e2 != nil || len(secret) != 16 ||
		(request.PreviousHash == "" && (!request.Consent || request.ConsentVersion != ConsentVersion)) {
		httpx.Respond(c, httpx.BadRequest("invalid_push_subscription", "Invalid subscription or consent"))
		return
	}
	switch request.Language {
	case "ru", "en", "de", "es", "ja", "zh":
	default:
		request.Language = "en"
	}
	row := Subscription{ID: uuid.New(), UserID: auth.UserID(c), SessionID: auth.SessionID(c), EndpointHash: Hash(request.Endpoint), Endpoint: request.Endpoint, P256dh: request.Keys.P256dh, Auth: request.Keys.Auth, Language: request.Language, ConsentVersion: ConsentVersion, ConsentAt: time.Now(), CreatedAt: time.Now()}
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		// Serialize subscriptions per user, and never let another account claim a known endpoint.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", row.UserID.String()).Error; err != nil {
			return err
		}
		var old Subscription
		if request.PreviousHash != "" {
			// A browser may replace its subscription. Carry over only this session's
			// current, unexpired consent and leave the original consent date intact.
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("endpoint_hash=? AND user_id=? AND session_id=? AND consent_version=? AND consent_at>?",
					request.PreviousHash, row.UserID, row.SessionID, ConsentVersion, row.ConsentAt.Add(-90*24*time.Hour)).
				Take(&old).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return httpx.BadRequest("push_consent_required", "Enable push on this device again")
			}
			if err != nil {
				return err
			}
			row.ID, row.ConsentAt, row.CreatedAt = old.ID, old.ConsentAt, old.CreatedAt
			if err := s.seal(&row, true); err != nil {
				return err
			}
			return tx.Model(&old).Select("endpoint_hash", "endpoint", "p256dh", "auth", "language").Updates(&row).Error
		}
		err := tx.Where("endpoint_hash=?", row.EndpointHash).Take(&old).Error
		if err == nil {
			if old.UserID != row.UserID {
				return httpx.Forbidden("Push endpoint belongs to another account")
			}
			if err = tx.Delete(&old).Error; err != nil {
				return err
			}
		} else if err != gorm.ErrRecordNotFound {
			return err
		}
		var count int64
		if err = tx.Model(&Subscription{}).Where("user_id=?", row.UserID).Count(&count).Error; err != nil {
			return err
		}
		if count >= 20 {
			return httpx.BadRequest("push_limit", "Too many devices")
		}
		if err = s.seal(&row, true); err != nil {
			return err
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		httpx.Respond(c, err)
		return
	}
	httpx.Created(c, gin.H{"enabled": true})
}
func (s *Service) unsubscribe(c *gin.Context) {
	var request struct {
		Hash string `json:"hash"`
		All  bool   `json:"all"`
	}
	if err := httpx.DecodeJSON(c, &request); err != nil {
		httpx.Respond(c, err)
		return
	}
	q := s.db.WithContext(c.Request.Context()).Where("user_id=?", auth.UserID(c))
	if !request.All {
		if len(request.Hash) != 64 {
			httpx.Respond(c, httpx.BadRequest("invalid_push_subscription", "Missing device"))
			return
		}
		q = q.Where("endpoint_hash=?", request.Hash)
	}
	if err := q.Delete(&Subscription{}).Error; err != nil {
		httpx.Respond(c, err)
		return
	}
	httpx.NoContent(c)
}

var notices = map[string][2]string{"ru": {"Новое уведомление Famigo", "Откройте приложение, чтобы посмотреть подробности."}, "en": {"New Famigo notification", "Open the app to see the details."}, "de": {"Neue Famigo-Mitteilung", "Öffne die App für Details."}, "es": {"Nueva notificación de Famigo", "Abre la aplicación para ver los detalles."}, "ja": {"Famigoの新しい通知", "詳細はアプリで確認してください。"}, "zh": {"Famigo 新通知", "打开应用查看详情。"}}

func (s *Service) ProcessOne(ctx context.Context) (bool, error) {
	if !s.cfg.Enabled {
		return false, nil
	}
	processed := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var job Delivery
		if err := tx.Where("finished_at IS NULL AND next_attempt<=now()").Order("next_attempt").Take(&job).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return nil
			}
			return err
		}
		processed = true
		var sub Subscription
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("id=?", job.SubscriptionID).Take(&sub).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return nil
			}
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("notification_id=? AND subscription_id=? AND finished_at IS NULL AND next_attempt<=now()", job.NotificationID, job.SubscriptionID).Take(&job).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return nil
			}
			return err
		}
		active, err := auth.SessionActive(tx, sub.UserID, sub.SessionID)
		if err != nil {
			return err
		}
		if !active || time.Since(sub.ConsentAt) > 90*24*time.Hour {
			return tx.Delete(&sub).Error
		}
		var n struct {
			ChatMessageID *uuid.UUID
			UserID        uuid.UUID
			Type          string
			Title         string
			FamilyID      *uuid.UUID
			Link          *string
			CreatedAt     time.Time
			ReadAt        *time.Time
		}
		if err = tx.Table("notifications").Where("id=?", job.NotificationID).Take(&n).Error; err != nil {
			return err
		}
		finish := func() error { return tx.Model(&job).Updates(map[string]any{"finished_at": time.Now()}).Error }
		var enabled bool
		if err = tx.Raw("SELECT COALESCE((SELECT CASE ? WHEN 'calendar' THEN notify_calendar WHEN 'budget' THEN notify_budget WHEN 'chat' THEN notify_chat WHEN 'fridge' THEN notify_fridge WHEN 'family' THEN notify_family ELSE false END FROM user_settings WHERE user_id=?),true)", n.Type, n.UserID).Scan(&enabled).Error; err != nil {
			return err
		}
		if n.Type == "push_test" {
			enabled = true
		}
		if n.UserID != sub.UserID || !enabled || n.ReadAt != nil || time.Since(n.CreatedAt) > 24*time.Hour {
			return finish()
		}
		if err = s.seal(&sub, false); err != nil {
			return tx.Delete(&sub).Error
		}
		if !AllowedEndpoint(sub.Endpoint) {
			return tx.Delete(&sub).Error
		}
		title, body := pushText(sub.Language, n.Type, n.Title, n.FamilyID == nil)
		if sub.PreviewChat && n.Type == "chat" && n.ChatMessageID != nil {
			previews, err := chatpreview.Load(tx, s.cipher, n.UserID, []uuid.UUID{*n.ChatMessageID}, true)
			if err != nil {
				return err
			}
			preview, ok := previews[*n.ChatMessageID]
			if !ok {
				return finish()
			}
			if preview.Text != "" {
				body = preview.Text
			} else if label := attachmentTitle(sub.Language, preview.Kind); label != "" {
				body = label
			}
		}
		link := "/notifications"
		if n.Link != nil && strings.HasPrefix(*n.Link, "/") && !strings.HasPrefix(*n.Link, "//") {
			link = *n.Link
		}
		payload, _ := json.Marshal(map[string]string{"title": title, "body": body, "url": link, "tag": job.NotificationID.String(), "userId": sub.UserID.String()})
		// webpush-go prepends mailto: itself. Passing the configured URI directly
		// produces mailto:mailto:..., rejected by real push providers.
		response, sendErr := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{Endpoint: sub.Endpoint, Keys: webpush.Keys{Auth: sub.Auth, P256dh: sub.P256dh}}, &webpush.Options{HTTPClient: s.client, Subscriber: strings.TrimPrefix(s.cfg.Subject, "mailto:"), VAPIDPublicKey: s.cfg.PublicKey, VAPIDPrivateKey: s.cfg.PrivateKey, TTL: 3600})
		status := -1
		if response != nil {
			status = response.StatusCode
		}
		if err := tx.Model(&job).Update("last_status", status).Error; err != nil {
			return err
		}
		if response != nil {
			io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
			response.Body.Close()
			if response.StatusCode == 404 || response.StatusCode == 410 {
				return tx.Delete(&sub).Error
			}
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				return finish()
			}
			if response.StatusCode >= 400 && response.StatusCode < 500 && response.StatusCode != 429 {
				return finish()
			}
		}
		if sendErr != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		if job.Attempts >= 5 {
			return finish()
		}
		return tx.Model(&job).Updates(map[string]any{"attempts": job.Attempts + 1, "next_attempt": time.Now().Add(time.Duration(1<<job.Attempts) * time.Minute)}).Error
	})
	return processed, err
}
func (s *Service) Run(ctx context.Context, log *slog.Logger) {
	lastCleanup := time.Time{}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if time.Since(lastCleanup) > time.Hour {
			lastCleanup = time.Now()
			s.db.WithContext(ctx).Exec("DELETE FROM push_subscriptions s WHERE consent_at < now()-interval '90 days' OR NOT EXISTS (SELECT 1 FROM refresh_tokens r WHERE r.session_id=s.session_id AND r.user_id=s.user_id AND r.revoked_at IS NULL AND r.expires_at>now())")
			s.db.WithContext(ctx).Exec("DELETE FROM push_deliveries WHERE finished_at < now()-interval '7 days'")
		}
		if s.cfg.Enabled {
			for i := 0; i < 50; i++ {
				done, err := s.ProcessOne(ctx)
				if err != nil {
					if ctx.Err() == nil {
						log.Error("push delivery failed")
					}
					break
				}
				if !done {
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
