package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ATE826/Famigo/backend/internal/config"
	"github.com/ATE826/Famigo/backend/internal/database"
	"github.com/ATE826/Famigo/backend/internal/fieldcrypt"
	"github.com/ATE826/Famigo/backend/internal/mail"
	"github.com/google/uuid"
)

// Opt-in browser test against a separate PostgreSQL database and the built client.
func TestCourseBrowser(t *testing.T) {
	if os.Getenv("FAMIGO_BROWSER_TEST") != "1" {
		t.Skip("requires PostgreSQL, frontend build and Playwright")
	}
	dbURL := os.Getenv("FAMIGO_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Fatal("set FAMIGO_TEST_DATABASE_URL to an isolated test database")
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Connect(context.Background(), dbURL, log)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close(db)
	if err = database.Migrate(context.Background(), db, log); err != nil {
		t.Fatal(err)
	}
	mailbox := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var letter struct {
			To   []string
			Text string
		}
		if json.NewDecoder(r.Body).Decode(&letter) != nil || len(letter.To) != 1 {
			http.Error(w, "invalid test mail", 400)
			return
		}
		testEmails.Store(letter.To[0], regexp.MustCompile(`\b[0-9]{6}\b`).FindString(letter.Text))
		fmt.Fprint(w, `{"id":"local"}`)
	}))
	defer mailbox.Close()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	key := bytes.Repeat([]byte{1}, 32)
	cfg := config.Config{Mail: mail.Config{APIKey: "test", From: "qa@example.test", BaseURL: mailbox.URL}, MessageKeys: []fieldcrypt.Key{{ID: 1, Secret: key}}, JWTSecret: key, AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: time.Hour, AllowedOrigins: []string{srv.URL}, UploadDir: t.TempDir(), LegalVersion: "test", RateLimit: 10000, AuthRateLimit: 100}
	handler, err := New(cfg, db, log)
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/api/", handler)
	root := "../../../frontend/dist"
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(filepath.Base(r.URL.Path), ".") {
			http.FileServer(http.Dir(root)).ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, root+"/index.html")
	})
	type session struct{ Cookie, Token, ID string }
	users := []session{}
	for _, name := range []string{"Антон", "Борис", "Вера"} {
		c := newClient(t, srv.URL)
		c.register(name, uuid.NewString()+"@example.test")
		u, _ := url.Parse(srv.URL + "/api/auth/refresh")
		cookies := c.http.Jar.Cookies(u)
		if len(cookies) != 1 {
			t.Fatal("expected refresh cookie")
		}
		users = append(users, session{cookies[0].Value, c.token, str(c.expect(200, "GET", "/api/me", nil).Body["id"])})
	}
	input, _ := json.Marshal(map[string]any{"url": srv.URL, "users": users})
	cmd := exec.Command("node", "../../../reports/browser-tests/course.cjs")
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
