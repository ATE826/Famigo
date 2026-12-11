package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"

	"github.com/ATE826/Famigo/backend/internal/calendar"
	"github.com/ATE826/Famigo/backend/internal/config"
	"github.com/ATE826/Famigo/backend/internal/database"
	"github.com/ATE826/Famigo/backend/internal/mail"
	"github.com/ATE826/Famigo/backend/internal/notifications"
)

type jsonObject = map[string]any

type familySession struct {
	owner, member *client
	path          string
}

func (f familySession) inviteMember() response {
	invite := f.owner.expect(200, "POST", f.path+"/invite", nil)
	return f.member.expect(200, "POST", "/api/families/join", jsonObject{"code": invite.Body["code"]})
}

func (f familySession) createHome(name, kind string) string {
	home := f.owner.expect(201, "POST", f.path+"/homes", jsonObject{"name": name, "kind": kind, "rooms": 2})
	return f.path + "/homes/" + str(home.Body["id"])
}

func newTestMailbox(t *testing.T) *httptest.Server {
	t.Helper()
	codePattern := regexp.MustCompile(`\b[0-9]{6}\b`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			To   []string
			Text string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.To) != 1 {
			t.Error("invalid email payload")
			http.Error(w, "expected one recipient", http.StatusBadRequest)
			return
		}
		code := codePattern.FindString(body.Text)
		if code == "" {
			t.Error("missing email code")
			http.Error(w, "missing email code", http.StatusBadRequest)
			return
		}
		testEmails.Store(body.To[0], code)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"fake-email"}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newFamilySession(t *testing.T, db *gorm.DB) familySession {
	t.Helper()
	mailbox := newTestMailbox(t)
	cfg := config.Config{
		JWTSecret: []byte("integration-secret-integration-secret"), AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: 24 * time.Hour,
		UploadDir: t.TempDir(), LegalVersion: "test", AuthRateLimit: 200, RateLimit: 20000,
		AllowedOrigins: []string{origin}, Mail: mail.Config{APIKey: "test", From: "test@example.test", BaseURL: mailbox.URL},
	}
	h, err := New(cfg, db, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	f := familySession{owner: newClient(t, srv.URL), member: newClient(t, srv.URL)}
	for name, c := range map[string]*client{"Анна": f.owner, "Иван": f.member} {
		email := uuid.NewString() + "@example.test"
		t.Cleanup(func() {
			testEmails.Delete(email)
			if err := db.Exec("DELETE FROM users WHERE email = ?", email).Error; err != nil {
				t.Error(err)
			}
		})
		c.register(name, email)
	}
	family := f.owner.expect(201, "POST", "/api/families", jsonObject{"name": "Семья"}).Body
	if family["role"] != "owner" {
		t.Fatalf("creator role = %v, want owner", family["role"])
	}
	id := str(family["id"])
	f.path = "/api/families/" + id
	t.Cleanup(func() {
		if err := db.Exec("DELETE FROM families WHERE id = ?", id).Error; err != nil {
			t.Error(err)
		}
	})
	return f
}

func TestFamilyAPI(t *testing.T) {
	dsn := os.Getenv("FAMIGO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires an isolated FAMIGO_TEST_DATABASE_URL")
	}
	ctx := t.Context()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	db, err := database.Connect(ctx, dsn, log)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close(db)
	if err := database.Migrate(ctx, db, log); err != nil {
		t.Fatal(err)
	}

	t.Run("invite grants family membership", func(t *testing.T) {
		f := newFamilySession(t, db)
		f.member.expect(404, "GET", f.path, nil)
		joined := f.inviteMember()
		if joined.Body["role"] != "member" {
			t.Fatalf("joined role = %v, want member", joined.Body["role"])
		}
		f.member.expect(200, "GET", f.path, nil)
	})
	t.Run("free plan keeps at most two homes", func(t *testing.T) {
		f := newFamilySession(t, db)
		f.createHome("Квартира", "apartment")
		f.createHome("Дача", "dacha")
		f.owner.expect(403, "POST", f.path+"/homes", jsonObject{"name": "Третий", "kind": "house", "rooms": 1})
		if n := len(f.owner.expect(200, "GET", f.path+"/homes", nil).Body["items"].([]any)); n != 2 {
			t.Fatalf("homes after rejected creation = %d, want 2", n)
		}
	})
	t.Run("products belong to the selected home", func(t *testing.T) {
		f := newFamilySession(t, db)
		f.inviteMember()
		flat, dacha := f.createHome("Квартира", "apartment"), f.createHome("Дача", "dacha")
		f.member.expect(201, "POST", flat+"/products", jsonObject{"name": "Молоко", "category": "dairy", "quantity": 0.25, "unit": "l", "expiresOn": time.Now().AddDate(0, 0, 10).Format(time.DateOnly)})
		items := f.owner.expect(200, "GET", flat+"/products", nil).Body["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("flat stock = %v, want one product", items)
		}
		milk := items[0].(jsonObject)
		if milk["quantity"] != 0.25 || milk["unit"] != "l" {
			t.Fatalf("milk stock = %v %v, want 0.25 l", milk["quantity"], milk["unit"])
		}
		if n := len(f.owner.expect(200, "GET", dacha+"/products", nil).Body["items"].([]any)); n != 0 {
			t.Fatalf("dacha stock contains %d products, want none", n)
		}
	})
	t.Run("task completion timestamp survives a repeated update", func(t *testing.T) {
		f := newFamilySession(t, db)
		f.inviteMember()
		tasks := f.createHome("Дача", "dacha") + "/tasks"
		task := f.owner.expect(201, "POST", tasks, jsonObject{"text": "Полить цветы"})
		p := tasks + "/" + str(task.Body["id"])
		setDone := func(done bool) any { return f.member.expect(200, "PATCH", p, jsonObject{"done": done}).Body["doneAt"] }
		first, again, cleared := setDone(true), setDone(true), setDone(false)
		if first == nil || again != first || cleared != nil {
			t.Fatalf("doneAt after complete/repeat/reopen = %v / %v / %v", first, again, cleared)
		}
	})
	t.Run("rejected expense leaves shared budget unchanged", func(t *testing.T) {
		f := newFamilySession(t, db)
		f.inviteMember()
		const day = "2026-11-28"
		const q = "?month=2026-11"
		transactions := f.path + "/transactions"
		for _, op := range []jsonObject{{"type": "income", "category": "salary", "amount": 500000, "occurredOn": day}, {"type": "expense", "category": "groceries", "amount": 125050, "occurredOn": day}} {
			f.owner.expect(201, "POST", transactions, op)
		}
		check := func() {
			t.Helper()
			s := f.member.expect(200, "GET", f.path+"/budget/summary"+q, nil).Body
			if s["income"] != float64(500000) || s["expense"] != float64(125050) || s["balance"] != float64(374950) {
				t.Fatalf("unexpected shared budget: %v", s)
			}
		}
		check()
		f.member.expect(422, "POST", transactions, jsonObject{"type": "expense", "category": "groceries", "amount": 0, "occurredOn": day})
		check()
		if n := len(f.owner.expect(200, "GET", transactions+q, nil).Body["items"].([]any)); n != 2 {
			t.Fatalf("history contains %d entries, want 2", n)
		}
	})
	t.Run("subscription requires management rights and enabled payments", func(t *testing.T) {
		f := newFamilySession(t, db)
		f.inviteMember()
		p := jsonObject{"plan": "premium", "period": "month"}
		f.member.expect(403, "POST", f.path+"/subscription", p)
		f.owner.expect(501, "POST", f.path+"/subscription", p)
	})
	t.Run("only one reminder per occurrence", func(t *testing.T) {
		f := newFamilySession(t, db)
		f.inviteMember()
		memberID := str(f.member.expect(200, "GET", "/api/me", nil).Body["id"])
		now := time.Now().UTC().Truncate(time.Minute)
		event := f.owner.expect(201, "POST", f.path+"/events", jsonObject{"title": "Поездка", "startsAt": now.Add(29 * time.Minute).Format(time.RFC3339), "memberIds": []string{memberID}, "reminderMinutes": 30})
		scheduler := calendar.NewService(db, notifications.NewService(db))
		for range 2 {
			if err := scheduler.DeliverDue(t.Context(), now); err != nil {
				t.Fatal(err)
			}
		}
		var deliveries, notices int64
		if err := db.Table("event_reminder_deliveries").Where("event_id=?", event.Body["id"]).Count(&deliveries).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Table("notifications").Where("user_id=? AND title=?", memberID, "Напоминание: Поездка").Count(&notices).Error; err != nil {
			t.Fatal(err)
		}
		if deliveries != 1 || notices != 1 {
			t.Fatalf("after two passes: deliveries=%d, recipient notices=%d; want one each", deliveries, notices)
		}
	})
	t.Run("chat history matches live delivery", func(t *testing.T) {
		f := newFamilySession(t, db)
		f.inviteMember()
		chats := f.member.expect(200, "GET", f.path+"/chats", nil).Body["items"].([]any)
		if len(chats) != 1 {
			t.Fatalf("got %d chats, want one family chat", len(chats))
		}
		messages := f.path + "/chats/" + str(chats[0].(jsonObject)["id"]) + "/messages"
		ticket := f.member.expect(200, "POST", "/api/chats/ws-ticket", nil)
		ws, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.member.base, "http")+"/api/chats/ws?ticket="+str(ticket.Body["ticket"]), http.Header{"Origin": []string{origin}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		if resp.StatusCode != 101 {
			t.Fatalf("websocket upgrade status = %d", resp.StatusCode)
		}
		id := str(f.owner.expect(201, "POST", messages, jsonObject{"text": "Выезд в 10"}).Body["id"])
		if id == "" {
			t.Fatal("created message has no ID")
		}
		if err := ws.SetReadDeadline(time.Now().Add(4 * time.Second)); err != nil {
			t.Fatal(err)
		}
		for {
			var ev struct {
				Type    string
				Message struct{ ID string }
			}
			if err := ws.ReadJSON(&ev); err != nil {
				t.Fatal(err)
			}
			if ev.Type == "message" {
				if ev.Message.ID != id {
					t.Fatalf("delivered message ID = %q, want %q", ev.Message.ID, id)
				}
				break
			}
		}
		ws.Close()
		history := f.member.expect(200, "GET", messages, nil).Body["items"].([]any)
		if len(history) != 1 || history[0].(jsonObject)["id"] != id {
			t.Fatalf("history = %v, want one message with ID %q", history, id)
		}
	})
	t.Run("logout revokes only the current session", func(t *testing.T) {
		f := newFamilySession(t, db)
		f.inviteMember()
		f.member.expect(204, "POST", "/api/auth/logout", nil)
		f.member.expect(401, "GET", "/api/me", nil)
		f.owner.expect(200, "GET", "/api/me", nil)
	})
}
