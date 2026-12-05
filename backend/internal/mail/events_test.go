package mail

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"roostmail/backend/internal/auth"
)

type eventFixture struct {
	f       *fixture
	changes *Changes
	server  *httptest.Server
	token   string
}

func eventSetup(t *testing.T) eventFixture {
	t.Helper()
	f := setup(t)
	url := os.Getenv("MAIL_TEST_REDIS_URL")
	if url == "" {
		t.Fatal("MAIL_TEST_REDIS_URL required")
	}
	opts, err := redis.ParseURL(url)
	must(t, err)
	cache := redis.NewClient(opts)
	t.Cleanup(func() { cache.Close() })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authentication, err := auth.New(context.Background(), f.s.db, cache, auth.Options{Origin: "http://workspace.test", Prefix: "events:" + newID() + ":", TOTPKey: make([]byte, 32)}, logger)
	must(t, err)
	token := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("s", 16) + newID()))
	// Session tokens have the same 32-byte encoding as real authentication.
	bytes := sha256.Sum256([]byte(token))
	token = base64.RawURLEncoding.EncodeToString(bytes[:])
	hash := sha256.Sum256([]byte(token))
	exec(t, f.s, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2::uuid,now()+interval '1 hour')`, hash[:], f.reader)
	changes := NewChanges()
	ready, release := changes.subscribe(f.reader, f.src.InboxID)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); changes.Run(ctx, f.s.db) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("listener did not stop")
		}
	})
	select {
	case <-ready.wake:
	case <-time.After(3 * time.Second):
		t.Fatal("listener did not start")
	}
	release()
	mux := http.NewServeMux()
	New(f.s, authentication, logger, changes).Register(mux)
	server := httptest.NewUnstartedServer(mux)
	// A one-second ordinary write timeout must not cut off SSE heartbeats.
	server.Config.WriteTimeout = time.Second
	server.Start()
	t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	return eventFixture{f, changes, server, token}
}

func (f eventFixture) open(t *testing.T, inbox, token string) (*http.Response, <-chan string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	r, err := http.NewRequestWithContext(ctx, "GET", f.server.URL+"/api/v1/inboxes/"+inbox+"/mail-events", nil)
	must(t, err)
	if token != "" {
		r.AddCookie(&http.Cookie{Name: "ti_session", Value: token})
	}
	response, err := http.DefaultClient.Do(r)
	must(t, err)
	t.Cleanup(func() { response.Body.Close() })
	frames := make(chan string, 32)
	if response.StatusCode == 200 {
		go func() {
			defer close(frames)
			scanner := bufio.NewScanner(response.Body)
			for scanner.Scan() {
				line := scanner.Text()
				if strings.HasPrefix(line, "event: ") {
					select {
					case frames <- strings.TrimPrefix(line, "event: "):
					case <-ctx.Done():
						return
					}
				}
				if line == ": heartbeat" {
					select {
					case frames <- "heartbeat":
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}
	return response, frames
}
func expectEvent(t *testing.T, frames <-chan string, want string) {
	t.Helper()
	select {
	case got, ok := <-frames:
		if !ok || got != want {
			t.Fatalf("event=%q want=%q", got, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("event did not arrive")
	}
}

func TestPostgresMailEventsCommittedIngestionAndRecovery(t *testing.T) {
	f := eventSetup(t)
	response, frames := f.open(t, f.f.src.InboxID, f.token)
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" || response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal("stream headers", response.StatusCode)
	}
	expectEvent(t, frames, "dirty")
	// Rolled-back transaction notifications must never reach a browser.
	tx, err := f.f.s.db.Begin(context.Background())
	must(t, err)
	_, err = tx.Exec(context.Background(), `SELECT pg_notify('roostmail_mail_changed',$1)`, f.f.src.InboxID)
	must(t, err)
	must(t, tx.Rollback(context.Background()))
	select {
	case <-frames:
		t.Fatal("rolled-back content signaled")
	case <-time.After(600 * time.Millisecond):
	}
	f.f.addThread(msg(time.Now(), "inbound"))
	f.f.importAll(t)
	expectEvent(t, frames, "dirty")
	list, err := f.f.s.Threads(context.Background(), f.f.reader, f.f.src.InboxID, "inbox", "", 10)
	must(t, err)
	if len(list.Items) != 1 {
		t.Fatal("notification preceded canonical commit")
	}
	// Duplicate ingestion changes neither list revision nor notifications.
	f.f.importAll(t)
	select {
	case <-frames:
		t.Fatal("duplicate ingestion signaled a change")
	case <-time.After(600 * time.Millisecond):
	}
	// Reconnect provides a new dirty hint even without another provider event.
	response.Body.Close()
	_, reconnected := f.open(t, f.f.src.InboxID, f.token)
	expectEvent(t, reconnected, "dirty")
}

func TestPostgresMailEventsRecheckAuthorityAndMFA(t *testing.T) {
	for _, change := range []string{"membership", "session", "inactive", "mfa"} {
		t.Run(change, func(t *testing.T) {
			f := eventSetup(t)
			_, frames := f.open(t, f.f.src.InboxID, f.token)
			expectEvent(t, frames, "dirty")
			switch change {
			case "membership":
				exec(t, f.f.s, `DELETE FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, f.f.src.InboxID, f.f.reader)
			case "session":
				exec(t, f.f.s, `UPDATE sessions SET revoked_at=now()`)
			case "inactive":
				exec(t, f.f.s, `UPDATE inboxes SET active=false WHERE id=$1::uuid`, f.f.src.InboxID)
			case "mfa":
				exec(t, f.f.s, `UPDATE installation_state SET totp_required=true`)
			}
			f.changes.notify(f.f.src.InboxID)
			expectEvent(t, frames, "unavailable")
			select {
			case _, ok := <-frames:
				if ok {
					t.Fatal("stream continued after authority loss")
				}
			case <-time.After(time.Second):
				t.Fatal("revoked stream remained open")
			}
		})
	}
	f := eventSetup(t)
	if response, _ := f.open(t, f.f.src.InboxID, ""); response.StatusCode != 401 {
		t.Fatal("anonymous stream accepted")
	}
	if response, _ := f.open(t, newID(), f.token); response.StatusCode != 404 {
		t.Fatal("foreign inbox accepted")
	}
}

func TestPostgresMailEventsOutliveOrdinaryTimeoutAndHeartbeatRevocation(t *testing.T) {
	f := eventSetup(t)
	_, frames := f.open(t, f.f.src.InboxID, f.token)
	expectEvent(t, frames, "dirty")
	// Two heartbeats exceed both the ordinary server timeout and Protect's 8s
	// request budget. The long stream has its own bounded writes and lifetime.
	for n := 0; n < 2; n++ {
		select {
		case event := <-frames:
			if event != "heartbeat" {
				t.Fatal(event)
			}
		case <-time.After(6 * time.Second):
			t.Fatal("heartbeat cut off by ordinary timeout")
		}
	}
	exec(t, f.f.s, `UPDATE sessions SET expires_at=now()-interval '1 second'`)
	select {
	case event := <-frames:
		if event != "unavailable" {
			t.Fatal(event)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("heartbeat failed to detect expired session")
	}
}

func TestMailChangesAreBoundedCoalescedAndInboxScoped(t *testing.T) {
	c := NewChanges()
	sub, release := c.subscribe("reader", "inbox")
	defer release()
	c.notify("foreign")
	select {
	case <-sub.wake:
		t.Fatal("foreign inbox signaled")
	default:
	}
	for n := 0; n < 1000; n++ {
		c.notify("inbox")
	}
	if len(sub.wake) != 1 {
		t.Fatal("events not coalesced")
	}
	for n := 0; n < 7; n++ {
		_, cleanup := c.subscribe("reader", "inbox")
		defer cleanup()
	}
	if sub, _ := c.subscribe("reader", "inbox"); sub != nil {
		t.Fatal("per-user stream limit absent")
	}
}
