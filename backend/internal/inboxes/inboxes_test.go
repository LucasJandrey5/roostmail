package inboxes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"roostmail/backend/db"
	"roostmail/backend/internal/auth"
)

func TestAddressNormalization(t *testing.T) {
	for _, value := range []string{"person@", "Person <person@example.com>", "a..b@example.com", "a@-example.com", "é@example.com", "\"a b\"@example.com", "a@example..com"} {
		if _, ok := normalizeAddress(value); ok {
			t.Errorf("accepted %q", value)
		}
	}
	got, ok := normalizeAddress("  Support+EU@Example.COM  ")
	if !ok || got != "support+eu@example.com" {
		t.Fatalf("normalization: %q, %v", got, ok)
	}
	if a, _ := normalizeAddress("first.last@example.com"); a != "first.last@example.com" {
		t.Fatal("dots removed")
	}
}

func TestInputValidation(t *testing.T) {
	for _, in := range []Input{{}, {Name: ptr(" "), Address: ptr("a@example.com")}, {Name: ptr("Bad\nName"), Address: ptr("a@example.com")}} {
		if len(in.validate(true)) == 0 {
			t.Fatalf("accepted %#v", in)
		}
	}
	in := Input{ConnectionID: ptr("11111111-1111-4111-8111-111111111111"), Name: ptr("  Finance  "), Address: ptr("Finance@EXAMPLE.COM")}
	if len(in.validate(true)) != 0 || *in.Name != "Finance" || *in.Address != "finance@example.com" {
		t.Fatal("invalid normalization")
	}
}

func ptr[T any](value T) *T { return &value }

func integration(t *testing.T) (*Service, *redis.Client) {
	t.Helper()
	url := os.Getenv("INBOX_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("INBOX_TEST_DATABASE_URL is required for PostgreSQL integration checks")
	}
	ctx := context.Background()
	root, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	var suffix [8]byte
	_, _ = rand.Read(suffix[:])
	schema := "inbox_test_" + hex.EncodeToString(suffix[:])
	if _, err = root.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		root.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := root.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
		root.Close()
		if err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, name := range []string{"00002_authentication.sql", "00003_inboxes.sql", "00004_totp.sql", "00005_connections.sql", "00008_mail.sql", "00010_login_notifications.sql", "00011_notification_sender.sql", "00025_inbox_navigation_preferences.sql", "00026_inbox_connections.sql"} {
		content, err := db.Migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		up := strings.Split(string(content), "-- +goose Down")[0]
		if _, err = pool.Exec(ctx, up); err != nil {
			t.Fatal(err)
		}
	}
	redisURL := os.Getenv("INBOX_TEST_REDIS_URL")
	if redisURL == "" {
		t.Fatal("INBOX_TEST_REDIS_URL must identify the isolated test Redis")
	}
	options, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	cache := redis.NewClient(options)
	t.Cleanup(func() { _ = cache.Close() })
	return NewService(pool), cache
}

func seedUser(t *testing.T, s *Service, role string) string {
	t.Helper()
	var id string
	err := s.db.QueryRow(context.Background(), `INSERT INTO users(id,name,email,password_hash,role) VALUES(gen_random_uuid(),'Test member',gen_random_uuid()::text||'@example.test','not-used',$1) RETURNING id::text`, role).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func create(t *testing.T, s *Service, admin, address string) Inbox {
	t.Helper()
	in, err := s.Create(context.Background(), admin, Input{ConnectionID: ptr(seedConnection(t, s, "hostinger")), Name: ptr("Support"), Address: ptr(address)})
	if err != nil {
		t.Fatal(err)
	}
	return in
}
func checkError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func TestPostgresInboxIsolationAndLifecycle(t *testing.T) {
	s, _ := integration(t)
	ctx := context.Background()
	admin := seedUser(t, s, "admin")
	alice := seedUser(t, s, "member")
	bob := seedUser(t, s, "member")
	a := create(t, s, admin, "support@example.test")
	b := create(t, s, admin, "finance@example.test")
	_, err := s.Authorize(ctx, alice, a.ID, Read)
	checkError(t, err, ErrNotFound)
	if err = s.SetMember(ctx, admin, a.ID, alice, ptr(false)); err != nil {
		t.Fatal(err)
	}
	if err = s.SetMember(ctx, admin, b.ID, bob, ptr(true)); err != nil {
		t.Fatal(err)
	}
	page, err := s.List(ctx, alice, "", 50)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != a.ID {
		t.Fatalf("isolation: %#v %v", page, err)
	}
	_, err = s.Authorize(ctx, alice, b.ID, Read)
	checkError(t, err, ErrNotFound)
	_, err = s.Authorize(ctx, alice, a.ID, Send)
	checkError(t, err, ErrForbidden)
	_, err = s.Authorize(ctx, bob, b.ID, Send)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Authorize(ctx, admin, b.ID, Send)
	if err != nil {
		t.Fatal("admin without membership", err)
	}
	page, err = s.List(ctx, admin, "", 1)
	if err != nil || len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatalf("pagination %#v %v", page, err)
	}
	next, err := s.List(ctx, admin, page.NextCursor, 1)
	if err != nil || len(next.Items) != 1 || next.Items[0].ID == page.Items[0].ID || next.NextCursor != "" {
		t.Fatalf("next page %#v %v", next, err)
	}
	checkError(t, s.SetMember(ctx, alice, a.ID, bob, ptr(true)), ErrForbidden)
	_, err = s.Create(ctx, alice, Input{Name: ptr("Unauthorized"), Address: ptr("bad@example.test")})
	checkError(t, err, ErrForbidden)
	_, err = s.Update(ctx, alice, a.ID, Input{Name: ptr("Changed")})
	checkError(t, err, ErrForbidden)
	checkError(t, s.SetMember(ctx, admin, a.ID, admin, ptr(false)), ErrMember)
	if _, err = s.Update(ctx, admin, a.ID, Input{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	_, err = s.Authorize(ctx, alice, a.ID, Read)
	checkError(t, err, ErrNotFound)
	_, err = s.Authorize(ctx, admin, a.ID, Read)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Authorize(ctx, admin, a.ID, Send)
	checkError(t, err, ErrForbidden)
	if _, err = s.Update(ctx, admin, a.ID, Input{Active: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	_, err = s.Authorize(ctx, alice, a.ID, Read)
	if err != nil {
		t.Fatal("reactivation", err)
	}
	if _, err = s.db.Exec(ctx, `UPDATE users SET active=false WHERE id=$1::uuid`, alice); err != nil {
		t.Fatal(err)
	}
	_, err = s.Authorize(ctx, alice, a.ID, Read)
	checkError(t, err, ErrNotFound)
	checkError(t, s.SetMember(ctx, admin, a.ID, alice, ptr(true)), ErrMember)
	if _, err = s.db.Exec(ctx, `UPDATE users SET active=true WHERE id=$1::uuid`, alice); err != nil {
		t.Fatal(err)
	}
	if err = s.SetMember(ctx, admin, a.ID, alice, nil); err != nil {
		t.Fatal(err)
	}
	_, err = s.Authorize(ctx, alice, a.ID, Read)
	checkError(t, err, ErrNotFound)
	if _, err = s.db.Exec(ctx, `UPDATE users SET active=false WHERE id=$1::uuid`, admin); err != nil {
		t.Fatal(err)
	}
	_, err = s.Authorize(ctx, admin, b.ID, Read)
	checkError(t, err, ErrNotFound)
}

func TestPostgresAtomicChangesAndAudit(t *testing.T) {
	s, _ := integration(t)
	ctx := context.Background()
	admin := seedUser(t, s, "admin")
	member := seedUser(t, s, "member")
	a := create(t, s, admin, "a@example.test")
	b := create(t, s, admin, "b@example.test")
	_, err := s.Create(ctx, admin, Input{ConnectionID: &a.ConnectionID, Name: ptr("Duplicate"), Address: ptr(a.Address)})
	checkError(t, err, ErrConflict)
	var count int
	if err = s.db.QueryRow(ctx, `SELECT count(*) FROM inboxes`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("create not atomic: %d %v", count, err)
	}
	_, err = s.Update(ctx, admin, b.ID, Input{Name: ptr("Should roll back"), Address: &a.Address})
	checkError(t, err, ErrConflict)
	current, err := s.Authorize(ctx, admin, b.ID, Read)
	if err != nil || current.Name != b.Name {
		t.Fatal("update not atomic", err)
	}
	var group sync.WaitGroup
	failures := make(chan error, 2)
	for range 2 {
		group.Go(func() { failures <- s.SetMember(ctx, admin, a.ID, member, ptr(false)) })
	}
	group.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = s.db.QueryRow(ctx, `SELECT count(*) FROM inbox_access_events`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("idempotency: %d %v", count, err)
	}
	if err = s.SetMember(ctx, admin, a.ID, member, ptr(true)); err != nil {
		t.Fatal(err)
	}
	if err = s.SetMember(ctx, admin, a.ID, member, nil); err != nil {
		t.Fatal(err)
	}
	if err = s.SetMember(ctx, admin, a.ID, member, nil); err != nil {
		t.Fatal(err)
	}
	var history string
	err = s.db.QueryRow(ctx, `SELECT string_agg(COALESCE(previous_level,'none')||'>'||COALESCE(new_level,'none'),',' ORDER BY id) FROM inbox_access_events WHERE actor_id=$1::uuid AND user_id=$2::uuid`, admin, member).Scan(&history)
	if err != nil || history != "none>read,read>read_send,read_send>none" {
		t.Fatalf("audit %q %v", history, err)
	}
	if _, err = s.db.Exec(ctx, `ALTER TABLE inbox_access_events RENAME TO unavailable_audit`); err != nil {
		t.Fatal(err)
	}
	if err = s.SetMember(ctx, admin, a.ID, member, ptr(true)); err == nil {
		t.Fatal("grant succeeded without audit")
	}
	_, err = s.Authorize(ctx, member, a.ID, Read)
	checkError(t, err, ErrNotFound)
}

type client struct {
	t       *testing.T
	handler http.Handler
	cookies map[string]*http.Cookie
	csrf    string
}

func (c *client) request(method, path, body string, status int, protect bool) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if protect {
		req.Header.Set("Origin", "http://workspace.test")
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	for _, cookie := range c.cookies {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, req)
	for _, cookie := range w.Result().Cookies() {
		c.cookies[cookie.Name] = cookie
	}
	if w.Code != status {
		c.t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, status, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		c.t.Fatal("private response is cacheable")
	}
	return w
}
func sessionClient(t *testing.T, s *Service, handler http.Handler, userID string) *client {
	var raw [32]byte
	_, _ = rand.Read(raw[:])
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	hash := sha256.Sum256([]byte(token))
	_, err := s.db.Exec(context.Background(), `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2::uuid,CURRENT_TIMESTAMP+INTERVAL '1 hour')`, hash[:], userID)
	if err != nil {
		t.Fatal(err)
	}
	c := &client{t: t, handler: handler, cookies: map[string]*http.Cookie{"ti_session": {Name: "ti_session", Value: token}}}
	w := c.request("GET", "/api/v1/auth/context", "", 200, false)
	var result struct {
		CSRF string `json:"csrf_token"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	c.csrf = result.CSRF
	return c
}

func TestPostgresHTTPAuthenticationAndAuthorization(t *testing.T) {
	s, cache := integration(t)
	ctx := context.Background()
	admin := seedUser(t, s, "admin")
	member := seedUser(t, s, "member")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	prefix := "inboxes-test:" + admin + ":"
	security, err := auth.New(ctx, s.db, cache, auth.Options{Origin: "http://workspace.test", Prefix: prefix, TOTPKey: make([]byte, 32)}, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		keys, _ := cache.Keys(context.Background(), prefix+"*").Result()
		if len(keys) > 0 {
			_ = cache.Del(context.Background(), keys...).Err()
		}
	})
	mux := http.NewServeMux()
	security.Register(mux)
	New(s, security, logger).Register(mux)
	anonymous := &client{t: t, handler: mux, cookies: map[string]*http.Cookie{}}
	anonymous.request("GET", "/api/v1/inboxes", "", 401, false)
	a := sessionClient(t, s, mux, admin)
	m := sessionClient(t, s, mux, member)
	a.request("POST", "/api/v1/admin/inboxes", `{"name":"Support","address":"Support@EXAMPLE.test"}`, 403, false)
	cid := seedConnection(t, s, "hostinger")
	a.request("POST", "/api/v1/admin/inboxes", `{"name":"Support","address":"Support@EXAMPLE.test"}`, 400, true)
	w := a.request("POST", "/api/v1/admin/inboxes", `{"connection_id":"`+cid+`","name":"Support","address":"Support@EXAMPLE.test"}`, 201, true)
	var in Inbox
	if err = json.Unmarshal(w.Body.Bytes(), &in); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/admin/inboxes/" + in.ID
	path := "/api/v1/inboxes/" + in.ID
	m.request("GET", path, "", 404, false)
	m.request("GET", "/api/v1/admin/inboxes", "", 403, false)
	m.request("PATCH", base, `{"active":false}`, 403, true)
	m.request("PUT", base+"/members/"+member, `{"can_send":true}`, 403, true)
	a.request("GET", path, "", 200, false)
	a.request("PUT", base+"/members/"+member, `{"can_send":false}`, 204, true)
	m.request("GET", path, "", 200, false)
	a.request("PUT", base+"/members/"+member, `{}`, 400, true)
	a.request("PATCH", base, `{"actor_id":"`+member+`","name":"bad"}`, 400, true)
	a.request("GET", "/api/v1/inboxes?limit=0", "", 400, false)
	a.request("GET", "/api/v1/inboxes?cursor=invalid", "", 400, false)
	a.request("GET", "/api/v1/inboxes/invalid", "", 404, false)
	a.request("DELETE", base+"/members/"+member, `{}`, 204, true)
	m.request("GET", path, "", 404, false)
	if _, err = s.db.Exec(ctx, `UPDATE users SET active=false WHERE id=$1::uuid`, member); err != nil {
		t.Fatal(err)
	}
	m.request("GET", "/api/v1/inboxes", "", 401, false)
	if _, err = s.db.Exec(ctx, `UPDATE sessions SET expires_at=$1 WHERE user_id=$2::uuid`, time.Now().Add(-time.Hour), admin); err != nil {
		t.Fatal(err)
	}
	a.request("GET", "/api/v1/admin/inboxes", "", 401, false)
}
