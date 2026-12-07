package auth

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	remote "roostmail/backend/internal/integrations/resend"
	"roostmail/backend/internal/notifications"
)

type notificationSender func(context.Context, string, string, remote.Email) (string, error)

type notificationSource struct {
	from     string
	disabled bool
}

func (s notificationSource) AcquireNotification(context.Context, int64, int64) (notifications.Delivery, error) {
	if s.disabled {
		return notifications.Delivery{}, &notifications.SourceError{Code: "notification_sender_changed"}
	}
	return notifications.Delivery{From: s.from, Key: "re_fixture_secret", Generation: 1}, nil
}
func (s notificationSource) ReleaseNotification(context.Context, notifications.Delivery) error {
	return nil
}
func (f *fixture) enableNotificationFixture() {
	cid, did := newID(), newID()
	f.exec(`INSERT INTO provider_connections(id,provider,name,status) VALUES($1::uuid,'resend','Fixture','disconnected')`, cid)
	f.exec(`INSERT INTO resend_sender_domains(id,connection_id,provider_id,name,region,snapshot) VALUES($1::uuid,$2::uuid,$1,'example.test','sa-east-1','{}')`, did, cid)
	f.exec(`UPDATE notification_sender_settings SET enabled=true,connection_id=$1::uuid,domain_id=$2::uuid,local_part='security'`, cid, did)
}

func (f notificationSender) SendNotification(ctx context.Context, d notifications.Delivery, id string, email remote.Email) (string, error) {
	return f(ctx, d.Key, id, email)
}

func TestIntegrationLoginNotifications(t *testing.T) {
	f := newFixtureAt(t, 28)
	b := f.browser()
	user := b.setup("notices@example.test")
	f.enableNotificationFixture()
	count := func(want int) {
		t.Helper()
		if got := f.count(`SELECT count(*) FROM login_notifications`); got != want {
			t.Fatalf("notifications %d, want %d", got, want)
		}
	}
	count(0)
	if b.login(user.Email, "incorrect password") != 401 {
		t.Fatal("bad login accepted")
	}
	count(0)
	u, _ := url.Parse(f.server.URL)
	b.client.Jar.SetCookies(u, []*http.Cookie{{Name: "roostmail-locale", Value: "pt-BR", Path: "/"}})
	if b.login(user.Email, testPassword) != 200 {
		t.Fatal("login rejected")
	}
	count(1)
	if f.count(`SELECT count(*) FROM login_notifications n JOIN login_attempts a ON n.audit_id=a.id WHERE n.locale='pt-BR' AND n.recipient=$1 AND a.outcome='success' AND a.reason_code='password_verified'`, user.Email) != 1 {
		t.Fatal("incorrect notification event")
	}
	b.request("GET", "/auth/context", nil, false)
	count(1)
	secret, codes := b.enroll()
	count(1) // Optional enrollment rotates an existing session.
	pending := f.browser()
	pending.client.Jar.SetCookies(u, []*http.Cookie{{Name: "roostmail-locale", Value: "pt-BR", Path: "/"}})
	if pending.login(user.Email, testPassword) != 200 {
		t.Fatal("password rejected")
	}
	count(1)
	// MFA preserves the sign-in's locale even if the browser changes it.
	pending.client.Jar.SetCookies(u, []*http.Cookie{{Name: "roostmail-locale", Value: "en", Path: "/"}})
	if pending.mfaCode("invalid") != 400 {
		t.Fatal("invalid proof accepted")
	}
	count(1)
	if pending.mfaCode(codes[0]) != 200 {
		t.Fatal("valid proof rejected")
	}
	count(2)
	if f.count(`SELECT count(*) FROM login_notifications n JOIN login_attempts a ON n.audit_id=a.id WHERE n.locale='pt-BR' AND a.reason_code='mfa_recovery_used'`) != 1 {
		t.Fatal("pending sign-in locale was lost")
	}
	if pending.mfaCode(codes[0]) != 400 {
		t.Fatal("completed verification replay accepted")
	}
	count(2)
	regular := f.browser()
	if regular.login(user.Email, testPassword) != 200 || regular.mfaCode(totpCode(secret, time.Now().Unix()/30+1, 6)) != 200 {
		t.Fatal("regular TOTP sign-in failed")
	}
	count(3)
	link, _, err := CreateRecovery(context.Background(), f.db, user.Email)
	if err != nil {
		t.Fatal(err)
	}
	reset := f.browser()
	status, _ := reset.post("/auth/reset-password", map[string]any{"token": link, "password": testPassword})
	if status != 200 || reset.mfaCode(codes[1]) != 200 {
		t.Fatal("password recovery proof failed")
	}
	count(3)
	status, _ = reset.post("/auth/change-password", map[string]any{"current_password": testPassword, "password": nextPassword})
	if status != 200 {
		t.Fatal("password change failed")
	}
	count(3)

	// Required enrollment completes a genuine sign-in; account setup did not.
	memberID := newID()
	hash, err := f.h.passwords.hash(context.Background(), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO users(id,name,email,password_hash,role) VALUES($1::uuid,'Member','member-notices@example.test',$2,'member')`, memberID, hash)
	f.exec(`UPDATE installation_state SET totp_required=true`)
	member := f.browser()
	if member.login("member-notices@example.test", testPassword) != 200 {
		t.Fatal("required login rejected")
	}
	count(3)
	member.enroll()
	count(4)

	// Queue and authentication commit together; a broken enqueue cannot leave
	// an unaudited/unnotified successful login behind.
	f.exec(`UPDATE installation_state SET totp_required=false`)
	before := f.count(`SELECT count(*) FROM sessions`)
	f.exec(`CREATE FUNCTION reject_notice() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture'; END $$`)
	f.exec(`CREATE TRIGGER reject_notice BEFORE INSERT ON login_notifications FOR EACH ROW EXECUTE FUNCTION reject_notice()`)
	plainID := newID()
	f.exec(`INSERT INTO users(id,name,email,password_hash,role) VALUES($1::uuid,'Plain','plain-notices@example.test',$2,'member')`, plainID, hash)
	if f.browser().login("plain-notices@example.test", testPassword) != 503 {
		t.Fatal("queue failure did not roll back login")
	}
	if f.count(`SELECT count(*) FROM sessions`) != before {
		t.Fatal("partial login committed")
	}
	count(4)
}

func TestIntegrationNotificationDeliveryRecovery(t *testing.T) {
	f := newFixtureAt(t, 28)
	b := f.browser()
	user := b.setup("delivery@example.test")
	f.enableNotificationFixture()
	if b.login(user.Email, testPassword) != 200 {
		t.Fatal("login rejected")
	}
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	var keyID string
	var first remote.Email
	calls := 0
	sender := notificationSender(func(_ context.Context, key, id string, m remote.Email) (string, error) {
		calls++
		if key != "re_fixture_secret" {
			t.Fatal("wrong credential")
		}
		if calls == 1 {
			keyID = id
			first = m
			return "", &remote.Error{Code: "provider_throttled", Status: 429, RetryAfter: 2 * time.Minute}
		}
		if id != keyID || !reflect.DeepEqual(first, m) {
			t.Fatal("retry payload/key changed")
		}
		return "accepted-id", nil
	})
	service := notifications.New(f.db, sender, notificationSource{from: "security@example.test"}, "https://app.example.test", logger)
	if ok, err := service.ProcessOne(ctx); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if f.count(`SELECT count(*) FROM login_notifications WHERE state='queued' AND available_at>CURRENT_TIMESTAMP+INTERVAL '110 seconds'`) != 1 {
		t.Fatal("provider retry-after lost")
	}
	f.exec(`UPDATE login_notifications SET available_at=CURRENT_TIMESTAMP`)
	// Settings/deploy changes cannot change an already submitted request.
	service = notifications.New(f.db, sender, notificationSource{from: "changed@example.test"}, "https://changed.example.test", logger)
	if ok, err := service.ProcessOne(ctx); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if f.count(`SELECT count(*) FROM login_notifications WHERE state='sent' AND attempts=2 AND provider_id='accepted-id'`) != 1 {
		t.Fatal("acceptance not saved")
	}
	if ok, err := service.ProcessOne(ctx); err != nil || ok || calls != 2 {
		t.Fatal("completed notice resent")
	}
	payload, _ := json.Marshal(first)
	for _, secret := range []string{testPassword, b.cookie(), "re_fixture_secret"} {
		if strings.Contains(string(payload), secret) {
			t.Fatal("secret in notice")
		}
	}

	// Worker failure after provider acceptance keeps the original request.
	f.exec(`UPDATE login_notifications SET state='running',attempts=1,lease_token=$1::uuid,lease_until=CURRENT_TIMESTAMP-INTERVAL '1 second'`, newID())
	if ok, err := service.ProcessOne(ctx); err != nil || !ok {
		t.Fatal("lease not reclaimed", ok, err)
	}

	t.Run("concurrent claims and stale completion", func(t *testing.T) {
		f.exec(`UPDATE login_notifications SET state='queued',attempts=0,available_at=CURRENT_TIMESTAMP`)
		entered, release := make(chan struct{}), make(chan struct{})
		blocking := notificationSender(func(context.Context, string, string, remote.Email) (string, error) {
			close(entered)
			<-release
			return "stale-id", nil
		})
		worker := notifications.New(f.db, blocking, notificationSource{from: "security@example.test"}, "https://app.example.test", logger)
		var wg sync.WaitGroup
		wg.Add(1)
		var workErr error
		go func() { defer wg.Done(); _, workErr = worker.ProcessOne(ctx) }()
		<-entered
		if ok, err := service.ProcessOne(ctx); err != nil || ok {
			t.Error("active lease claimed twice", ok, err)
		}
		// A superseded owner cannot mark another worker's lease as sent.
		f.exec(`UPDATE login_notifications SET lease_token=$1::uuid`, newID())
		close(release)
		wg.Wait()
		if workErr != nil || f.count(`SELECT count(*) FROM login_notifications WHERE state='running'`) != 1 {
			t.Fatal("stale worker finalized", workErr)
		}
	})

	t.Run("terminal states and disabled delivery", func(t *testing.T) {
		reset := func() {
			f.exec(`UPDATE login_notifications SET state='queued',attempts=0,created_at=CURRENT_TIMESTAMP,available_at=CURRENT_TIMESTAMP,lease_until=NULL`)
		}
		denied := notificationSender(func(context.Context, string, string, remote.Email) (string, error) {
			return "", &remote.Error{Code: "provider_credentials", Status: 401}
		})
		worker := notifications.New(f.db, denied, notificationSource{from: "security@example.test"}, "https://app.example.test", logger)
		reset()
		if _, err := worker.ProcessOne(ctx); err != nil {
			t.Fatal(err)
		}
		if f.count(`SELECT count(*) FROM login_notifications WHERE state='failed' AND error_code='provider_credentials'`) != 1 {
			t.Fatal("permanent failure retried")
		}
		reset()
		disabled := notifications.New(f.db, sender, notificationSource{disabled: true}, "https://app.example.test", logger)
		if ok, err := disabled.ProcessOne(ctx); err != nil || !ok {
			t.Fatal("disabled configuration was not cancelled")
		}
		reset()
		f.exec(`UPDATE login_notifications SET created_at=CURRENT_TIMESTAMP-INTERVAL '24 hours'`)
		worker.ProcessOne(ctx)
		if f.count(`SELECT count(*) FROM login_notifications WHERE state='expired'`) != 1 {
			t.Fatal("expired notice sent")
		}
		reset()
		f.exec(`UPDATE users SET active=false WHERE id=$1::uuid`, user.ID)
		worker.ProcessOne(ctx)
		if f.count(`SELECT count(*) FROM login_notifications WHERE state='cancelled'`) != 1 {
			t.Fatal("inactive account notified")
		}
		f.exec(`UPDATE users SET active=true WHERE id=$1::uuid`, user.ID)
		reset()
		f.exec(`UPDATE login_notifications SET state='running',attempts=6,lease_until=CURRENT_TIMESTAMP-INTERVAL '1 second'`)
		worker.ProcessOne(ctx)
		if f.count(`SELECT count(*) FROM login_notifications WHERE state='failed' AND error_code='attempts_exhausted'`) != 1 {
			t.Fatal("exhausted lease retried")
		}
	})
}
