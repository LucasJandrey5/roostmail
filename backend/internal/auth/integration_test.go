package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
	"roostmail/backend/db"
)

const testPassword = "A private testing passphrase 830!"
const nextPassword = "A different testing passphrase 962!"

type fixture struct {
	db     *pgxpool.Pool
	h      *Handler
	server *httptest.Server
	t      *testing.T
}
type browser struct {
	f      *fixture
	client *http.Client
}

func newFixture(t *testing.T) *fixture {
	return newFixtureAt(t, 11)
}

func newFixtureAt(t *testing.T, version int64) *fixture {
	t.Helper()
	databaseURL := os.Getenv("AUTH_TEST_DATABASE_URL")
	redisURL := os.Getenv("AUTH_TEST_REDIS_URL")
	if databaseURL == "" || redisURL == "" {
		t.Skip("set AUTH_TEST_DATABASE_URL and AUTH_TEST_REDIS_URL for isolated-schema integration checks")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	schema := "auth_test_" + strings.ReplaceAll(newID(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := admin.Exec(context.Background(), "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
		if err != nil {
			t.Errorf("cleaning test schema: %v", err)
		}
		admin.Close()
	})
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	defer sqlDB.Close()
	migrations, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations, goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = provider.UpTo(ctx, version); err != nil {
		t.Fatal(err)
	}
	cacheOptions, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	cache := redis.NewClient(cacheOptions)
	t.Cleanup(func() {
		keys, _ := cache.Keys(context.Background(), schema+":*").Result()
		if len(keys) > 0 {
			cache.Del(context.Background(), keys...)
		}
		cache.Close()
	})
	h, err := New(ctx, pool, cache, Options{Origin: "http://example.test", Prefix: schema + ":", TOTPKey: make([]byte, 32)}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	h.Register(mux)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return &fixture{pool, h, server, t}
}
func (f *fixture) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{f, &http.Client{Jar: jar, Timeout: 15 * time.Second}}
}
func (b *browser) request(method, path string, body any, csrf bool) (int, map[string]any) {
	b.f.t.Helper()
	token := ""
	if csrf {
		status, result := b.request("GET", "/auth/context", nil, false)
		if status != 200 {
			b.f.t.Fatalf("context status %d: %v", status, result)
		}
		token, _ = result["csrf_token"].(string)
	}
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			b.f.t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	r, err := http.NewRequest(method, b.f.server.URL+"/api/v1"+path, reader)
	if err != nil {
		b.f.t.Fatal(err)
	}
	r.Header.Set("Origin", "http://example.test")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "Auth fixture browser")
	if csrf {
		r.Header.Set("X-CSRF-Token", token)
	}
	response, err := b.client.Do(r)
	if err != nil {
		b.f.t.Fatal(err)
	}
	defer response.Body.Close()
	var result map[string]any
	if response.StatusCode != 204 {
		if err = json.NewDecoder(response.Body).Decode(&result); err != nil {
			b.f.t.Fatal(err)
		}
	}
	return response.StatusCode, result
}
func (b *browser) post(path string, body any) (int, map[string]any) {
	return b.request("POST", path, body, true)
}
func (b *browser) setup(email string) User {
	b.f.t.Helper()
	status, result := b.post("/setup/administrator", map[string]any{"name": "Test Administrator", "email": email, "password": testPassword})
	if status != 201 {
		b.f.t.Fatalf("setup status %d: %v", status, result)
	}
	var user User
	encoded, _ := json.Marshal(result["user"])
	json.Unmarshal(encoded, &user)
	return user
}
func (b *browser) login(email, password string) int {
	status, _ := b.post("/auth/login", map[string]any{"email": email, "password": password})
	return status
}
func (b *browser) cookie() string {
	u, _ := url.Parse(b.f.server.URL)
	for _, c := range b.client.Jar.Cookies(u) {
		if c.Name == "ti_session" {
			return c.Value
		}
	}
	return ""
}
func (f *fixture) replay(token string) int {
	b := f.browser()
	u, _ := url.Parse(f.server.URL)
	b.client.Jar.SetCookies(u, []*http.Cookie{{Name: "ti_session", Value: token, Path: "/"}})
	status, _ := b.request("GET", "/auth/me", nil, false)
	return status
}
func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(context.Background(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}
func (f *fixture) count(query string, args ...any) int {
	f.t.Helper()
	var count int
	if err := f.db.QueryRow(context.Background(), query, args...).Scan(&count); err != nil {
		f.t.Fatal(err)
	}
	return count
}

func TestIntegrationSetupIsAtomicAndPermanent(t *testing.T) {
	f := newFixture(t)
	var wait sync.WaitGroup
	statuses := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func(i int) {
			defer wait.Done()
			b := f.browser()
			status, _ := b.post("/setup/administrator", map[string]any{"name": "Administrator", "email": fmt.Sprintf("admin%d@example.test", i), "password": testPassword})
			statuses <- status
		}(i)
	}
	wait.Wait()
	close(statuses)
	success, conflict := 0, 0
	for status := range statuses {
		if status == 201 {
			success++
		} else if status == 409 {
			conflict++
		} else {
			t.Errorf("unexpected setup status %d", status)
		}
	}
	if success != 1 || conflict != 1 || f.count("SELECT count(*) FROM users WHERE role='admin'") != 1 {
		t.Fatal("initialization was not exclusive")
	}
	f.exec("UPDATE users SET active=false")
	status, _ := f.browser().post("/setup/administrator", map[string]any{"name": "Another Admin", "email": "another@example.test", "password": testPassword})
	if status != 409 {
		t.Fatal("completed setup reopened")
	}
}

func TestIntegrationSessionsExpiryLogoutAndAudit(t *testing.T) {
	f := newFixture(t)
	admin := f.browser()
	user := admin.setup("admin@example.test")
	if status, _ := admin.request("GET", "/auth/me", nil, false); status != 200 {
		t.Fatal("created session unavailable")
	}
	old := admin.cookie()
	if !validToken(old) {
		t.Fatal("invalid cookie token")
	}
	if f.count("SELECT count(*) FROM sessions WHERE token_hash=$1", tokenHash(old)) != 1 {
		t.Fatal("session hash missing")
	}
	if status, _ := admin.post("/auth/logout", nil); status != 204 {
		t.Fatal("logout failed")
	}
	if f.replay(old) != 401 {
		t.Fatal("revoked session replayed")
	}
	if status := admin.login(user.Email, testPassword); status != 200 {
		t.Fatalf("valid login status %d", status)
	}
	idle := admin.cookie()
	f.exec("UPDATE sessions SET last_seen_at=CURRENT_TIMESTAMP-INTERVAL '25 hours' WHERE token_hash=$1", tokenHash(idle))
	if f.replay(idle) != 401 {
		t.Fatal("idle session accepted")
	}
	if admin.login(user.Email, testPassword) != 200 {
		t.Fatal("login failed")
	}
	expired := admin.cookie()
	f.exec("UPDATE sessions SET expires_at=CURRENT_TIMESTAMP-INTERVAL '1 second' WHERE token_hash=$1", tokenHash(expired))
	if f.replay(expired) != 401 {
		t.Fatal("expired session accepted")
	}
	known := f.browser()
	statusKnown, bodyKnown := known.post("/auth/login", map[string]any{"email": user.Email, "password": "wrong password"})
	unknown := f.browser()
	statusUnknown, bodyUnknown := unknown.post("/auth/login", map[string]any{"email": "unknown@example.test", "password": "wrong password"})
	if statusKnown != 401 || statusUnknown != 401 || bodyKnown["message"] != bodyUnknown["message"] {
		t.Fatal("login revealed account existence")
	}
	if f.count("SELECT count(*) FROM login_attempts WHERE outcome='success'") != 3 {
		t.Fatal("successful login audits missing")
	}
	if f.count("SELECT count(*) FROM login_attempts WHERE attempted_email='unknown@example.test' AND user_id IS NULL AND outcome='failure'") != 1 {
		t.Fatal("unknown-user audit missing")
	}
	for i := 0; i < 10; i++ {
		unknown.login("rate@example.test", "wrong password")
	}
	if unknown.login("rate@example.test", "wrong password") != 429 {
		t.Fatal("attempt limit not enforced")
	}
	if f.count("SELECT count(*) FROM login_attempts WHERE outcome='throttled'") != 1 {
		t.Fatal("throttled audit missing")
	}
	var leak bool
	if err := f.db.QueryRow(context.Background(), "SELECT EXISTS(SELECT 1 FROM login_attempts WHERE row_to_json(login_attempts)::text LIKE $1 OR row_to_json(login_attempts)::text LIKE $2)", "%"+testPassword+"%", "%"+old+"%").Scan(&leak); err != nil || leak {
		t.Fatal("audit leaked credentials")
	}
}

func TestIntegrationCSRFAndAuditFailureRollback(t *testing.T) {
	f := newFixture(t)
	admin := f.browser()
	admin.setup("admin@example.test")
	status, _ := admin.request("POST", "/auth/login", map[string]any{"email": "admin@example.test", "password": testPassword}, false)
	if status != 403 || f.count("SELECT count(*) FROM login_attempts WHERE reason_code='request_rejected'") != 1 {
		t.Fatal("CSRF rejection not audited")
	}
	_, ctx := admin.request("GET", "/auth/context", nil, false)
	r, _ := http.NewRequest("POST", f.server.URL+"/api/v1/auth/login", strings.NewReader(`{"email":"admin@example.test","password":"wrong"}`))
	r.Header.Set("Origin", "http://attacker.test")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Token", ctx["csrf_token"].(string))
	response, err := admin.client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 403 {
		t.Fatal("foreign origin accepted")
	}
	before := f.count("SELECT count(*) FROM sessions")
	f.exec(`CREATE FUNCTION deny_success() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.outcome='success' THEN RAISE EXCEPTION 'audit unavailable'; END IF; RETURN NEW; END $$`)
	f.exec(`CREATE TRIGGER deny_success BEFORE INSERT ON login_attempts FOR EACH ROW EXECUTE FUNCTION deny_success()`)
	if admin.login("admin@example.test", testPassword) != 503 {
		t.Fatal("login succeeded without required audit")
	}
	if f.count("SELECT count(*) FROM sessions") != before {
		t.Fatal("session survived failed audit transaction")
	}
}

func TestIntegrationInvitationsAuthorizationAndRevocation(t *testing.T) {
	f := newFixture(t)
	admin := f.browser()
	admin.setup("admin@example.test")
	if status, _ := f.browser().request("GET", "/admin/users", nil, false); status != 401 {
		t.Fatal("anonymous administration allowed")
	}
	status, result := admin.post("/admin/invitations", map[string]any{"email": "member@example.test"})
	if status != 201 {
		t.Fatalf("invite status %d: %v", status, result)
	}
	old := result["token"].(string)
	_, result = admin.post("/admin/invitations", map[string]any{"email": "member@example.test"})
	token := result["token"].(string)
	if status, _ := f.browser().post("/auth/invitation", map[string]any{"token": old}); status != 410 {
		t.Fatal("reissued invitation remains valid")
	}
	member := f.browser()
	status, result = member.post("/auth/accept-invitation", map[string]any{"token": token, "name": "Member", "password": testPassword, "role": "admin"})
	if status != 400 {
		t.Fatal("extra role accepted")
	}
	status, result = member.post("/auth/accept-invitation", map[string]any{"token": token, "name": "Member", "password": testPassword})
	if status != 201 {
		t.Fatalf("accept status %d: %v", status, result)
	}
	user := result["user"].(map[string]any)
	id := user["id"].(string)
	if user["role"] != "member" {
		t.Fatal("invitation escalated role")
	}
	if status, _ := f.browser().post("/auth/accept-invitation", map[string]any{"token": token, "name": "Replay", "password": testPassword}); status != 410 {
		t.Fatal("invitation replayed")
	}
	for _, path := range []string{"/admin/users", "/admin/invitations", "/admin/login-attempts"} {
		if status, _ := member.request("GET", path, nil, false); status != 403 {
			t.Fatalf("member authorized for %s", path)
		}
	}
	if status, _ := member.post("/admin/invitations", map[string]any{"email": "intruder@example.test"}); status != 403 {
		t.Fatal("member created invitation")
	}
	cookie := member.cookie()
	if status, _ := admin.request("PATCH", "/admin/users/"+id, map[string]any{"active": false}, true); status != 204 {
		t.Fatal("deactivation failed")
	}
	if f.replay(cookie) != 401 || member.login("member@example.test", testPassword) != 401 {
		t.Fatal("deactivated member retained access")
	}
	if status, _ := admin.request("PATCH", "/admin/users/"+id, map[string]any{"active": true}, true); status != 204 {
		t.Fatal("reactivation failed")
	}
	if f.replay(cookie) != 401 || member.login("member@example.test", testPassword) != 200 {
		t.Fatal("reactivation restored revoked session or rejected valid login")
	}
	_, result = admin.post("/admin/invitations", map[string]any{"email": "expired@example.test"})
	expired := result["token"].(string)
	f.exec("UPDATE user_invitations SET expires_at=CURRENT_TIMESTAMP-INTERVAL '1 second' WHERE email='expired@example.test'")
	if status, _ := f.browser().post("/auth/invitation", map[string]any{"token": expired}); status != 410 {
		t.Fatal("expired invitation accepted")
	}
	_, result = admin.post("/admin/invitations", map[string]any{"email": "revoked@example.test"})
	revoked := result["token"].(string)
	inv := result["invitation"].(map[string]any)
	if status, _ := admin.request("DELETE", fmt.Sprintf("/admin/invitations/%.0f", inv["id"]), nil, true); status != 204 {
		t.Fatal("revocation failed")
	}
	if status, _ := f.browser().post("/auth/invitation", map[string]any{"token": revoked}); status != 410 {
		t.Fatal("revoked invitation accepted")
	}
}

func TestIntegrationPasswordChangeAndRecovery(t *testing.T) {
	f := newFixture(t)
	admin := f.browser()
	admin.setup("admin@example.test")
	other := f.browser()
	if other.login("admin@example.test", testPassword) != 200 {
		t.Fatal("second login failed")
	}
	first, second := admin.cookie(), other.cookie()
	status, _ := admin.post("/auth/change-password", map[string]any{"current_password": "wrong password", "password": nextPassword})
	if status != 400 {
		t.Fatal("password changed without current password")
	}
	status, _ = admin.post("/auth/change-password", map[string]any{"current_password": testPassword, "password": nextPassword})
	if status != 200 {
		t.Fatal("password change failed")
	}
	if f.replay(first) != 401 || f.replay(second) != 401 || f.replay(admin.cookie()) != 200 {
		t.Fatal("password change revocation failed")
	}
	if other.login("admin@example.test", testPassword) != 401 || other.login("admin@example.test", nextPassword) != 200 {
		t.Fatal("password change did not replace credentials")
	}
	link, _, err := CreateRecovery(context.Background(), f.db, "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	previous := admin.cookie()
	reset := f.browser()
	status, result := reset.post("/auth/reset-password", map[string]any{"token": link, "password": testPassword})
	if status != 200 {
		t.Fatalf("recovery status %d: %v", status, result)
	}
	if f.replay(previous) != 401 || f.replay(other.cookie()) != 401 {
		t.Fatal("recovery did not revoke sessions")
	}
	if status, _ := f.browser().post("/auth/reset-password", map[string]any{"token": link, "password": nextPassword}); status != 410 {
		t.Fatal("recovery token replayed")
	}
	link, _, err = CreateRecovery(context.Background(), f.db, "admin@example.test")
	if err != nil {
		t.Fatal(err)
	}
	f.exec("UPDATE password_reset_tokens SET expires_at=CURRENT_TIMESTAMP-INTERVAL '1 second'")
	if status, _ := f.browser().post("/auth/reset-password", map[string]any{"token": link, "password": nextPassword}); status != 410 {
		t.Fatal("expired recovery accepted")
	}
}

func TestIntegrationInvitationConcurrentUseAndAuditPagination(t *testing.T) {
	f := newFixture(t)
	admin := f.browser()
	admin.setup("admin@example.test")
	_, result := admin.post("/admin/invitations", map[string]any{"email": "member@example.test"})
	token := result["token"].(string)
	var wait sync.WaitGroup
	statuses := make(chan int, 2)
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			status, _ := f.browser().post("/auth/accept-invitation", map[string]any{"token": token, "name": "Member", "password": testPassword})
			statuses <- status
		}()
	}
	wait.Wait()
	close(statuses)
	one, two := 0, 0
	for status := range statuses {
		if status == 201 {
			one++
		} else if status == 410 {
			two++
		} else {
			t.Errorf("unexpected invitation race status %d", status)
		}
	}
	if one != 1 || two != 1 {
		t.Fatal("invitation consumed more than once")
	}
	f.exec(`INSERT INTO login_attempts(user_agent,outcome,reason_code,request_id) SELECT 'fixture','failure','fixture', $1::uuid FROM generate_series(1,55)`, newID())
	status, result := admin.request("GET", "/admin/login-attempts", nil, false)
	if status != 200 {
		t.Fatal("audit unavailable")
	}
	records := result["attempts"].([]any)
	if len(records) != 50 {
		t.Fatal("audit page not bounded")
	}
	before := records[len(records)-1].(map[string]any)["id"].(float64)
	status, result = admin.request("GET", fmt.Sprintf("/admin/login-attempts?before=%.0f", before), nil, false)
	if status != 200 || len(result["attempts"].([]any)) != 7 {
		t.Fatal("audit cursor failed")
	}
}
