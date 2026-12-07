package push

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ATE826/Famigo/backend/internal/auth"
	"github.com/ATE826/Famigo/backend/internal/database"
	"github.com/ATE826/Famigo/backend/internal/fieldcrypt"
	"github.com/ATE826/Famigo/backend/internal/models"
	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	return Config{Enabled: true, PrivateKey: private, PublicKey: public, Subject: "mailto:push-test@example.ru"}
}

func TestConfigAndEndpoints(t *testing.T) {
	cfg := testConfig(t)
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	cfg.PublicKey = "mismatched"
	if cfg.Validate() == nil {
		t.Fatal("accepted mismatched VAPID keys")
	}
	for _, endpoint := range []string{"https://fcm.googleapis.com/fcm/send/test", "https://updates.push.services.mozilla.com/wpush/v2/test", "https://web.push.apple.com/test", "https://web2.push.apple.com/test", "https://wns2-par02p.notify.windows.com/test"} {
		if !AllowedEndpoint(endpoint) {
			t.Errorf("rejected vendor %s", endpoint)
		}
	}
	for _, endpoint := range []string{"http://fcm.googleapis.com/test", "https://localhost/test", "https://127.0.0.1/test", "https://web.push.apple.com.evil.example/test", "https://evilpush.apple.com/test", "https://fcm.googleapis.com.evil.example/test", "https://fcm.googleapis.com:444/test", "https://user@fcm.googleapis.com/test", "https://fcm.googleapis.com/test#x", "file:///etc/passwd"} {
		if AllowedEndpoint(endpoint) {
			t.Errorf("accepted unsafe endpoint %s", endpoint)
		}
	}
}

type testClient func(*http.Request) (*http.Response, error)

func (f testClient) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestPushIntegration(t *testing.T) {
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
	if err = database.Migrate(ctx, db, log); err != nil {
		t.Fatal(err)
	}
	cipher, err := fieldcrypt.New([]fieldcrypt.Key{{ID: 1, Secret: bytes.Repeat([]byte{7}, 32)}})
	if err != nil {
		t.Fatal(err)
	}
	s := New(db, testConfig(t), cipher)
	tokens := auth.NewTokenManager(bytes.Repeat([]byte{9}, 32), time.Hour)
	router := gin.New()
	s.RegisterRoutes(router.Group("/api", auth.RequireAuth(tokens, db)))
	var users []uuid.UUID
	t.Cleanup(func() {
		for _, id := range users {
			db.Delete(&models.User{}, "id=?", id)
		}
	})
	account := func() (uuid.UUID, uuid.UUID, string) {
		u := models.User{Email: uuid.NewString() + "@example.ru", PasswordHash: "test", Name: "Push test", AvatarTone: "green"}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		users = append(users, u.ID)
		sid := uuid.New()
		r := models.RefreshToken{UserID: u.ID, SessionID: sid, TokenHash: uuid.NewString(), ExpiresAt: time.Now().Add(time.Hour)}
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
		token, _, err := tokens.Issue(u.ID, sid)
		if err != nil {
			t.Fatal(err)
		}
		return u.ID, sid, token
	}
	userID, sessionID, token := account()
	_, _, otherToken := account()
	call := func(method, path, token string, body any, want int) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/api"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	key, _ := ecdh.P256().GenerateKey(rand.Reader)
	endpoint := "https://fcm.googleapis.com/fcm/send/" + uuid.NewString()
	body := map[string]any{"endpoint": endpoint, "expirationTime": nil, "keys": map[string]string{"p256dh": base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), "auth": base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{4}, 16))}, "language": "ru", "consent": true, "consentVersion": ConsentVersion}
	call("GET", "/push/config", "", nil, 401)
	body["consent"] = false
	call("POST", "/push/subscriptions", token, body, 400)
	body["consent"] = true
	body["consentVersion"] = "old"
	call("POST", "/push/subscriptions", token, body, 400)
	body["consentVersion"] = ConsentVersion
	call("POST", "/push/subscriptions", token, body, 201)
	call("PATCH", "/push/subscriptions/"+Hash(endpoint), otherToken, map[string]bool{"enabled": true}, 404)
	call("PATCH", "/push/subscriptions/"+Hash(endpoint), token, map[string]bool{"enabled": true}, 204)
	if !strings.Contains(call("GET", "/push/subscriptions/"+Hash(endpoint), token, nil, 200).Body.String(), `"previewChat":true`) {
		t.Fatal("chat preview preference not saved")
	}
	call("POST", "/push/subscriptions", otherToken, body, 403)
	call("DELETE", "/push/subscriptions", otherToken, map[string]any{"all": true}, 204)
	if !strings.Contains(call("GET", "/push/subscriptions/"+Hash(endpoint), token, nil, 200).Body.String(), "true") {
		t.Fatal("another account removed subscription")
	}
	var stored Subscription
	if err := db.Where("endpoint_hash=?", Hash(endpoint)).Take(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.Endpoint, fieldcrypt.Prefix) || !strings.HasPrefix(stored.Auth, fieldcrypt.Prefix) {
		t.Fatal("subscription secrets not encrypted")
	}
	copy := stored
	copy.ID = uuid.New()
	if s.seal(&copy, false) == nil {
		t.Fatal("ciphertext not bound to subscription")
	}
	copy = stored
	if err := s.seal(&copy, false); err != nil || copy.Endpoint != endpoint {
		t.Fatal("failed decryption")
	}

	previousEndpoint := endpoint
	endpoint = "https://fcm.googleapis.com/fcm/send/" + uuid.NewString()
	recovery := map[string]any{"endpoint": endpoint, "keys": body["keys"], "language": "ru", "previousHash": Hash(previousEndpoint)}
	call("POST", "/push/subscriptions", token, recovery, 201)
	body["endpoint"] = endpoint
	var renewed Subscription
	if err := db.Where("endpoint_hash=?", Hash(endpoint)).Take(&renewed).Error; err != nil {
		t.Fatal(err)
	}
	if renewed.ID != stored.ID || !renewed.ConsentAt.Equal(stored.ConsentAt) || !renewed.PreviewChat {
		t.Fatal("renewing an endpoint should preserve the subscription and original consent")
	}
	if err := s.seal(&renewed, false); err != nil || renewed.Endpoint != endpoint {
		t.Fatal("failed to decrypt renewed endpoint")
	}
	if !strings.Contains(call("GET", "/push/subscriptions/"+Hash(previousEndpoint), token, nil, 200).Body.String(), "false") {
		t.Fatal("old endpoint still active after renewal")
	}

	notify := func() models.Notification {
		n := models.Notification{UserID: userID, Type: "calendar", Title: "Private event title"}
		if err := db.Create(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	calls := 0
	status := 201
	s.client = testClient(func(r *http.Request) (*http.Response, error) {
		calls++
		bearer := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "vapid t="), ",")[0]
		parts := strings.Split(bearer, ".")
		if len(parts) != 3 {
			t.Fatal("missing VAPID JWT")
		}
		claimsRaw, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			t.Fatal(err)
		}
		var claims map[string]any
		if err = json.Unmarshal(claimsRaw, &claims); err != nil {
			t.Fatal(err)
		}
		if claims["sub"] != "mailto:push-test@example.ru" {
			t.Fatalf("invalid VAPID contact subject: %v", claims["sub"])
		}
		raw, _ := io.ReadAll(r.Body)
		if r.URL.String() != endpoint || r.Header.Get("Authorization") == "" || r.Header.Get("Content-Encoding") != "aes128gcm" || bytes.Contains(raw, []byte("Private event title")) {
			t.Error("invalid encrypted Web Push request")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	process := func() {
		if _, err := s.ProcessOne(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var rolledBackID uuid.UUID
	err = db.Transaction(func(tx *gorm.DB) error {
		n := models.Notification{UserID: userID, Type: "calendar", Title: "Rolled back"}
		if e := tx.Create(&n).Error; e != nil {
			return e
		}
		rolledBackID = n.ID
		return gorm.ErrInvalidTransaction
	})
	if err != gorm.ErrInvalidTransaction {
		t.Fatal(err)
	}
	var count int64
	db.Model(&Delivery{}).Where("notification_id=?", rolledBackID).Count(&count)
	if count != 0 {
		t.Fatal("rolled-back notification queued")
	}
	n := notify()
	process()
	process()
	if calls != 1 {
		t.Fatalf("duplicate or absent delivery: %d", calls)
	}
	var job Delivery
	if err := db.Where("notification_id=?", n.ID).Take(&job).Error; err != nil || job.FinishedAt == nil {
		t.Fatal("delivery not marked finished", err)
	}
	if job.LastStatus != 201 {
		t.Fatal("provider response status not recorded")
	}
	call("POST", "/push/test", "", nil, 401)
	var test struct {
		ID string `json:"id"`
	}
	json.Unmarshal(call("POST", "/push/test", token, nil, 201).Body.Bytes(), &test)
	process()
	if !strings.Contains(call("GET", "/push/test/"+test.ID, token, nil, 200).Body.String(), "accepted") {
		t.Fatal("test push was not accepted")
	}
	if strings.Contains(call("GET", "/push/test/"+test.ID, otherToken, nil, 200).Body.String(), "accepted") {
		t.Fatal("test status leaked to another user")
	}
	calls-- // Existing checks below count ordinary notifications only.
	settings := models.DefaultSettings(userID)
	settings.NotifyCalendar = false
	if err := db.Create(&settings).Error; err != nil {
		t.Fatal(err)
	}
	notify()
	process()
	if calls != 1 {
		t.Fatal("ignored notification category opt-out")
	}
	db.Model(&settings).Update("notify_calendar", true)
	n = notify()
	db.Model(&n).Update("read_at", time.Now())
	process()
	if calls != 1 {
		t.Fatal("pushed read notification")
	}
	status = 503
	n = notify()
	process()
	if calls != 2 {
		t.Fatal("retry request absent")
	}
	job = Delivery{}
	db.Where("notification_id=?", n.ID).Take(&job)
	if job.Attempts != 1 || job.FinishedAt != nil || !job.NextAttempt.After(time.Now()) {
		t.Fatal("retry not scheduled")
	}
	process()
	if calls != 2 {
		t.Fatal("retry sent too early")
	}
	call("DELETE", "/push/subscriptions", token, map[string]any{"hash": Hash(endpoint)}, 204)
	recovery["previousHash"] = Hash(endpoint)
	call("POST", "/push/subscriptions", token, recovery, 400)
	db.Model(&Delivery{}).Where("subscription_id=?", stored.ID).Count(&count)
	if count != 0 {
		t.Fatal("pending deliveries retained after opt-out")
	}
	call("POST", "/push/subscriptions", token, body, 201)
	notify()
	status = 410
	process()
	db.Model(&Subscription{}).Where("user_id=?", userID).Count(&count)
	if count != 0 {
		t.Fatal("expired endpoint retained")
	}
	call("POST", "/push/subscriptions", token, body, 201)
	notify()
	db.Model(&models.RefreshToken{}).Where("session_id=?", sessionID).Update("revoked_at", time.Now())
	process()
	if calls != 3 {
		t.Fatal("push sent after session revocation")
	}
	db.Model(&Subscription{}).Where("user_id=?", userID).Count(&count)
	if count != 0 {
		t.Fatal("revoked session retained")
	}
}
