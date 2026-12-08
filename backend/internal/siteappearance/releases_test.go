package siteappearance

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ATE826/Famigo/backend/internal/database"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestReleaseDecisionsWithPostgres(t *testing.T) {
	testDSN := os.Getenv("FAMIGO_RELEASE_TEST_DATABASE")
	if testDSN == "" {
		t.Skip("FAMIGO_RELEASE_TEST_DATABASE is not set")
	}
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Connect(ctx, testDSN, log)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	var name string
	if err := pool.QueryRow("SELECT current_database()").Scan(&name); err != nil || name != "famigo_release_test" {
		t.Fatalf("use a disposable famigo_release_test database: %q, %v", name, err)
	}
	if err := database.Migrate(ctx, db, log); err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	t.Cleanup(func() { tx.Rollback() })
	if err := tx.Exec("INSERT INTO users (email, password_hash, name) VALUES ('release-one@example.invalid', 'test', 'One'), ('release-two@example.invalid', 'test', 'Two')").Error; err != nil {
		t.Fatal(err)
	}
	publishID, skipID := uuid.New(), uuid.New()
	if err := tx.Exec(`
		INSERT INTO site_release_notifications(id, release_key, body)
		VALUES (?, 'publish-qa', 'Published draft'), (?, 'skip-qa', 'Skipped draft')`, publishID, skipID).Error; err != nil {
		t.Fatal(err)
	}
	service := New(tx)
	router := gin.New()
	router.GET("/releases", service.GetReleaseNotifications)
	router.PUT("/releases", service.SetReleaseNotifications)
	router.POST("/releases/:id/decision", service.DecideReleaseNotification)

	request := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, r)
		if recorder.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, recorder.Code, status, recorder.Body.String())
		}
		return recorder
	}
	assertCount := func(want int) {
		t.Helper()
		var count int
		if err := tx.Raw("SELECT count(*) FROM notifications WHERE title = 'Famigo' AND body IN ('Published draft', 'Skipped draft')").Row().Scan(&count); err != nil || count != want {
			t.Fatalf("notifications: got %d, want %d, error %v", count, want, err)
		}
	}

	request(http.MethodPut, "/releases", `{"enabled":false}`, http.StatusOK)
	publishPath := "/releases/" + publishID.String() + "/decision"
	skipPath := "/releases/" + skipID.String() + "/decision"
	request(http.MethodPost, publishPath, `{"publish":true}`, http.StatusConflict)
	request(http.MethodPost, skipPath, `{"publish":false}`, http.StatusNoContent)
	assertCount(0)

	request(http.MethodPut, "/releases", `{"enabled":true}`, http.StatusOK)
	request(http.MethodPost, publishPath, `{"publish":true}`, http.StatusNoContent)
	request(http.MethodPost, publishPath, `{"publish":true}`, http.StatusNoContent)
	request(http.MethodPost, skipPath, `{"publish":true}`, http.StatusConflict)
	assertCount(2)
	response := request(http.MethodGet, "/releases", "", http.StatusOK)
	var state struct {
		Enabled bool
		Drafts  []releaseDraft
	}
	if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil || !state.Enabled || len(state.Drafts) != 0 {
		t.Fatalf("unexpected admin state: %s, error %v", response.Body.String(), err)
	}
}
