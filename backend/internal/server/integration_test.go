package server

// Интеграционный тест: настоящий HTTP-сервер и настоящий PostgreSQL.
// Запускается, только если задана FAMIGO_TEST_DATABASE_URL (пустая тестовая база!):
//
//	FAMIGO_TEST_DATABASE_URL=postgres://famigo:famigo@localhost:5432/famigo_test go test ./internal/server
//
// Проверяет не только «работает ли», но и типичные атаки: чужие данные по id (IDOR),
// SQL-инъекции, подмену полей, повтор украденного refresh-токена, CSRF, обход лимитов.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/ATE826/Famigo/backend/internal/ai"
	"github.com/ATE826/Famigo/backend/internal/calendar"
	"github.com/ATE826/Famigo/backend/internal/chats"
	"github.com/ATE826/Famigo/backend/internal/config"
	"github.com/ATE826/Famigo/backend/internal/database"
	"github.com/ATE826/Famigo/backend/internal/fieldcrypt"
	"github.com/ATE826/Famigo/backend/internal/mail"
	"github.com/ATE826/Famigo/backend/internal/models"
	"github.com/ATE826/Famigo/backend/internal/notifications"
)

const origin = "http://localhost:5173"

var testEmails sync.Map

type client struct {
	t     *testing.T
	base  string
	http  *http.Client
	token string
}

type response struct {
	Status int
	Body   map[string]any
	Raw    string
	Header http.Header
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, headers ...string) response {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		switch b := body.(type) {
		case string:
			reader = strings.NewReader(b)
		default:
			data, _ := json.Marshal(b)
			reader = bytes.NewReader(data)
		}
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	r := response{Status: resp.StatusCode, Raw: string(raw), Header: resp.Header}
	json.Unmarshal(raw, &r.Body)
	return r
}

func (c *client) expect(want int, method, path string, body any, headers ...string) response {
	c.t.Helper()
	r := c.do(method, path, body, headers...)
	if r.Status != want {
		c.t.Fatalf("%s %s: status %d, want %d; body: %s", method, path, r.Status, want, r.Raw)
	}
	if (path == "/api/auth/register" || path == "/api/auth/login") && r.Status < 300 && r.Body["challengeId"] != nil {
		if r.Body["accessToken"] != nil || r.Header.Get("Set-Cookie") != "" {
			c.t.Fatal("session issued before code verification")
		}
		value, ok := testEmails.Load(str(r.Body["email"]))
		if !ok {
			c.t.Fatal("no email delivered")
		}
		r = c.expect(200, "POST", "/api/auth/email/verify", map[string]any{"challengeId": r.Body["challengeId"], "code": value})
	}
	return r
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func (c *client) register(name, email string) {
	c.t.Helper()
	r := c.expect(http.StatusCreated, "POST", "/api/auth/register", map[string]any{
		"name": name, "email": email, "password": "correct horse1!", "birthday": "1990-05-01",
		"acceptTerms": true, "acceptData": true,
	})
	c.token = str(r.Body["accessToken"])
}

func pngFile(t *testing.T) []byte {
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 40, 40)))
	return buf.Bytes()
}

func (c *client) upload(path, field, filename string, data []byte, methods ...string) response {
	c.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile(field, filename)
	part.Write(data)
	if len(methods) > 1 {
		for _, option := range methods[1:] {
			if key, value, ok := strings.Cut(option, "="); ok {
				w.WriteField(key, value)
			}
		}
	}
	w.Close()
	method := "PUT"
	if len(methods) > 0 {
		method = methods[0]
	}
	req, _ := http.NewRequest(method, c.base+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	r := response{Status: resp.StatusCode, Raw: string(raw), Header: resp.Header}
	json.Unmarshal(raw, &r.Body)
	return r
}

func (c *client) uploadAlbum(path string, files [][]byte, fields map[string]string) response {
	c.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for i, data := range files {
		part, _ := w.CreateFormFile("file", fmt.Sprintf("photo-%d.png", i))
		part.Write(data)
	}
	for key, value := range fields {
		w.WriteField(key, value)
	}
	w.Close()
	req, _ := http.NewRequest("POST", c.base+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	r := response{Status: resp.StatusCode, Raw: string(raw), Header: resp.Header}
	json.Unmarshal(raw, &r.Body)
	return r
}

func TestAPIIntegration(t *testing.T) {
	url := os.Getenv("FAMIGO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("FAMIGO_TEST_DATABASE_URL не задан — интеграционный тест пропущен")
	}
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	db, err := database.Connect(ctx, url, log)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close(db)
	if err := database.Migrate(ctx, db, log); err != nil {
		t.Fatal(err)
	}
	// Повторный запуск миграций ничего не ломает.
	if err := database.Migrate(ctx, db, log); err != nil {
		t.Fatal(err)
	}

	// Два ключа: первый активный. Шаг про смену ключа меняет их местами.
	key1 := fieldcrypt.Key{ID: 1, Secret: bytes.Repeat([]byte{1}, fieldcrypt.KeySize)}
	key2 := fieldcrypt.Key{ID: 2, Secret: bytes.Repeat([]byte{2}, fieldcrypt.KeySize)}

	// Нейросеть в тесте поддельная: отвечает заготовкой и запоминает, что ей прислали.
	var aiRequest atomic.Value
	fakeAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		aiRequest.Store(string(body))
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": fakeDishes}}},
		})
	}))
	defer fakeAI.Close()
	fakeMail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			To   []string `json:"to"`
			Text string   `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		code := regexp.MustCompile(`\b[0-9]{6}\b`).FindString(body.Text)
		if len(body.To) != 1 || code == "" {
			t.Error("invalid email payload")
			w.WriteHeader(400)
			return
		}
		testEmails.Store(body.To[0], code)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"fake-email"}`))
	}))
	defer fakeMail.Close()

	cfg := config.Config{
		Mail:            mail.Config{APIKey: "test-only", From: "test@example.com", BaseURL: fakeMail.URL},
		AI:              ai.Config{BaseURL: fakeAI.URL, Model: "fake-model", Timeout: 10 * time.Second, MaxConcurrent: 1},
		MessageKeys:     []fieldcrypt.Key{key1},
		JWTSecret:       []byte("integration-secret-integration-secret"),
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 24 * time.Hour,
		CookieSameSite:  http.SameSiteStrictMode,
		AllowedOrigins:  []string{origin},
		UploadDir:       t.TempDir(),
		DemoPayments:    true,
		LegalVersion:    "test",
		// Все запросы теста идут с одного IP: поднимаем общий лимит, иначе он сработает раньше,
		// чем мы успеем всё проверить. Лимит попыток на одну почту остаётся боевым.
		AuthRateLimit: 10000,
		RateLimit:     100000,
	}
	handler, err := New(cfg, db, log)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	defer srv.Close()

	run := uuid.NewString()[:8]
	email := func(name string) string { return fmt.Sprintf("%s-%s@example.com", name, run) }

	anton, bob, eve := newClient(t, srv.URL), newClient(t, srv.URL), newClient(t, srv.URL)

	// Шаги идут по порядку и зависят друг от друга, поэтому это не отдельные подтесты.
	step := func(name string, fn func(t *testing.T)) {
		t.Log("▶ " + name)
		fn(t)
	}

	step("health и заголовки безопасности", func(t *testing.T) {
		r := anton.expect(200, "GET", "/api/health", nil)
		for _, h := range []string{"X-Content-Type-Options", "X-Frame-Options", "Content-Security-Policy", "Cache-Control"} {
			if r.Header.Get(h) == "" {
				t.Errorf("нет заголовка %s", h)
			}
		}
		if anton.do("GET", "/api/nope", nil).Status != 404 {
			t.Error("неизвестный адрес должен давать 404")
		}
	})

	step("регистрация: проверка ввода", func(t *testing.T) {
		r := anton.expect(422, "POST", "/api/auth/register", map[string]any{
			"name": "", "email": "not-an-email", "password": "123", "birthday": "2999-01-01",
		})
		fields, _ := r.Body["error"].(map[string]any)["fields"].(map[string]any)
		for _, f := range []string{"name", "email", "password", "birthday", "acceptTerms", "acceptData"} {
			if fields[f] == nil {
				t.Errorf("нет ошибки для поля %s: %s", f, r.Raw)
			}
		}
	})

	step("регистрация: нельзя обойти требования к сложности пароля через API", func(t *testing.T) {
		for _, password := range []string{"password1", "password!", "пароль1!", "Password1 "} {
			address := email("weak")
			anton.expect(422, "POST", "/api/auth/register", map[string]any{"name": "Weak test", "email": address, "password": password, "birthday": "1990-05-01", "acceptTerms": true, "acceptData": true})
			var count int64
			db.Table("pending_registrations").Where("email = ?", address).Count(&count)
			if count != 0 {
				t.Fatal("слабый пароль создал заявку на регистрацию")
			}
		}
	})

	anton.register("Антон", email("anton"))
	step("email: no session before code, wrong code, cooldown, verification and replay", func(t *testing.T) {
		c := newClient(t, srv.URL)
		r := c.do("POST", "/api/auth/register", map[string]any{"name": "Email test", "email": email("verify"), "password": "correct horse1!", "birthday": "1990-05-01", "acceptTerms": true, "acceptData": true})
		if r.Status != 201 || r.Body["accessToken"] != nil || r.Header.Get("Set-Cookie") != "" {
			t.Fatalf("pending response: %s", r.Raw)
		}
		c.expect(401, "GET", "/api/me", nil)
		id := r.Body["challengeId"]
		code, _ := testEmails.Load(email("verify"))
		wrong := "000000"
		if code == wrong {
			wrong = "111111"
		}
		c.expect(422, "POST", "/api/auth/email/verify", map[string]any{"challengeId": id, "code": wrong})
		c.expect(429, "POST", "/api/auth/email/resend", map[string]any{"challengeId": id})
		if err := db.Exec("UPDATE pending_registrations SET created_at = now() - interval '61 seconds' WHERE id = ?", id).Error; err != nil {
			t.Fatal(err)
		}
		c.expect(200, "POST", "/api/auth/email/resend", map[string]any{"challengeId": id})
		code, _ = testEmails.Load(email("verify"))
		session := c.expect(200, "POST", "/api/auth/email/verify", map[string]any{"challengeId": id, "code": code})
		c.token = str(session.Body["accessToken"])
		profile := c.expect(200, "GET", "/api/me", nil)
		if profile.Body["emailVerified"] != true {
			t.Fatal("email not marked verified")
		}
		c.expect(422, "POST", "/api/auth/email/verify", map[string]any{"challengeId": id, "code": code})
	})
	step("email: attempt limit and expiration", func(t *testing.T) {
		c := newClient(t, srv.URL)
		pending := c.do("POST", "/api/auth/login", map[string]any{"email": email("verify"), "password": "correct horse1!"})
		if pending.Status != 200 || pending.Body["accessToken"] != nil {
			t.Fatalf("login bypass: %s", pending.Raw)
		}
		id := pending.Body["challengeId"]
		code, _ := testEmails.Load(email("verify"))
		wrong := "000000"
		if code == wrong {
			wrong = "111111"
		}
		for range 5 {
			c.expect(422, "POST", "/api/auth/email/verify", map[string]any{"challengeId": id, "code": wrong})
		}
		c.expect(422, "POST", "/api/auth/email/verify", map[string]any{"challengeId": id, "code": code})
		if err := db.Exec("UPDATE verification_codes SET attempts = 0, expires_at = now() - interval '1 second' WHERE id = ?", id).Error; err != nil {
			t.Fatal(err)
		}
		c.expect(422, "POST", "/api/auth/email/verify", map[string]any{"challengeId": id, "code": code})
		c.expect(422, "POST", "/api/auth/email/resend", map[string]any{"challengeId": id})
	})
	bob.register("Боб", email("bob"))
	eve.register("Ева", email("eve"))

	step("повторная почта в другом регистре", func(t *testing.T) {
		r := newClient(t, srv.URL).expect(409, "POST", "/api/auth/register", map[string]any{
			"name": "Клон", "email": strings.ToUpper(email("anton")), "password": "correct horse1!",
			"birthday": "1990-05-01", "acceptTerms": true, "acceptData": true,
		})
		if !strings.Contains(r.Raw, "email_taken") {
			t.Fatal(r.Raw)
		}
	})

	step("вход: одинаковый ответ для чужой почты и неверного пароля", func(t *testing.T) {
		c := newClient(t, srv.URL)
		wrongPass := c.expect(401, "POST", "/api/auth/login", map[string]any{"email": email("anton"), "password": "wrong password"})
		noUser := c.expect(401, "POST", "/api/auth/login", map[string]any{"email": email("ghost"), "password": "wrong password"})
		if str(wrongPass.Body["error"].(map[string]any)["message"]) != str(noUser.Body["error"].(map[string]any)["message"]) {
			t.Fatal("ответы различаются — можно узнать, кто зарегистрирован")
		}
		c.expect(200, "POST", "/api/auth/login", map[string]any{"email": strings.ToUpper(email("anton")), "password": "correct horse1!"})
	})

	step("доступ без токена и с поддельным токеном", func(t *testing.T) {
		c := newClient(t, srv.URL)
		c.expect(401, "GET", "/api/me", nil)
		c.token = anton.token[:len(anton.token)-3] + "abc"
		c.expect(401, "GET", "/api/me", nil)
		c.token = "eyJhbGciOiJub25lIn0.eyJzdWIiOiIxIn0."
		c.expect(401, "GET", "/api/me", nil)
	})

	step("подмена лишних полей (mass assignment)", func(t *testing.T) {
		anton.expect(400, "PATCH", "/api/me", map[string]any{"name": "Антон", "email": "hacker@evil.ru"})
		anton.expect(400, "PATCH", "/api/me", map[string]any{"role": "owner"})
	})

	step("refresh: ротация и защита от повтора украденного токена", func(t *testing.T) {
		c := newClient(t, srv.URL)
		c.expect(200, "POST", "/api/auth/login", map[string]any{"email": email("anton"), "password": "correct horse1!"})
		u, _ := http.NewRequest("GET", srv.URL+"/api/auth", nil)
		first := c.http.Jar.Cookies(u.URL)
		if len(first) == 0 {
			t.Fatal("нет куки refresh-токена")
		}
		stolen := first[0].Value

		c.expect(200, "POST", "/api/auth/refresh", nil)

		// Повтор сразу после обмена — это не кража: так бывает, когда браузер оборвал запрос
		// (перезагрузили страницу) или две вкладки обновили сессию одновременно.
		tab := newClient(t, srv.URL)
		tab.http.Jar.SetCookies(u.URL, []*http.Cookie{{Name: "famigo_refresh", Value: stolen, Path: "/api/auth"}})
		tab.expect(200, "POST", "/api/auth/refresh", nil)
		c.expect(200, "POST", "/api/auth/refresh", nil)

		// Через 30 секунд повтор старого токена — уже признак кражи. Чтобы не ждать,
		// сдвигаем время обмена в прошлое прямо в базе.
		sum := sha256.Sum256([]byte(stolen))
		if err := db.Model(&models.RefreshToken{}).Where("token_hash = ?", hex.EncodeToString(sum[:])).
			Update("replaced_at", time.Now().Add(-time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
		attacker := newClient(t, srv.URL)
		attacker.http.Jar.SetCookies(u.URL, []*http.Cookie{{Name: "famigo_refresh", Value: stolen, Path: "/api/auth"}})
		attacker.expect(401, "POST", "/api/auth/refresh", nil)

		// После этого все сессии пользователя завершены — и у настоящего владельца, и во второй вкладке.
		c.expect(401, "POST", "/api/auth/refresh", nil)
		tab.expect(401, "POST", "/api/auth/refresh", nil)

		// Завершены все сессии Антона, в том числе основная: её access-токен тоже перестал работать
		// сразу, а не через 15 минут. Дальше тест продолжает с новым входом.
		anton.expect(401, "GET", "/api/me", nil)
		r := anton.expect(200, "POST", "/api/auth/login", map[string]any{"email": email("anton"), "password": "correct horse1!"})
		anton.token = str(r.Body["accessToken"])
		anton.expect(200, "GET", "/api/me", nil)
	})

	step("выход сразу отзывает access-токен (а не через 15 минут)", func(t *testing.T) {
		// Входим под Бобом: у Антона лимит попыток на почту (10 в минуту) уже потрачен предыдущими шагами.
		login := func(c *client) string {
			r := c.expect(200, "POST", "/api/auth/login", map[string]any{"email": email("bob"), "password": "correct horse1!"})
			return str(r.Body["accessToken"])
		}
		phone, laptop := newClient(t, srv.URL), newClient(t, srv.URL)
		phone.token, laptop.token = login(phone), login(laptop)
		phone.expect(200, "GET", "/api/me", nil)

		// Обновление сессии не ломает прежний токен той же сессии: сессия одна.
		before := phone.token
		r := phone.expect(200, "POST", "/api/auth/refresh", nil)
		phone.token = str(r.Body["accessToken"])
		phone.expect(200, "GET", "/api/me", nil)

		phone.expect(204, "POST", "/api/auth/logout", nil)
		phone.expect(401, "GET", "/api/me", nil)
		stale := newClient(t, srv.URL)
		stale.token = before
		stale.expect(401, "GET", "/api/me", nil)

		// Другое устройство продолжает работать: выход завершает только свою сессию.
		laptop.expect(200, "GET", "/api/me", nil)
	})

	step("смена пароля и «выйти везде» отзывают все прежние токены", func(t *testing.T) {
		dave, other := newClient(t, srv.URL), newClient(t, srv.URL)
		dave.register("Дэйв", email("dave"))
		r := other.expect(200, "POST", "/api/auth/login", map[string]any{"email": email("dave"), "password": "correct horse1!"})
		other.token = str(r.Body["accessToken"])
		other.expect(200, "GET", "/api/me", nil)

		changed := dave.expect(200, "PUT", "/api/me/password", map[string]any{"currentPassword": "correct horse1!", "newPassword": "battery staple"})
		dave.expect(401, "GET", "/api/me", nil)  // сессия, из которой меняли пароль, завершена
		other.expect(401, "GET", "/api/me", nil) // и все остальные тоже
		dave.token = str(changed.Body["accessToken"])
		dave.expect(200, "GET", "/api/me", nil) // новая сессия работает

		again := newClient(t, srv.URL)
		r = again.expect(200, "POST", "/api/auth/login", map[string]any{"email": email("dave"), "password": "battery staple"})
		again.token = str(r.Body["accessToken"])
		dave.expect(204, "POST", "/api/auth/logout-all", nil)
		dave.expect(401, "GET", "/api/me", nil)
		again.expect(401, "GET", "/api/me", nil)
	})

	step("регистрация: строгий лимит с одного адреса затрудняет перебор почт", func(t *testing.T) {
		strict := cfg
		strict.AuthRateLimit = 4 // регистрация: 1 в минуту в среднем, не больше 3 подряд
		handler, err := New(strict, db, log)
		if err != nil {
			t.Fatal(err)
		}
		strictSrv := httptest.NewServer(handler)
		defer strictSrv.Close()

		c := newClient(t, strictSrv.URL)
		for i := range 4 {
			want := http.StatusCreated
			if i == 3 {
				want = http.StatusTooManyRequests
			}
			r := c.do("POST", "/api/auth/register", map[string]any{
				"name": "Лимит", "email": fmt.Sprintf("limit%d-%s@example.com", i, run), "password": "correct horse1!",
				"birthday": "1990-05-01", "acceptTerms": true, "acceptData": true,
			})
			if r.Status != want {
				t.Fatalf("registration status=%d want=%d: %s", r.Status, want, r.Raw)
			}
		}
	})

	step("WebSocket закрывается после выхода, а не живёт до конца срока", func(t *testing.T) {
		defer func(old time.Duration) { chats.SessionCheckPeriod = old }(chats.SessionCheckPeriod)
		chats.SessionCheckPeriod = 200 * time.Millisecond
		// Период проверки читается в момент открытия соединения.
		c := newClient(t, srv.URL)
		c.register("Икс", email("ws"))
		ticket := str(c.expect(200, "POST", "/api/chats/ws-ticket", nil).Body["ticket"])
		header := http.Header{}
		header.Set("Origin", origin)
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/api/chats/ws?ticket="+ticket, header)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()

		c.expect(204, "POST", "/api/auth/logout", nil)
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, _, err := conn.ReadMessage(); err == nil {
			t.Fatal("после выхода соединение должно закрыться")
		} else if ne, ok := err.(interface{ Timeout() bool }); ok && ne.Timeout() {
			t.Fatal("соединение не закрылось после выхода")
		}
	})

	step("CSRF: refresh с чужого сайта", func(t *testing.T) {
		anton.expect(403, "POST", "/api/auth/refresh", nil, "Origin", "https://evil.example")
	})

	step("CORS: чужой сайт не получает разрешения", func(t *testing.T) {
		r := anton.do("GET", "/api/me", nil, "Origin", "https://evil.example")
		if r.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("чужому сайту выдан Allow-Origin")
		}
		r = anton.do("GET", "/api/me", nil, "Origin", origin)
		if r.Header.Get("Access-Control-Allow-Origin") != origin {
			t.Fatal("своему фронтенду не выдан Allow-Origin")
		}
	})

	var familyID, homeA, homeB string

	step("семья, приглашение и вступление", func(t *testing.T) {
		r := anton.expect(201, "POST", "/api/families", map[string]any{"name": "Семья Ивановых"})
		familyID = str(r.Body["id"])
		if str(r.Body["role"]) != "owner" {
			t.Fatalf("создатель должен быть владельцем: %s", r.Raw)
		}
		inv := bob.do("POST", "/api/families/"+familyID+"/invite", nil)
		if inv.Status != 404 {
			t.Fatalf("не участник не должен получить код приглашения: %d", inv.Status)
		}
		code := str(anton.expect(200, "POST", "/api/families/"+familyID+"/invite", nil).Body["code"])
		again := str(anton.expect(200, "POST", "/api/families/"+familyID+"/invite", nil).Body["code"])
		if code != again {
			t.Fatal("действующий код должен переиспользоваться")
		}
		bob.expect(400, "POST", "/api/families/join", map[string]any{"code": "AAAAA"})
		bob.expect(200, "POST", "/api/families/join", map[string]any{"code": strings.ToLower(code)})
		bob.expect(409, "POST", "/api/families/join", map[string]any{"code": code})

		n := anton.expect(200, "GET", "/api/notifications", nil)
		if !strings.Contains(n.Raw, "Боб теперь в семье") {
			t.Fatalf("владелец не получил уведомление о новом участнике: %s", n.Raw)
		}
	})

	var bobID string
	step("удаление уведомлений: только свои, одно или все", func(t *testing.T) {
		a, b := newClient(t, srv.URL), newClient(t, srv.URL)
		a.register("Notice A", email("notice-delete-a"))
		b.register("Notice B", email("notice-delete-b"))
		aid := uuid.MustParse(str(a.expect(200, "GET", "/api/me", nil).Body["id"]))
		bid := uuid.MustParse(str(b.expect(200, "GET", "/api/me", nil).Body["id"]))
		rows := []models.Notification{{UserID: aid, Type: "family", Title: "Delete one"}, {UserID: aid, Type: "family", Title: "Delete all"}, {UserID: bid, Type: "family", Title: "Keep other user"}}
		if err := db.Create(&rows).Error; err != nil {
			t.Fatal(err)
		}
		b.expect(404, "DELETE", "/api/notifications/"+rows[0].ID.String(), nil)
		a.expect(204, "DELETE", "/api/notifications/"+rows[0].ID.String(), nil)
		if count := a.expect(200, "GET", "/api/notifications/unread-count", nil).Body["count"]; count != float64(1) {
			t.Fatalf("wrong unread after single delete: %v", count)
		}
		a.expect(204, "DELETE", "/api/notifications", nil)
		if len(a.expect(200, "GET", "/api/notifications", nil).Body["items"].([]any)) != 0 {
			t.Fatal("bulk delete did not clear own history")
		}
		if !strings.Contains(b.expect(200, "GET", "/api/notifications", nil).Raw, "Keep other user") {
			t.Fatal("bulk delete removed another user's notification")
		}
		a.expect(204, "DELETE", "/api/notifications", nil)
	})
	step("реакции: любой участник, переключение, сохранение и защита", func(t *testing.T) {
		prefix := "/api/families/" + familyID + "/chats/"
		chats := anton.expect(200, "GET", "/api/families/"+familyID+"/chats", nil)
		var chatID string
		for _, raw := range chats.Body["items"].([]any) {
			row := raw.(map[string]any)
			if row["kind"] == "family" {
				chatID = str(row["id"])
			}
		}
		if chatID == "" {
			t.Fatal("family chat missing")
		}
		msg := anton.expect(201, "POST", prefix+chatID+"/messages", map[string]any{"text": "reaction test"})
		mid := str(msg.Body["id"])
		defer db.Where("id=?", mid).Delete(&models.Message{})
		path := prefix + chatID + "/messages/" + mid + "/reaction"
		bob.expect(200, "PUT", path, map[string]any{"emoji": "👍"})
		anton.expect(200, "PUT", path, map[string]any{"emoji": "👍"})
		history := bob.expect(200, "GET", prefix+chatID+"/messages", nil)
		if !strings.Contains(history.Raw, "reactions") || !strings.Contains(history.Raw, "👍") {
			t.Fatal("reaction missing in history")
		}
		bob.expect(200, "PUT", path, map[string]any{"emoji": "❤️"})
		cleared := bob.expect(200, "PUT", path, map[string]any{"emoji": "❤️"})
		if strings.Contains(cleared.Raw, "❤️") {
			t.Fatal("repeat did not remove reaction")
		}
		anton.expect(400, "PUT", path, map[string]any{"emoji": "invalid"})
		foreign := newClient(t, srv.URL)
		foreign.register("Reaction outsider", email("reaction-outsider"))
		foreign.expect(404, "PUT", path, map[string]any{"emoji": "🔥"})
		photo := anton.upload(prefix+chatID+"/media", "file", "photo.png", pngFile(t), "POST")
		if photo.Status != 201 {
			t.Fatalf("media upload: %s", photo.Raw)
		}
		defer db.Where("id=?", str(photo.Body["id"])).Delete(&models.Message{})
		bob.expect(200, "PUT", prefix+chatID+"/messages/"+str(photo.Body["id"])+"/reaction", map[string]any{"emoji": "🎉"})
		anton.expect(204, "DELETE", prefix+chatID+"/messages/"+mid, nil)
		bob.expect(404, "PUT", path, map[string]any{"emoji": "👍"})
	})
	step("присутствие: активность, срок и доступ только семье", func(t *testing.T) {
		path := "/api/families/" + familyID + "/presence"
		before := bob.expect(200, "GET", path, nil)
		if strings.Contains(before.Raw, `"online":true`) {
			t.Fatal("new users incorrectly online")
		}
		anton.expect(204, "POST", "/api/me/presence", nil)
		anton.expect(204, "POST", "/api/me/presence", nil) // Another device refreshes the same lease.
		after := bob.expect(200, "GET", path, nil)
		if !strings.Contains(after.Raw, `"online":true`) || !strings.Contains(after.Raw, `"lastSeenAt":"`) {
			t.Fatal("presence heartbeat not visible to family")
		}
		outsider := newClient(t, srv.URL)
		outsider.expect(401, "GET", path, nil)
		if err := db.Exec("UPDATE users SET last_seen_at=now()-interval '61 seconds' WHERE id IN (SELECT user_id FROM family_members WHERE family_id=?)", familyID).Error; err != nil {
			t.Fatal(err)
		}
		expired := bob.expect(200, "GET", path, nil)
		if strings.Contains(expired.Raw, `"online":true`) || !strings.Contains(expired.Raw, `"lastSeenAt":"`) {
			t.Fatal("expired lease lost last seen or stayed online")
		}
	})
	step("аватар семьи: загрузка, сохранение и права", func(t *testing.T) {
		path := "/api/families/" + familyID + "/avatar"
		if r := bob.upload(path, "avatar", "photo.png", pngFile(t)); r.Status != 403 {
			t.Fatalf("member changed family avatar: %d", r.Status)
		}
		r := anton.upload(path, "avatar", "photo.png", pngFile(t))
		if r.Status != 200 {
			t.Fatalf("family avatar upload: %s", r.Raw)
		}
		url := str(r.Body["avatarUrl"])
		if !strings.HasPrefix(url, "/api/uploads/avatars/") {
			t.Fatal("missing avatar URL")
		}
		d := bob.expect(200, "GET", "/api/families/"+familyID, nil)
		if str(d.Body["avatarUrl"]) != url {
			t.Fatal("avatar not shared or persisted")
		}
		if bad := anton.upload(path, "avatar", "bad.png", []byte("not an image")); bad.Status != 400 {
			t.Fatalf("invalid image accepted: %d", bad.Status)
		}
	})
	step("роли: правила как на фронтенде", func(t *testing.T) {
		d := anton.expect(200, "GET", "/api/families/"+familyID, nil)
		members := d.Body["members"].([]any)
		var antonID string
		for _, m := range members {
			mm := m.(map[string]any)
			if mm["name"] == "Боб" {
				bobID = str(mm["userId"])
			} else {
				antonID = str(mm["userId"])
			}
			if _, leaked := mm["email"]; leaked {
				t.Fatal("почта участников не должна отдаваться семье")
			}
		}
		bob.expect(403, "PATCH", "/api/families/"+familyID+"/members/"+antonID, map[string]any{"role": "member"})
		bob.expect(403, "DELETE", "/api/families/"+familyID+"/members/"+antonID, nil)
		anton.expect(422, "PATCH", "/api/families/"+familyID+"/members/"+bobID, map[string]any{"role": "owner"})
		anton.expect(204, "PATCH", "/api/families/"+familyID+"/members/"+bobID, map[string]any{"role": "admin"})
		bob.expect(403, "DELETE", "/api/families/"+familyID+"/members/"+antonID, nil)
	})

	step("семейная подписка: права, общий тариф и понижение плательщика", func(t *testing.T) {
		fid := str(anton.expect(201, "POST", "/api/families", map[string]any{"name": "Семейный тариф"}).Body["id"])
		defer db.Exec("DELETE FROM families WHERE id=?", fid)
		base := "/api/families/" + fid
		// Membership is a fixture here; joining and its rate limit have a separate scenario.
		if err := db.Exec("INSERT INTO family_members(family_id,user_id,role) VALUES (?,?,'member')", fid, bobID).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO chat_members(chat_id,user_id) SELECT id,? FROM chats WHERE family_id=? AND kind='family'", bobID, fid).Error; err != nil {
			t.Fatal(err)
		}
		purchase := map[string]any{"plan": "premium", "period": "month"}
		bob.expect(403, "POST", base+"/subscription", purchase)
		anton.expect(200, "POST", base+"/subscription", purchase)
		shared := bob.expect(200, "GET", base+"/subscription", nil)
		if shared.Body["plan"].(map[string]any)["id"] != "premium" || shared.Body["plan"].(map[string]any)["priceMonth"] != float64(49900) {
			t.Fatal("общий тариф или семейная цена не совпали")
		}
		bob.expect(403, "POST", base+"/subscription/cancel", nil)
		anton.expect(204, "PATCH", base+"/members/"+bobID, map[string]any{"role": "admin"})
		plus := bob.expect(200, "POST", base+"/subscription", map[string]any{"plan": "premium_plus", "period": "year"})
		if p := plus.Body["plan"].(map[string]any); p["priceMonth"] != float64(149900) || p["priceYear"] != float64(1499000) {
			t.Fatal("неверная семейная цена Premium+")
		}
		bob.expect(200, "POST", base+"/subscription/cancel", nil)
		bob.expect(200, "POST", base+"/subscription/resume", nil)
		anton.expect(204, "PATCH", base+"/members/"+bobID, map[string]any{"role": "member"})
		// Даже указанный плательщик теряет управление при понижении роли.
		bob.expect(403, "POST", base+"/subscription", purchase)
		bob.expect(403, "POST", base+"/subscription/cancel", nil)
		bob.expect(403, "POST", base+"/subscription/resume", nil)
		anton.expect(200, "POST", base+"/subscription/cancel", nil)
		anton.expect(200, "POST", base+"/subscription/resume", nil)
		if anton.expect(200, "GET", base+"/subscription", nil).Body["plan"].(map[string]any)["id"] != "premium_plus" {
			t.Fatal("подписка перестала быть общей")
		}
		eve.expect(404, "GET", base+"/subscription", nil)
		if anton.expect(200, "GET", "/api/families/"+familyID+"/subscription", nil).Body["plan"].(map[string]any)["id"] != "free" {
			t.Fatal("подписка затронула другую семью")
		}
	})

	step("наследование владельца: назначение админов, повторное назначение и стаж участника", func(t *testing.T) {
		eveID := str(eve.expect(200, "GET", "/api/me", nil).Body["id"])
		makeFamily := func() string {
			t.Helper()
			fid := str(anton.expect(201, "POST", "/api/families", map[string]any{"name": "Преемник"}).Body["id"])
			t.Cleanup(func() { db.Exec("DELETE FROM families WHERE id=?", fid) })
			for i, uid := range []string{bobID, eveID} {
				if err := db.Exec("INSERT INTO family_members(family_id,user_id,role,joined_at) VALUES (?,?,'member',?)", fid, uid, time.Now().Add(time.Duration(i-3)*24*time.Hour)).Error; err != nil {
					t.Fatal(err)
				}
				if err := db.Exec("INSERT INTO chat_members(chat_id,user_id) SELECT id,? FROM chats WHERE family_id=? AND kind='family'", uid, fid).Error; err != nil {
					t.Fatal(err)
				}
			}
			return "/api/families/" + fid
		}
		promote := func(base, uid, role string) {
			t.Helper()
			anton.expect(204, "PATCH", base+"/members/"+uid, map[string]any{"role": role})
		}
		// Eve joined later but was appointed administrator first.
		base := makeFamily()
		promote(base, eveID, "admin")
		promote(base, bobID, "admin")
		var before, after time.Time
		db.Raw("SELECT admin_assigned_at FROM family_members WHERE family_id=? AND user_id=?", strings.TrimPrefix(base, "/api/families/"), eveID).Scan(&before)
		promote(base, eveID, "admin")
		db.Raw("SELECT admin_assigned_at FROM family_members WHERE family_id=? AND user_id=?", strings.TrimPrefix(base, "/api/families/"), eveID).Scan(&after)
		if !before.Equal(after) {
			t.Fatal("повтор той же роли сбросил стаж администратора")
		}
		anton.expect(204, "POST", base+"/leave", nil)
		if eve.expect(200, "GET", base, nil).Body["role"] != "owner" {
			t.Fatal("выбран стаж вступления вместо назначения")
		}
		anton.expect(404, "GET", base, nil)
		eve.expect(200, "POST", base+"/subscription", map[string]any{"plan": "premium", "period": "month"})
		// Reappointment starts a new administrator tenure.
		base = makeFamily()
		promote(base, bobID, "admin")
		promote(base, eveID, "admin")
		promote(base, bobID, "member")
		promote(base, bobID, "admin")
		anton.expect(204, "POST", base+"/leave", nil)
		if eve.expect(200, "GET", base, nil).Body["role"] != "owner" {
			t.Fatal("повторное назначение сохранило прежний стаж")
		}
		// Without administrators choose the earliest joined member.
		base = makeFamily()
		anton.expect(204, "POST", base+"/leave", nil)
		if bob.expect(200, "GET", base, nil).Body["role"] != "owner" {
			t.Fatal("не выбран первый вступивший участник")
		}
		// Explicit transfer makes the former owner a newly appointed admin.
		base = makeFamily()
		promote(base, eveID, "admin")
		anton.expect(204, "POST", base+"/owner", map[string]any{"userId": bobID})
		bob.expect(204, "POST", base+"/leave", nil)
		if eve.expect(200, "GET", base, nil).Body["role"] != "owner" {
			t.Fatal("бывший владелец обошёл ранее назначенного администратора")
		}
		fid := str(anton.expect(201, "POST", "/api/families", map[string]any{"name": "Последний участник"}).Body["id"])
		anton.expect(204, "POST", "/api/families/"+fid+"/leave", nil)
		var count int64
		db.Table("families").Where("id=?", fid).Count(&count)
		if count != 0 {
			t.Fatal("пустая семья не удалена")
		}
	})

	step("дома и лимит тарифа", func(t *testing.T) {
		home := func(name string) map[string]any {
			return map[string]any{"name": name, "kind": "apartment", "rooms": 3, "peopleCount": 2}
		}
		homeA = str(anton.expect(201, "POST", "/api/families/"+familyID+"/homes", home("Квартира")).Body["id"])
		homeB = str(anton.expect(201, "POST", "/api/families/"+familyID+"/homes", home("Дача")).Body["id"])
		r := anton.expect(403, "POST", "/api/families/"+familyID+"/homes", home("Третий"))
		if !strings.Contains(r.Raw, "plan_limit") {
			t.Fatal(r.Raw)
		}
		anton.expect(200, "POST", "/api/families/"+familyID+"/subscription", map[string]any{"plan": "premium", "period": "month"})
		anton.expect(201, "POST", "/api/families/"+familyID+"/homes", home("Третий"))
		anton.expect(403, "POST", "/api/families/"+familyID+"/homes", home("Четвёртый"))

		anton.expect(204, "PUT", "/api/families/"+familyID+"/members/"+bobID+"/home", map[string]any{"homeId": homeA})
		h := anton.expect(200, "GET", "/api/families/"+familyID+"/homes/"+homeA, nil)
		if !strings.Contains(h.Raw, bobID) {
			t.Fatalf("Боб должен быть жильцом квартиры: %s", h.Raw)
		}
	})

	step("истечение семейной подписки блокирует лишние дома без удаления данных", func(t *testing.T) {
		fid := str(anton.expect(201, "POST", "/api/families", map[string]any{"name": "Лимит доступа"}).Body["id"])
		t.Cleanup(func() { db.Exec("DELETE FROM families WHERE id=?", fid) })
		if err := db.Exec("INSERT INTO family_members(family_id,user_id,role) VALUES (?,?,'member')", fid, bobID).Error; err != nil {
			t.Fatal(err)
		}
		base := "/api/families/" + fid
		anton.expect(200, "POST", base+"/subscription", map[string]any{"plan": "premium_plus", "period": "month"})
		var ids []string
		for i := 0; i < 4; i++ {
			hid := str(anton.expect(201, "POST", base+"/homes", map[string]any{"name": fmt.Sprintf("Дом %d", i), "kind": "house", "rooms": 2, "peopleCount": 1}).Body["id"])
			if err := db.Exec("UPDATE homes SET created_at=? WHERE id=?", time.Now().Add(time.Duration(i-5)*time.Hour), hid).Error; err != nil {
				t.Fatal(err)
			}
			ids = append(ids, hid)
		}
		path := base + "/homes/" + ids[3]
		taskID := str(anton.expect(201, "POST", path+"/tasks", map[string]any{"text": "Сохранённое дело"}).Body["id"])
		productID := str(anton.expect(201, "POST", path+"/products", map[string]any{"name": "Рис", "category": "other", "quantity": 1, "unit": "kg", "expiresOn": "2027-01-01"}).Body["id"])
		if err := db.Exec("UPDATE subscriptions SET renews_at=now()-interval '1 second' WHERE family_id=?", fid).Error; err != nil {
			t.Fatal(err)
		}
		for _, client := range []*client{anton, bob} {
			if client.expect(200, "GET", base+"/subscription", nil).Body["plan"].(map[string]any)["id"] != "free" {
				t.Fatal("тариф не истёк для всей семьи")
			}
			items := client.expect(200, "GET", base+"/homes", nil).Body["items"].([]any)
			if len(items) != 4 {
				t.Fatal("дома потеряны")
			}
			for i, item := range items {
				h := item.(map[string]any)
				if h["id"] != ids[i] || h["locked"] != (i >= 2) {
					t.Fatal("неверный порядок или блокировка домов")
				}
				if i < 2 {
					client.expect(200, "GET", base+"/homes/"+ids[i], nil)
				}
			}
			for _, endpoint := range []string{path, path + "/products"} {
				if !strings.Contains(client.expect(403, "GET", endpoint, nil).Raw, "home_plan_locked") {
					t.Fatal("нет ошибки тарифа")
				}
			}
			client.expect(403, "PUT", path, map[string]any{"name": "Изменение"})
			client.expect(403, "DELETE", path, nil)
			client.expect(403, "POST", path+"/tasks", map[string]any{"text": "Обход"})
			client.expect(403, "PATCH", path+"/tasks/"+taskID, map[string]any{"done": true})
			client.expect(403, "DELETE", path+"/products/"+productID, nil)
			client.expect(403, "POST", path+"/recipes/suggest", map[string]any{})
		}
		anton.expect(200, "POST", base+"/subscription", map[string]any{"plan": "premium", "period": "month"})
		bob.expect(200, "GET", base+"/homes/"+ids[2], nil)
		bob.expect(403, "GET", path, nil)
		anton.expect(200, "POST", base+"/subscription", map[string]any{"plan": "premium_plus", "period": "month"})
		if !strings.Contains(bob.expect(200, "GET", path, nil).Raw, taskID) {
			t.Fatal("дело не восстановилось")
		}
		if !strings.Contains(bob.expect(200, "GET", path+"/products", nil).Raw, productID) {
			t.Fatal("продукт не восстановился")
		}
	})

	step("SQL-инъекции сохраняются как обычный текст", func(t *testing.T) {
		evil := "'); DROP TABLE users;--"
		r := anton.expect(201, "POST", "/api/families/"+familyID+"/homes/"+homeA+"/tasks",
			map[string]any{"text": evil, "description": "1' OR '1'='1"})
		if str(r.Body["text"]) != evil {
			t.Fatalf("текст изменился: %s", r.Raw)
		}
		anton.expect(201, "POST", "/api/families/"+familyID+"/homes/"+homeA+"/products",
			map[string]any{"name": "x' OR 1=1--", "category": "dairy", "quantity": 1.5, "unit": "l", "expiresOn": "2026-12-01"})
		// Таблица users жива: вход работает.
		newClient(t, srv.URL).expect(200, "POST", "/api/auth/login", map[string]any{"email": email("bob"), "password": "correct horse1!"})
		// «Мусор» вместо UUID в адресе — 404, а не ошибка базы.
		anton.expect(404, "GET", "/api/families/"+familyID+"/homes/1%20OR%201=1", nil)
	})

	step("IDOR: чужая семья недоступна", func(t *testing.T) {
		eveFamily := str(eve.expect(201, "POST", "/api/families", map[string]any{"name": "Семья Евы"}).Body["id"])
		eve.expect(404, "GET", "/api/families/"+familyID, nil)
		eve.expect(404, "GET", "/api/families/"+familyID+"/homes", nil)
		eve.expect(404, "GET", "/api/families/"+familyID+"/homes/"+homeA+"/products", nil)
		// Подставляем id чужого дома в адрес своей семьи — тоже мимо.
		eve.expect(404, "GET", "/api/families/"+eveFamily+"/homes/"+homeA, nil)
		eve.expect(404, "GET", "/api/families/"+eveFamily+"/homes/"+homeA+"/products", nil)
		eve.expect(404, "POST", "/api/families/"+eveFamily+"/homes/"+homeA+"/tasks", map[string]any{"text": "взлом"})
		eve.expect(404, "DELETE", "/api/families/"+eveFamily+"/homes/"+homeB, nil)
		// Нельзя записать расход на чужой дом.
		eve.expect(404, "POST", "/api/families/"+eveFamily+"/transactions", map[string]any{
			"type": "expense", "category": "home", "amount": 100, "occurredOn": "2026-10-01", "homeId": homeA})
		// Нельзя позвать в событие человека из другой семьи.
		eveID := str(eve.expect(200, "GET", "/api/me", nil).Body["id"])
		anton.expect(422, "POST", "/api/families/"+familyID+"/events", map[string]any{
			"title": "Ужин", "startsAt": "2026-10-27T19:30:00+03:00", "memberIds": []string{eveID}})
		anton.expect(404, "POST", "/api/families/"+familyID+"/chats/direct", map[string]any{"userId": eveID})
	})

	step("бюджет: копейки, сводка, уведомление", func(t *testing.T) {
		month := time.Now().Format("2006-01")
		day := time.Now().Format(time.DateOnly)
		bob.expect(201, "POST", "/api/families/"+familyID+"/transactions", map[string]any{
			"type": "income", "category": "salary", "amount": 12000000, "occurredOn": day})
		bob.expect(201, "POST", "/api/families/"+familyID+"/transactions", map[string]any{
			"type": "expense", "category": "groceries", "amount": 550050, "occurredOn": day})
		bob.expect(422, "POST", "/api/families/"+familyID+"/transactions", map[string]any{
			"type": "expense", "category": "salary", "amount": 100, "occurredOn": day})
		s := anton.expect(200, "GET", "/api/families/"+familyID+"/budget/summary?month="+month, nil)
		if s.Body["balance"] != float64(12000000-550050) || s.Body["expense"] != float64(550050) {
			t.Fatalf("неверная сводка: %s", s.Raw)
		}
		n := anton.expect(200, "GET", "/api/notifications", nil)
		if !strings.Contains(n.Raw, "5 500,50") {
			t.Fatalf("нет уведомления о расходе: %s", n.Raw)
		}
	})

	step("календарь", func(t *testing.T) {
		e := anton.expect(201, "POST", "/api/families/"+familyID+"/events", map[string]any{
			"title": "Семейный ужин", "startsAt": "2026-10-27T19:30:00+03:00", "place": "apartment",
			"memberIds": []string{bobID}})
		if len(e.Body["memberIds"].([]any)) != 1 {
			t.Fatal(e.Raw)
		}
		l := bob.expect(200, "GET", "/api/families/"+familyID+"/events?from=2026-10-01&to=2026-11-01", nil)
		if !strings.Contains(l.Raw, "Семейный ужин") {
			t.Fatal(l.Raw)
		}
		bob.expect(400, "GET", "/api/families/"+familyID+"/events?from=1000-01-01&to=3000-01-01", nil)
	})

	step("calendar reminders and editing", func(t *testing.T) {
		base := "/api/families/" + familyID + "/events"
		now := time.Now().UTC().Truncate(time.Minute)
		start := now.Add(29 * time.Minute)
		input := map[string]any{"title": "Reminder test", "startsAt": start.Format(time.RFC3339), "memberIds": []string{bobID}, "reminderMinutes": 30, "recurrence": map[string]any{"frequency": "weekly", "interval": 2, "weekdays": []int{int(start.Weekday())}, "timeZone": "UTC"}}
		event := anton.expect(201, "POST", base, input)
		id := str(event.Body["id"])
		bob.expect(200, "GET", base+"/"+id, nil)
		anton.expect(204, "PATCH", "/api/families/"+familyID+"/members/"+bobID, map[string]any{"role": "member"})
		bob.expect(403, "PUT", base+"/"+id, input)
		bob.expect(403, "DELETE", base+"/"+id, nil)
		anton.expect(204, "PATCH", "/api/families/"+familyID+"/members/"+bobID, map[string]any{"role": "admin"})
		bob.expect(200, "PUT", base+"/"+id, input)
		svc := calendar.NewService(db, notifications.NewService(db))
		var before, after int64
		db.Table("notifications").Where("user_id=? AND title=?", bobID, "Напоминание: Reminder test").Count(&before)
		if err := svc.DeliverDue(ctx, now); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeliverDue(ctx, now); err != nil {
			t.Fatal(err)
		}
		db.Table("notifications").Where("user_id=? AND title=?", bobID, "Напоминание: Reminder test").Count(&after)
		if after-before != 1 {
			t.Fatalf("reminder count %d", after-before)
		}
		var deliveries int64
		db.Table("event_reminder_deliveries").Where("event_id=?", id).Count(&deliveries)
		if deliveries != 1 {
			t.Fatal("delivery not persisted")
		}
		input["title"] = "Edited event"
		anton.expect(200, "PUT", base+"/"+id, input)
		next := start.AddDate(0, 0, 14)
		period := bob.expect(200, "GET", base+"?from="+next.Format("2006-01-02")+"&to="+next.AddDate(0, 0, 1).Format("2006-01-02"), nil)
		if !strings.Contains(period.Raw, "Edited event") {
			t.Fatal("recurrence missing")
		}
		input["memberIds"] = []string{uuid.NewString()}
		anton.expect(422, "PUT", base+"/"+id, input)
		anton.expect(204, "DELETE", base+"/"+id, nil)
		bob.expect(404, "GET", base+"/"+id, nil)
	})

	step("чаты: XSS хранится текстом, чужой чат недоступен", func(t *testing.T) {
		chats := anton.expect(200, "GET", "/api/families/"+familyID+"/chats", nil)
		familyChat := str(chats.Body["items"].([]any)[0].(map[string]any)["id"])

		xss := "<script>alert(1)</script>"
		anton.expect(201, "POST", "/api/families/"+familyID+"/chats/"+familyChat+"/messages", map[string]any{"text": xss})
		m := bob.expect(200, "GET", "/api/families/"+familyID+"/chats/"+familyChat+"/messages", nil)
		escaped := "\\" + "u003cscript" + "\\" + "u003e" // так в JSON выглядит экранированный <script>
		if strings.Contains(m.Raw, "<script>") || !strings.Contains(m.Raw, escaped) {
			t.Fatalf("HTML в JSON должен экранироваться: %s", m.Raw)
		}
		list := bob.expect(200, "GET", "/api/families/"+familyID+"/chats", nil)
		if list.Body["items"].([]any)[0].(map[string]any)["unread"] != float64(1) {
			t.Fatalf("у Боба должно быть 1 непрочитанное: %s", list.Raw)
		}
		eveFamily := str(eve.expect(200, "GET", "/api/families", nil).Body["items"].([]any)[0].(map[string]any)["id"])
		eve.expect(404, "GET", "/api/families/"+eveFamily+"/chats/"+familyChat+"/messages", nil)

		direct := str(anton.expect(200, "POST", "/api/families/"+familyID+"/chats/direct", map[string]any{"userId": bobID}).Body["chatId"])
		again := str(bob.expect(200, "POST", "/api/families/"+familyID+"/chats/direct", map[string]any{"userId": str(anton.expect(200, "GET", "/api/me", nil).Body["id"])}).Body["chatId"])
		if direct != again {
			t.Fatal("у пары должен быть один личный чат")
		}
	})

	step("сообщения в базе зашифрованы; подмена, старые открытые и смена ключа", func(t *testing.T) {
		chatsList := anton.expect(200, "GET", "/api/families/"+familyID+"/chats", nil)
		familyChat := str(chatsList.Body["items"].([]any)[0].(map[string]any)["id"])
		chatUUID := uuid.MustParse(familyChat)
		messagesURL := "/api/families/" + familyID + "/chats/" + familyChat + "/messages"
		secret := "Пароль от wifi: tortilla-" + run
		created := map[uuid.UUID]bool{} // что создали в этом шаге: убираем в конце, чтобы не мешать следующим
		defer func() {
			for id := range created {
				db.Delete(&models.Message{}, "id = ?", id)
			}
		}()

		sent := anton.expect(201, "POST", messagesURL, map[string]any{"text": secret})
		sentID := uuid.MustParse(str(sent.Body["id"]))
		created[sentID] = true
		if str(sent.Body["text"]) != secret {
			t.Fatalf("автору возвращается открытый текст: %s", sent.Raw)
		}

		// 1. В базе открытого текста нет, есть запись «enc:v1:1:…».
		var row models.Message
		if err := db.First(&row, "id = ?", sentID).Error; err != nil {
			t.Fatal(err)
		}
		if strings.Contains(row.Text, "tortilla") || !strings.HasPrefix(row.Text, "enc:v1:1:") {
			t.Fatalf("в базе должен лежать шифртекст, а там: %.60q", row.Text)
		}
		// Длинное сообщение (2000 символов, по 2 байта каждый) тоже помещается в колонку после шифрования.
		long := strings.Repeat("ж", 2000)
		longMsg := anton.expect(201, "POST", messagesURL, map[string]any{"text": long})
		created[uuid.MustParse(str(longMsg.Body["id"]))] = true

		// 2. Через API текст читается у других участников, в том числе в списке чатов.
		if m := bob.expect(200, "GET", messagesURL, nil); !strings.Contains(m.Raw, secret) || !strings.Contains(m.Raw, long) {
			t.Fatalf("Боб должен читать расшифрованный текст: %.200s", m.Raw)
		}

		// 3. Шифртекст привязан к своему сообщению: перенос в другое не расшифровывается.
		var other models.Message
		if err := db.Where("chat_id = ? AND id <> ? AND deleted_at IS NULL AND text <> ''", chatUUID, sentID).First(&other).Error; err != nil {
			t.Fatal(err)
		}
		db.Model(&models.Message{}).Where("id = ?", other.ID).Update("text", row.Text)
		swapped := bob.expect(200, "GET", messagesURL, nil)
		db.Model(&models.Message{}).Where("id = ?", other.ID).Update("text", other.Text) // возвращаем как было
		if !strings.Contains(swapped.Raw, "не удалось расшифровать") {
			t.Fatalf("перенесённый шифртекст не должен расшифровываться: %.200s", swapped.Raw)
		}

		// 4. Старое открытое сообщение (появилось до включения шифрования) читается и при запуске шифруется.
		legacy := models.Message{ID: uuid.New(), ChatID: chatUUID, UserID: ptr(uuid.MustParse(str(anton.expect(200, "GET", "/api/me", nil).Body["id"]))), Text: "старое открытое сообщение"}
		if err := db.Create(&legacy).Error; err != nil {
			t.Fatal(err)
		}
		created[legacy.ID] = true
		if m := bob.expect(200, "GET", messagesURL, nil); !strings.Contains(m.Raw, legacy.Text) {
			t.Fatalf("старое открытое сообщение должно читаться до миграции: %.200s", m.Raw)
		}
		cipher1, _ := fieldcrypt.New([]fieldcrypt.Key{key1})
		done, failed, err := chats.Reencrypt(ctx, db, cipher1, log)
		if err != nil || failed != 0 || done < 1 {
			t.Fatalf("Reencrypt: переведено %d, не удалось %d, err %v", done, failed, err)
		}
		db.First(&row, "id = ?", legacy.ID)
		if strings.Contains(row.Text, "старое") || !strings.HasPrefix(row.Text, "enc:v1:1:") {
			t.Fatalf("старое сообщение должно быть зашифровано: %.60q", row.Text)
		}
		if m := bob.expect(200, "GET", messagesURL, nil); !strings.Contains(m.Raw, legacy.Text) {
			t.Fatal("после шифрования старое сообщение должно читаться")
		}

		// 5. Смена ключа: активным становится ключ 2, все записи перешифровываются, ключ 1 остаётся для чтения.
		cipher21, _ := fieldcrypt.New([]fieldcrypt.Key{key2, key1})
		if _, failed, err := chats.Reencrypt(ctx, db, cipher21, log); err != nil || failed != 0 {
			t.Fatalf("смена ключа: не удалось %d, err %v", failed, err)
		}
		db.First(&row, "id = ?", sentID)
		if !strings.HasPrefix(row.Text, "enc:v1:2:") {
			t.Fatalf("после смены ключа запись должна идти ключом 2: %.30q", row.Text)
		}
		if plain, err := cipher21.Decrypt(row.Text, "message|"+familyChat+"|"+sentID.String()); err != nil || plain != secret {
			t.Fatalf("новым ключом сообщение должно читаться: %q, %v", plain, err)
		}
		// Возвращаем ключ 1 активным: сервер этого теста работает с ним, остальные шаги не должны страдать.
		cipher12, _ := fieldcrypt.New([]fieldcrypt.Key{key1, key2})
		if _, failed, err := chats.Reencrypt(ctx, db, cipher12, log); err != nil || failed != 0 {
			t.Fatalf("возврат ключа: не удалось %d, err %v", failed, err)
		}
		if m := bob.expect(200, "GET", messagesURL, nil); !strings.Contains(m.Raw, secret) {
			t.Fatal("после возврата ключа сообщения должны читаться сервером")
		}
	})

	step("WebSocket: мгновенная доставка, чужие не слышат, билет одноразовый", func(t *testing.T) {
		wsBase := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/chats/ws?ticket="
		dial := func(c *client, originHeader string) (*websocket.Conn, string, int) {
			ticket := str(c.expect(200, "POST", "/api/chats/ws-ticket", nil).Body["ticket"])
			header := http.Header{}
			if originHeader != "" {
				header.Set("Origin", originHeader)
			}
			conn, resp, err := websocket.DefaultDialer.Dial(wsBase+ticket, header)
			status := 0
			if resp != nil {
				status = resp.StatusCode
			}
			if err != nil {
				return nil, ticket, status
			}
			return conn, ticket, status
		}
		readEvent := func(conn *websocket.Conn, wantType string) map[string]any {
			t.Helper()
			conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			for {
				var ev map[string]any
				if err := conn.ReadJSON(&ev); err != nil {
					t.Fatalf("не дождались события %s: %v", wantType, err)
				}
				if ev["type"] == wantType {
					return ev
				}
			}
		}

		bobConn, used, _ := dial(bob, origin)
		if bobConn == nil {
			t.Fatal("Боб не подключился")
		}
		defer bobConn.Close()
		eveConn, _, _ := dial(eve, origin)
		defer eveConn.Close()

		// Повторно использовать билет нельзя.
		if _, resp, err := websocket.DefaultDialer.Dial(wsBase+used, nil); err == nil || resp.StatusCode != 401 {
			t.Fatal("билет сработал второй раз")
		}
		// Подключение со страницы чужого сайта отклоняется (CSWSH).
		if conn, _, status := dial(bob, "https://evil.example"); conn != nil || status != 403 {
			t.Fatalf("чужой Origin пропущен: %d", status)
		}

		chats := anton.expect(200, "GET", "/api/families/"+familyID+"/chats", nil)
		familyChat := str(chats.Body["items"].([]any)[0].(map[string]any)["id"])

		bobConn.WriteJSON(map[string]any{"type": "typing", "familyId": familyID, "chatId": familyChat, "typing": true})
		typing := readEvent(bobConn, "typing")
		if ids, ok := typing["userIds"].([]any); !ok || len(ids) != 1 {
			t.Fatalf("missing typing participant: %v", typing)
		}
		eveConn.WriteJSON(map[string]any{"type": "typing", "familyId": familyID, "chatId": familyChat, "typing": true})
		if denied := readEvent(eveConn, "error"); denied["code"] != "not_found" {
			t.Fatalf("foreign chat typing allowed: %v", denied)
		}
		bobConn.WriteJSON(map[string]any{"type": "typing", "familyId": familyID, "chatId": familyChat, "typing": false})
		if stopped := readEvent(bobConn, "typing"); len(stopped["userIds"].([]any)) != 0 {
			t.Fatalf("typing not cleared: %v", stopped)
		}
		// Сообщение через REST приходит Бобу по WebSocket.
		anton.expect(201, "POST", "/api/families/"+familyID+"/chats/"+familyChat+"/messages", map[string]any{"text": "Ужин в 19:00"})
		ev := readEvent(bobConn, "message")
		if ev["message"].(map[string]any)["text"] != "Ужин в 19:00" || ev["chatId"] != familyChat {
			t.Fatalf("неверное событие: %v", ev)
		}

		// Боб отправляет через WebSocket и получает своё сообщение с clientId обратно.
		bobConn.WriteJSON(map[string]any{"type": "send", "familyId": familyID, "chatId": familyChat, "text": "Буду!", "clientId": "tmp-1"})
		ev = readEvent(bobConn, "message")
		if ev["clientId"] != "tmp-1" || ev["message"].(map[string]any)["text"] != "Буду!" {
			t.Fatalf("эхо своего сообщения: %v", ev)
		}
		history := anton.expect(200, "GET", "/api/families/"+familyID+"/chats/"+familyChat+"/messages", nil)
		if !strings.Contains(history.Raw, "Буду!") {
			t.Fatal("сообщение из WebSocket не сохранилось")
		}

		// Ева не в этой семье: ни подслушать, ни написать в чужой чат.
		eveConn.WriteJSON(map[string]any{"type": "send", "familyId": familyID, "chatId": familyChat, "text": "взлом", "clientId": "x"})
		if e := readEvent(eveConn, "error"); e["code"] != "not_found" {
			t.Fatalf("Ева смогла писать в чужой чат: %v", e)
		}
		eveConn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		var leaked map[string]any
		if err := eveConn.ReadJSON(&leaked); err == nil {
			t.Fatalf("Ева получила чужое событие: %v", leaked)
		}

		// Мусор вместо JSON и неизвестные команды не роняют соединение.
		bobConn.WriteJSON(map[string]any{"type": "drop_tables", "familyId": familyID, "chatId": familyChat})
		if e := readEvent(bobConn, "error"); e["code"] != "unknown_type" {
			t.Fatalf("неизвестная команда: %v", e)
		}

		// «Прочитано»: Боб читает — Антон (по WebSocket) узнаёт об этом.
		antonConn, _, _ := dial(anton, origin)
		defer antonConn.Close()
		bobConn.WriteJSON(map[string]any{"type": "read", "familyId": familyID, "chatId": familyChat, "messageIds": []any{history.Body["items"].([]any)[0].(map[string]any)["id"]}})
		if r := readEvent(antonConn, "read"); r["chatId"] != familyChat {
			t.Fatalf("событие прочтения: %v", r)
		}
	})

	step("просмотры: все получатели, только видимые сообщения и сохранение статуса", func(t *testing.T) {
		fid := str(anton.expect(201, "POST", "/api/families", map[string]any{"name": "Проверка просмотров"}).Body["id"])
		defer db.Exec("DELETE FROM families WHERE id = ?", fid)
		code := str(anton.expect(200, "POST", "/api/families/"+fid+"/invite", nil).Body["code"])
		bob.expect(200, "POST", "/api/families/join", map[string]any{"code": code})
		chat := str(anton.expect(200, "GET", "/api/families/"+fid+"/chats", nil).Body["items"].([]any)[0].(map[string]any)["id"])
		base := "/api/families/" + fid + "/chats/" + chat
		first := str(anton.expect(201, "POST", base+"/messages", map[string]any{"text": "Вне экрана"}).Body["id"])
		second := str(anton.expect(201, "POST", base+"/messages", map[string]any{"text": "На экране"}).Body["id"])
		body := map[string]any{"messageIds": []string{second}}
		eve.expect(404, "POST", base+"/read", body)
		eve.expect(200, "POST", "/api/families/join", map[string]any{"code": code})
		bob.expect(400, "POST", base+"/read", map[string]any{"messageIds": []string{}})
		one := bob.expect(200, "POST", base+"/read", body)
		if len(one.Body["allReadIds"].([]any)) != 0 {
			t.Fatal("одного читателя недостаточно")
		}
		all := eve.expect(200, "POST", base+"/read", body)
		if !strings.Contains(all.Raw, second) {
			t.Fatal("последний читатель не выставил прочитано")
		}
		bob.expect(200, "POST", base+"/read", body)
		var count int64
		db.Raw("SELECT count(*) FROM message_views WHERE message_id = ?", second).Scan(&count)
		if count != 2 {
			t.Fatal("повторный просмотр создал лишнюю отметку")
		}
		// Отправка ответа не означает, что человек видел предыдущие сообщения.
		bob.expect(201, "POST", base+"/rich", map[string]any{"text": "Ответ без просмотра первого"})
		history := anton.expect(200, "GET", base+"/messages", nil).Body["items"].([]any)
		for _, item := range history {
			m := item.(map[string]any)
			if m["id"] == first && m["readByAll"] != false {
				t.Fatal("пропущенное сообщение стало прочитанным")
			}
			if m["id"] == second && m["readByAll"] != true {
				t.Fatal("статус не сохранился в истории")
			}
		}
	})

	step("избранное, ответы, пересылка и защита медиа", func(t *testing.T) {
		dish := map[string]any{"title": "Тестовый рис", "servings": 2, "minutes": 20, "ingredients": []map[string]any{{"name": "Рис", "amount": "100 г", "inFridge": true}}, "steps": []string{"Сварить рис"}, "missingCount": 0}
		saved := anton.expect(200, "POST", "/api/me/recipes", dish)
		bobFavorites := bob.expect(200, "GET", "/api/me/recipes", nil)
		if len(bobFavorites.Body["items"].([]any)) != 0 {
			t.Fatal("чужое избранное раскрыто")
		}
		id := str(saved.Body["id"])
		bob.expect(204, "DELETE", "/api/me/recipes/"+id, nil)
		if !strings.Contains(anton.expect(200, "GET", "/api/me/recipes", nil).Raw, id) {
			t.Fatal("чужой пользователь удалил рецепт")
		}
		items := anton.expect(200, "GET", "/api/families/"+familyID+"/chats", nil).Body["items"].([]any)
		chat := str(items[0].(map[string]any)["id"])
		base := "/api/families/" + familyID + "/chats/" + chat
		sent := anton.expect(201, "POST", base+"/rich", map[string]any{"recipe": dish})
		reply := bob.expect(201, "POST", base+"/rich", map[string]any{"text": "Ответ", "replyId": sent.Body["id"]})
		if !strings.Contains(reply.Raw, "Тестовый рис") {
			t.Fatal("нет цитаты")
		}
		media := anton.upload(base+"/media", "file", "test.png", pngFile(t), "POST")
		if media.Status != 201 {
			t.Fatal(media.Raw)
		}
		asset := str(media.Body["details"].(map[string]any)["media"].(map[string]any)["id"])
		bob.expect(200, "GET", base+"/media/"+asset, nil)
		eve.expect(404, "GET", base+"/media/"+asset, nil)
		direct := str(anton.expect(200, "POST", "/api/families/"+familyID+"/chats/direct", map[string]any{"userId": bobID}).Body["chatId"])
		target := "/api/families/" + familyID + "/chats/" + direct
		forwarded := anton.expect(201, "POST", target+"/rich", map[string]any{"sourceChatId": chat, "forwardId": media.Body["id"]})
		forwardedAsset := str(forwarded.Body["details"].(map[string]any)["media"].(map[string]any)["id"])
		bob.expect(200, "GET", target+"/media/"+forwardedAsset, nil)
		bob.expect(404, "GET", target+"/media/"+asset, nil)
		// Stored content is encrypted, while authorized HTTP responses remain unchanged.
		var stored models.Message
		stored = models.Message{}
		if err := db.First(&stored, "id=?", sent.Body["id"]).Error; err != nil {
			t.Fatal(err)
		}
		if strings.Contains(stored.Details, "Тестовый рис") || !strings.Contains(stored.Details, "enc:v1:1:") {
			t.Fatal("recipe details stored openly")
		}
		stored = models.Message{}
		if err := db.First(&stored, "id=?", reply.Body["id"]).Error; err != nil {
			t.Fatal(err)
		}
		if strings.Contains(stored.Details, "Тестовый рис") {
			t.Fatal("reply quote stored openly")
		}
		var attachment struct {
			Data       []byte
			Name, Mime string
		}
		if err := db.Table("chat_media").Where("id=?", asset).Take(&attachment).Error; err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(attachment.Data, pngFile(t)) || attachment.Name == "test.png" || attachment.Mime == "image/png" {
			t.Fatal("media stored openly")
		}
		if got := bob.expect(200, "GET", base+"/media/"+asset, nil); got.Raw != string(pngFile(t)) || got.Header.Get("Content-Type") != "image/png" {
			t.Fatal("media download changed")
		}
		// Rotation and removal of the old key must preserve media and JSON details.
		cipher21, _ := fieldcrypt.New([]fieldcrypt.Key{key2, key1})
		if _, failed, err := chats.Reencrypt(ctx, db, cipher21, log); err != nil || failed != 0 {
			t.Fatalf("rich rotation: %v", err)
		}
		cipher2, _ := fieldcrypt.New([]fieldcrypt.Key{key2})
		if err := db.Table("chat_media").Where("id=?", asset).Take(&attachment).Error; err != nil {
			t.Fatal(err)
		}
		mediaBinding := "media|" + chat + "|" + str(media.Body["id"]) + "|" + asset
		if plain, err := cipher2.DecryptBytes(attachment.Data, mediaBinding+"|data"); err != nil || !bytes.Equal(plain, pngFile(t)) {
			t.Fatal("rotated attachment requires old key")
		}
		if name, err := cipher2.Decrypt(attachment.Name, mediaBinding+"|name"); err != nil || name != "test.png" {
			t.Fatal("rotated filename requires old key")
		}
		stored = models.Message{}
		if err := db.First(&stored, "id=?", sent.Body["id"]).Error; err != nil {
			t.Fatal(err)
		}
		var detailEnvelope string
		if err := json.Unmarshal([]byte(stored.Details), &detailEnvelope); err != nil {
			t.Fatal(err)
		}
		if plain, err := cipher2.Decrypt(detailEnvelope, "message|"+chat+"|"+str(sent.Body["id"])+"|details"); err != nil || !strings.Contains(plain, "Тестовый рис") {
			t.Fatal("rotated recipe unreadable")
		}
		cipher12, _ := fieldcrypt.New([]fieldcrypt.Key{key1, key2})
		if _, failed, err := chats.Reencrypt(ctx, db, cipher12, log); err != nil || failed != 0 {
			t.Fatalf("restore key: %v", err)
		}
		// Simulate historical plaintext records, then migrate them with the same key.
		plainDetails, _ := json.Marshal(map[string]any{"recipe": dish})
		db.Model(&models.Message{}).Where("id=?", sent.Body["id"]).Update("details", string(plainDetails))
		db.Table("chat_media").Where("id=?", asset).Updates(map[string]any{"data": pngFile(t), "name": "test.png", "mime": "image/png"})
		cipher1, _ := fieldcrypt.New([]fieldcrypt.Key{key1})
		if _, failed, err := chats.Reencrypt(ctx, db, cipher1, log); err != nil || failed != 0 {
			t.Fatalf("legacy rich migration: %v", err)
		}
		if !strings.Contains(bob.expect(200, "GET", base+"/messages", nil).Raw, "Тестовый рис") {
			t.Fatal("legacy recipe lost")
		}
		if got := bob.expect(200, "GET", base+"/media/"+asset, nil); got.Raw != string(pngFile(t)) {
			t.Fatal("legacy media lost")
		}
		// Corrupt ciphertext must never be served as a file.
		db.Table("chat_media").Where("id=?", asset).Take(&attachment)
		corrupt := append([]byte(nil), attachment.Data...)
		corrupt[len(corrupt)-1] ^= 1
		db.Table("chat_media").Where("id=?", asset).Update("data", corrupt)
		bob.expect(500, "GET", base+"/media/"+asset, nil)
		db.Table("chat_media").Where("id=?", asset).Update("data", attachment.Data)
		bob.expect(404, "DELETE", base+"/messages/"+str(media.Body["id"]), nil)
		var remainingMedia int64
		if err := db.Table("chat_media").Where("id = ?", asset).Count(&remainingMedia).Error; err != nil || remainingMedia != 1 {
			t.Fatalf("another user's attachment changed: count=%d err=%v", remainingMedia, err)
		}
		bob.expect(400, "DELETE", base+"/messages/"+str(media.Body["id"])+"?scope=invalid", nil)
		bob.expect(404, "DELETE", base+"/messages/"+str(media.Body["id"])+"?scope=me", nil)
		var hiddenByOther int64
		if err := db.Table("hidden_chat_messages").Where("message_id = ?", media.Body["id"]).Count(&hiddenByOther).Error; err != nil || hiddenByOther != 0 {
			t.Fatalf("another user's message was hidden: count=%d err=%v", hiddenByOther, err)
		}
		foundForBob := false
		for _, item := range bob.expect(200, "GET", base+"/messages", nil).Body["items"].([]any) {
			if str(item.(map[string]any)["id"]) == str(media.Body["id"]) {
				foundForBob = true
			}
		}
		if !foundForBob {
			t.Fatal("another user's message disappeared after rejected deletion")
		}
		anton.expect(204, "DELETE", base+"/messages/"+str(media.Body["id"])+"?scope=me", nil)
		anton.expect(204, "DELETE", base+"/messages/"+str(media.Body["id"])+"?scope=me", nil)
		for _, item := range anton.expect(200, "GET", base+"/messages", nil).Body["items"].([]any) {
			if str(item.(map[string]any)["id"]) == str(media.Body["id"]) {
				t.Fatal("hidden message returned to the hiding account")
			}
		}
		var sharedMediaCount int64
		if err := db.Table("chat_media").Where("id = ?", asset).Count(&sharedMediaCount).Error; err != nil || sharedMediaCount != 1 {
			t.Fatalf("personal deletion removed shared attachment: %d %v", sharedMediaCount, err)
		}
		anton.expect(200, "GET", base+"/media/"+asset, nil)
		anton.expect(204, "DELETE", base+"/messages/"+str(media.Body["id"]), nil)
		if err := db.Table("chat_media").Where("message_id = ?", media.Body["id"]).Count(&remainingMedia).Error; err != nil || remainingMedia != 0 {
			t.Fatalf("deleted attachment still stored: count=%d err=%v", remainingMedia, err)
		}
		bob.expect(404, "GET", base+"/media/"+asset, nil)
		bob.expect(200, "GET", target+"/media/"+forwardedAsset, nil)
		// Albums are one message; every file and the common caption travel together.
		album := anton.uploadAlbum(base+"/media", [][]byte{pngFile(t), pngFile(t)}, map[string]string{"text": "Фото с прогулки", "replyId": str(sent.Body["id"])})
		if album.Status != 201 || album.Body["text"] != "Фото с прогулки" {
			t.Fatalf("album upload: %d %s", album.Status, album.Raw)
		}
		albumDetails := album.Body["details"].(map[string]any)
		albumItems := albumDetails["mediaItems"].([]any)
		if len(albumItems) != 2 || albumDetails["caption"] != "Фото с прогулки" || str(albumDetails["reply"].(map[string]any)["id"]) != str(sent.Body["id"]) {
			t.Fatalf("album metadata lost: %v", albumDetails)
		}
		var albumRows []struct{ Data []byte }
		if err := db.Table("chat_media").Where("message_id = ?", album.Body["id"]).Find(&albumRows).Error; err != nil || len(albumRows) != 2 || bytes.Equal(albumRows[0].Data, pngFile(t)) {
			t.Fatalf("album files not stored encrypted: %v", err)
		}
		for _, item := range albumItems {
			assetID := str(item.(map[string]any)["id"])
			if got := bob.expect(200, "GET", base+"/media/"+assetID, nil); got.Raw != string(pngFile(t)) {
				t.Fatal("album photo changed")
			}
		}
		albumForward := bob.expect(201, "POST", target+"/rich", map[string]any{"sourceChatId": chat, "forwardId": album.Body["id"]})
		forwardDetails := albumForward.Body["details"].(map[string]any)
		forwardItems := forwardDetails["mediaItems"].([]any)
		if len(forwardItems) != 2 || forwardDetails["caption"] != "Фото с прогулки" || forwardDetails["reply"] != nil {
			t.Fatalf("forwarded album metadata: %v", forwardDetails)
		}
		anton.expect(204, "DELETE", base+"/messages/"+str(album.Body["id"]), nil)
		for i, item := range albumItems {
			assetID := str(item.(map[string]any)["id"])
			bob.expect(404, "GET", base+"/media/"+assetID, nil)
			forwardID := str(forwardItems[i].(map[string]any)["id"])
			if forwardID == assetID {
				t.Fatal("forwarded album reuses original attachment")
			}
			if got := bob.expect(200, "GET", target+"/media/"+forwardID, nil); got.Raw != string(pngFile(t)) {
				t.Fatal("forwarded album file lost")
			}
		}
		partial := anton.uploadAlbum(base+"/media", [][]byte{pngFile(t), pngFile(t), pngFile(t)}, map[string]string{"text": "Выбор вложений"})
		if partial.Status != 201 {
			t.Fatalf("partial album: %d %s", partial.Status, partial.Raw)
		}
		partialID := str(partial.Body["id"])
		parts := partial.Body["details"].(map[string]any)["mediaItems"].([]any)
		first, second, third := str(parts[0].(map[string]any)["id"]), str(parts[1].(map[string]any)["id"]), str(parts[2].(map[string]any)["id"])
		bob.expect(404, "DELETE", base+"/messages/"+partialID+"?scope=all&mediaIds="+first, nil)
		bob.expect(404, "DELETE", base+"/messages/"+partialID+"?scope=me&mediaIds="+first, nil)
		anton.expect(400, "DELETE", base+"/messages/"+partialID+"?scope=all&mediaIds="+first+","+first, nil)
		anton.expect(404, "DELETE", base+"/messages/"+partialID+"?scope=all&mediaIds="+uuid.NewString(), nil)
		bob.expect(404, "POST", target+"/rich", map[string]any{"sourceChatId": chat, "forwardId": partialID, "mediaIds": []string{asset}})
		singleForward := bob.expect(201, "POST", target+"/rich", map[string]any{"sourceChatId": chat, "forwardId": partialID, "mediaIds": []string{third}})
		one := singleForward.Body["details"].(map[string]any)
		if one["mediaItems"] != nil || one["media"] == nil || one["caption"] != "Выбор вложений" {
			t.Fatalf("subset forward included wrong media: %v", one)
		}
		copiedID := str(one["media"].(map[string]any)["id"])
		if copiedID == third {
			t.Fatal("subset forward did not copy attachment")
		}
		changed := anton.expect(200, "DELETE", base+"/messages/"+partialID+"?scope=all&mediaIds="+first, nil)
		if len(changed.Body["details"].(map[string]any)["mediaItems"].([]any)) != 2 {
			t.Fatal("partial delete removed the entire album")
		}
		bob.expect(404, "GET", base+"/media/"+first, nil)
		hiddenPart := anton.expect(200, "DELETE", base+"/messages/"+partialID+"?scope=me&mediaIds="+second, nil)
		if str(hiddenPart.Body["details"].(map[string]any)["media"].(map[string]any)["id"]) != third {
			t.Fatal("personal hide removed wrong attachment")
		}
		bob.expect(200, "GET", base+"/media/"+second, nil)
		checkAlbum := func(c *client, expected int) {
			found := false
			for _, entry := range c.expect(200, "GET", base+"/messages", nil).Body["items"].([]any) {
				row := entry.(map[string]any)
				if str(row["id"]) != partialID {
					continue
				}
				found = true
				d := row["details"].(map[string]any)
				count := 0
				if d["media"] != nil {
					count = 1
				}
				if d["mediaItems"] != nil {
					count = len(d["mediaItems"].([]any))
				}
				if count != expected {
					t.Fatalf("visible album count=%d want=%d", count, expected)
				}
			}
			if !found {
				t.Fatal("remaining album disappeared")
			}
		}
		checkAlbum(anton, 1)
		checkAlbum(bob, 2)
		anton.expect(404, "POST", target+"/rich", map[string]any{"sourceChatId": chat, "forwardId": partialID, "mediaIds": []string{second}})
		anton.expect(200, "DELETE", base+"/messages/"+partialID+"?scope=all&mediaIds="+third, nil)
		checkAlbum(bob, 1)
		anton.expect(200, "DELETE", base+"/messages/"+partialID+"?scope=all&mediaIds="+second, nil)
		if got := bob.expect(200, "GET", target+"/media/"+copiedID, nil); got.Raw != string(pngFile(t)) {
			t.Fatal("source deletion changed forwarded copy")
		}
		var messagesBefore, messagesAfter, filesBefore, filesAfter int64
		db.Model(&models.Message{}).Where("chat_id = ?", chat).Count(&messagesBefore)
		db.Table("chat_media").Where("chat_id = ?", chat).Count(&filesBefore)
		invalidAlbum := anton.uploadAlbum(base+"/media", [][]byte{pngFile(t), []byte("<script>bad</script>")}, nil)
		if invalidAlbum.Status != 400 {
			t.Fatalf("invalid album accepted: %d", invalidAlbum.Status)
		}
		db.Model(&models.Message{}).Where("chat_id = ?", chat).Count(&messagesAfter)
		db.Table("chat_media").Where("chat_id = ?", chat).Count(&filesAfter)
		if messagesBefore != messagesAfter || filesBefore != filesAfter {
			t.Fatal("invalid album was partially saved")
		}
		tooMany := make([][]byte, 11)
		for i := range tooMany {
			tooMany[i] = pngFile(t)
		}
		if got := anton.uploadAlbum(base+"/media", tooMany, nil); got.Status != 400 {
			t.Fatalf("album limit bypassed: %d", got.Status)
		}
		singleCaption := anton.uploadAlbum(base+"/media", [][]byte{pngFile(t)}, map[string]string{"text": "Одно фото с подписью"})
		if singleCaption.Status != 201 || singleCaption.Body["details"].(map[string]any)["caption"] != "Одно фото с подписью" || singleCaption.Body["details"].(map[string]any)["media"] == nil {
			t.Fatalf("single photo caption: %s", singleCaption.Raw)
		}
		bad := anton.upload(base+"/media", "file", "fake.png", []byte("<script>bad</script>"), "POST")
		if bad.Status != 400 {
			t.Fatal("опасный файл принят")
		}
		voiceData := append([]byte("OggS\x00"), make([]byte, 64)...)
		voice := anton.upload(base+"/media", "file", "voice.ogg", voiceData, "POST", "kind=voice", "duration=2")
		if voice.Status != 201 {
			t.Fatalf("voice upload failed: %d %s", voice.Status, voice.Raw)
		}
		voiceInfo := voice.Body["details"].(map[string]any)["media"].(map[string]any)
		if voiceInfo["kind"] != "voice" || voiceInfo["duration"] != float64(2) {
			t.Fatalf("voice metadata lost: %v", voiceInfo)
		}
		if got := bob.expect(200, "GET", base+"/media/"+str(voiceInfo["id"]), nil); got.Raw != string(voiceData) {
			t.Fatal("voice bytes changed")
		}
		tooLong := anton.upload(base+"/media", "file", "round.webm", voiceData, "POST", "kind=round", "duration=61")
		if tooLong.Status != 400 {
			t.Fatal("oversized video-note duration accepted")
		}
		anton.expect(204, "DELETE", "/api/me/recipes/"+id, nil)
	})

	step("аватар", func(t *testing.T) {
		r := anton.upload("/api/me/avatar", "avatar", "me.png", pngFile(t))
		if r.Status != 200 {
			t.Fatalf("загрузка: %d %s", r.Status, r.Raw)
		}
		url := str(r.Body["avatarUrl"])
		img := anton.expect(200, "GET", strings.TrimPrefix(url, ""), nil)
		if img.Header.Get("Content-Type") != "image/jpeg" || img.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("заголовки картинки: %v", img.Header)
		}
		bad := anton.upload("/api/me/avatar", "avatar", "evil.png", []byte("<html><script>alert(1)</script>"))
		if bad.Status != 400 {
			t.Fatalf("HTML под видом картинки должен отклоняться: %d", bad.Status)
		}
		anton.expect(404, "GET", "/api/uploads/avatars/..%2F..%2Fgo.mod", nil)
	})

	step("предпочтения в еде сохраняются без повторного чекбокса", func(t *testing.T) {
		anton.expect(200, "PUT", "/api/me/food", map[string]any{"prefs": []string{"Аллергия на орехи"}})
		r := anton.expect(200, "PUT", "/api/me/food", map[string]any{"prefs": []string{"Аллергия на орехи", "Своё блюдо"}, "consent": true})
		if len(r.Body["foodPrefs"].([]any)) != 2 {
			t.Fatal(r.Raw)
		}
	})

	step("блюда от нейросети: тариф, ограничения, личные данные", func(t *testing.T) {
		base := "/api/families/" + familyID + "/homes/" + homeA
		suggest := base + "/recipes/suggest"
		anton.expect(201, "POST", base+"/products",
			map[string]any{"name": "Яйца", "category": "other", "quantity": 10, "unit": "pcs", "expiresOn": "2099-01-01"})
		anton.expect(201, "POST", base+"/products",
			map[string]any{"name": "Старый кефир", "category": "dairy", "quantity": 1, "unit": "l", "expiresOn": "2020-01-01"})

		r := anton.expect(403, "POST", suggest, map[string]any{"servings": 2})
		if !strings.Contains(r.Raw, "plan_limit") {
			t.Fatalf("на Premium подбор блюд недоступен: %s", r.Raw)
		}
		anton.expect(200, "POST", "/api/families/"+familyID+"/subscription", map[string]any{"plan": "premium_plus", "period": "month"})

		anton.expect(422, "POST", suggest, map[string]any{"servings": 0})
		anton.expect(422, "POST", suggest, map[string]any{"servings": 2, "language": "xx"})
		anton.expect(422, "POST", suggest, map[string]any{"servings": 2, "category": "unknown"})
		anton.expect(422, "POST", suggest, map[string]any{"servings": 2, "memberIds": []string{uuid.NewString()}})
		eve.expect(404, "POST", suggest, map[string]any{"servings": 2})

		r = bob.expect(200, "POST", suggest, map[string]any{"servings": 3})
		items := r.Body["items"].([]any)
		// Пять разных блюд: салат с орехами и блюдо без шагов не проходят проверку.
		if len(items) != 5 || r.Body["dropped"].(float64) != 2 || r.Body["model"] != "fake-model" {
			t.Fatalf("ответ: %s", r.Raw)
		}
		dish := items[0].(map[string]any)
		ingredients := dish["ingredients"].([]any)
		if dish["servings"].(float64) != 3 || len(ingredients) != 3 || dish["missingCount"].(float64) != 1 || ingredients[2].(map[string]any)["staple"] != true {
			t.Fatalf("блюдо: %s", r.Raw)
		}
		if ingredients[0].(map[string]any)["inFridge"] != true || ingredients[1].(map[string]any)["inFridge"] != false {
			t.Fatalf("есть/докупить: %s", r.Raw)
		}

		sent, _ := aiRequest.Load().(string)
		for _, want := range []string{"Яйца", "Аллергия на орехи", `\"servings\":3`} {
			if !strings.Contains(sent, want) {
				t.Errorf("нейросеть не получила %q: %s", want, sent)
			}
		}
		// Модели уходят только продукты и ограничения: без имён, почты и испорченных продуктов.
		for _, leak := range []string{"Антон", "Боб", email("anton"), email("bob"), "Старый кефир"} {
			if strings.Contains(sent, leak) {
				t.Errorf("нейросеть получила лишнее %q", leak)
			}
		}

		// Только Боб: его ограничений нет, и салат с орехами проходит.
		r = bob.expect(200, "POST", suggest, map[string]any{"servings": 1, "memberIds": []string{bobID}, "category": "snack"})
		if len(r.Body["items"].([]any)) != 5 || r.Body["category"] != "snack" {
			t.Fatalf("для Боба должна получиться подборка из пяти закусок: %s", r.Raw)
		}
		r = bob.expect(200, "POST", suggest, map[string]any{"servings": 1, "allMembers": false, "memberIds": []string{}})
		if r.Body["dropped"].(float64) != 1 {
			t.Fatalf("empty selection must apply no restrictions: %s", r.Raw)
		}
		r = bob.expect(200, "POST", suggest, map[string]any{"servings": 1, "allMembers": true, "memberIds": []string{bobID}})
		if r.Body["dropped"].(float64) != 2 {
			t.Fatalf("all members must include family restrictions: %s", r.Raw)
		}
	})

	step("алкоголь: сервер проверяет возраст", func(t *testing.T) {
		base := "/api/families/" + familyID + "/homes/" + homeA
		body := map[string]any{"name": "Красное вино", "category": "alcohol", "quantity": 1, "unit": "l", "expiresOn": "2099-01-01"}
		wine := anton.expect(201, "POST", base+"/products", body)
		var original models.User
		if err := db.Where("id = ?", bobID).Take(&original).Error; err != nil {
			t.Fatal(err)
		}
		minorDate := time.Now().AddDate(-17, 0, 0)
		if err := db.Model(&models.User{}).Where("id = ?", bobID).Update("birthday", minorDate).Error; err != nil {
			t.Fatal(err)
		}
		defer db.Model(&models.User{}).Where("id = ?", bobID).Update("birthday", original.Birthday)
		if bob.expect(200, "GET", "/api/me", nil).Body["canUseAlcohol"] != false {
			t.Fatal("minor marked adult")
		}
		if strings.Contains(bob.expect(200, "GET", base+"/products", nil).Raw, str(wine.Body["id"])) {
			t.Fatal("alcohol exposed to minor")
		}
		denied := bob.expect(403, "POST", base+"/products", body)
		if !strings.Contains(denied.Raw, "adult_only") {
			t.Fatal(denied.Raw)
		}
		body["category"] = "other"
		bob.expect(403, "POST", base+"/products", body)
		bob.expect(404, "PUT", base+"/products/"+str(wine.Body["id"]), body)
		denied = bob.expect(403, "POST", base+"/recipes/suggest", map[string]any{"servings": 2, "category": "alcohol", "allMembers": false})
		if !strings.Contains(denied.Raw, "adult_only") {
			t.Fatal(denied.Raw)
		}
		denied = anton.expect(403, "POST", base+"/recipes/suggest", map[string]any{"servings": 2, "category": "alcohol", "allMembers": false, "memberIds": []string{bobID}})
		if !strings.Contains(denied.Raw, "adult_only") {
			t.Fatal(denied.Raw)
		}
		bob.expect(400, "POST", base+"/recipes/suggest", map[string]any{"servings": 2, "category": "alcohol", "allowAlcohol": true})
		if err := db.Model(&models.User{}).Where("id = ?", bobID).Update("birthday", nil).Error; err != nil {
			t.Fatal(err)
		}
		bob.expect(403, "POST", base+"/products", body)
		anton.expect(204, "DELETE", base+"/products/"+str(wine.Body["id"]), nil)
	})

	step("слишком большой запрос", func(t *testing.T) {
		huge := `{"name":"` + strings.Repeat("a", 2<<20) + `"}`
		anton.expect(413, "PATCH", "/api/me", huge)
	})

	step("удаление владельца передаёт права администратору", func(t *testing.T) {
		anton.expect(403, "DELETE", "/api/me", map[string]any{"password": "wrong password"})
		anton.expect(204, "DELETE", "/api/me", map[string]any{"password": "correct horse1!"})
		// Токен удалённого аккаунта ещё не истёк, но больше нигде не работает.
		anton.expect(401, "GET", "/api/me", nil)
		anton.expect(401, "POST", "/api/families", map[string]any{"name": "Призрак"})
		anton.expect(401, "GET", "/api/families/"+familyID, nil)
		d := bob.expect(200, "GET", "/api/families/"+familyID, nil)
		if str(d.Body["role"]) != "owner" {
			t.Fatalf("Боб (админ) должен стать владельцем: %s", d.Raw)
		}
	})

	step("ограничение попыток входа", func(t *testing.T) {
		c := newClient(t, srv.URL)
		limited := false
		for range 8 {
			r := c.do("POST", "/api/auth/login", map[string]any{"email": email("eve"), "password": "guess guess"})
			if r.Status == 429 {
				limited = true
				break
			}
		}
		if !limited {
			t.Fatal("перебор пароля не ограничивается")
		}
	})
}

func ptr[T any](v T) *T { return &v }

// fakeDishes — пять разных подходящих блюд, салат с орехами (нарушает
// аллергию Антона) и сломанное блюдо без шагов.
const fakeDishes = `{"dishes":[
 {"title":"Омлет с сыром","minutes":10,"ingredients":[
   {"name":"Яйца","name_ru":"Яйца","amount":"4 шт.","product":"Яйца"},
   {"name":"Сыр","name_ru":"Сыр","amount":"50 г","product":""},
   {"name":"Соль","name_ru":"Соль","amount":"по вкусу","product":""}],
  "steps":["Взбейте яйца.","Жарьте под крышкой 5 минут."]},
 {"title":"Салат с яйцом и грецкими орехами","minutes":15,"ingredients":[
   {"name":"Яйца","name_ru":"Яйца","amount":"2 шт.","product":"Яйца"},
   {"name":"Грецкие орехи","name_ru":"Грецкие орехи","amount":"30 г","product":""}],
  "steps":["Отварите яйца.","Смешайте с орехами."]},
 {"title":"Загадочное блюдо","minutes":5,"ingredients":[],"steps":[]},
 {"title":"Яичная запеканка","minutes":25,"ingredients":[{"name":"Яйца","name_ru":"Яйца","amount":"2 шт.","product":"Яйца"},{"name":"Картофель","name_ru":"Картофель","amount":"200 г","product":""}],"steps":["Взбейте яйца для запеканки.","Запеките в форме."]},
 {"title":"Рулет с зеленью","minutes":20,"ingredients":[{"name":"Яйца","name_ru":"Яйца","amount":"2 шт.","product":"Яйца"},{"name":"Укроп","name_ru":"Укроп","amount":"20 г","product":""}],"steps":["Приготовьте яичный блин.","Сверните в рулет с зеленью."]},
 {"title":"Яичные маффины","minutes":30,"ingredients":[{"name":"Яйца","name_ru":"Яйца","amount":"2 шт.","product":"Яйца"},{"name":"Мука","name_ru":"Мука","amount":"100 г","product":""}],"steps":["Разлейте смесь по формам для маффинов.","Испеките маффины."]},
 {"title":"Воздушное суфле","minutes":25,"ingredients":[{"name":"Яйца","name_ru":"Яйца","amount":"2 шт.","product":"Яйца"},{"name":"Творог","name_ru":"Творог","amount":"100 г","product":""}],"steps":["Взбейте белки для суфле.","Осторожно соедините и запеките суфле."]}
]}`
