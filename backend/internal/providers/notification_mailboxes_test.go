package providers

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"io"
	"io/fs"
	"log/slog"
	"roostmail/backend/db"
	"strings"
	"testing"

	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/notifications"
)

func mailboxNotice(t *testing.T, s *Service, actor string, version int64) string {
	t.Helper()
	ctx := context.Background()
	var aid int64
	if err := s.db.QueryRow(ctx, `INSERT INTO login_attempts(user_id,attempted_email,user_agent,outcome,reason_code,request_id) VALUES($1::uuid,'owner@example.test','Chrome/','success','password_verified',$2::uuid) RETURNING id`, actor, id()).Scan(&aid); err != nil {
		t.Fatal(err)
	}
	nid := id()
	if _, err := s.db.Exec(ctx, `INSERT INTO login_notifications(id,user_id,audit_id,recipient,locale,sender_version) VALUES($1::uuid,$2::uuid,$3,'owner@example.test','en',$4)`, nid, actor, aid, version); err != nil {
		t.Fatal(err)
	}
	return nid
}
func mailboxNoticeFixture(t *testing.T) (*Service, *hostingerFixture, string, Connection, Binding) {
	t.Helper()
	s, f, actor := hostingerSetup(t)
	c := hostingerConnection(t, s, actor, "one")
	runHostinger(t, s, "discovery")
	return s, f, actor, c, sourceFor(t, s, c.ID)
}
func TestPostgresNotificationMailboxSender(t *testing.T) {
	s, f, actor, c, b := mailboxNoticeFixture(t)
	ctx := context.Background()
	list, err := s.NotificationMailboxes(ctx, actor, c.ID, "")
	if err != nil || len(list.Items) != 1 || list.Items[0].SourceID != b.SourceID || list.Items[0].Address != "support@example.test" {
		t.Fatal(list, err)
	}
	in := NotificationSettingsInput{Enabled: true, ConnectionID: c.ID, SourceID: b.SourceID, Version: 1}
	if _, err = s.SaveNotificationSettings(ctx, seed(t, s, "member"), in); !errors.Is(err, errCode("forbidden")) {
		t.Fatal(err)
	}
	if _, err = s.NotificationMailboxes(ctx, seed(t, s, "member"), c.ID, ""); !errors.Is(err, errCode("forbidden")) {
		t.Fatal(err)
	}
	other := hostingerConnection(t, s, actor, "two")
	runHostinger(t, s, "discovery")
	bad := in
	bad.ConnectionID = other.ID
	if _, err = s.SaveNotificationSettings(ctx, actor, bad); !errors.Is(err, errCode("notification_sender_unavailable")) {
		t.Fatal("cross-connection source accepted", err)
	}
	bad = in
	bad.LocalPart = "arbitrary"
	if _, err = s.SaveNotificationSettings(ctx, actor, bad); !errors.Is(err, errCode("notification_sender_invalid")) {
		t.Fatal("arbitrary sender accepted", err)
	}
	// A cached mailbox cannot bypass the exact connection's current remote scope.
	f.boxes["one"] = []host.Mailbox{}
	if _, err = s.SaveNotificationSettings(ctx, actor, in); !errors.Is(err, errCode("notification_sender_unavailable")) {
		t.Fatal("revoked mailbox accepted", err)
	}
	f.boxes["one"] = []host.Mailbox{{ResourceID: "ACone", Address: "support@example.test"}}
	settings, err := s.SaveNotificationSettings(ctx, actor, in)
	if err != nil || !settings.Ready || settings.SourceID != b.SourceID || settings.FromAddress != "support@example.test" || settings.DomainID != "" {
		t.Fatal(settings, err)
	}
	if countSQL(t, s, `SELECT count(*) FROM resend_sender_domains`) != 0 {
		t.Fatal("Hostinger required Resend")
	}
	d, err := s.AcquireNotification(ctx, settings.Version, 0)
	if err != nil || d.Provider != "hostinger" || d.MailboxID != "ACone" || d.Key != "one" || !d.NonIdempotent {
		t.Fatal(d.Provider, err)
	}
	if err = s.Disconnect(ctx, actor, c.ID); !errors.Is(err, errCode("provider_busy")) {
		t.Fatal("dispatch raced disconnect", err)
	}
	if err = s.ReleaseNotification(ctx, d); err != nil {
		t.Fatal(err)
	}
	nid := mailboxNotice(t, s, actor, settings.Version)
	worker := notifications.New(s.db, s, s, "https://app.example.test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if ok, err := worker.ProcessOne(ctx); err != nil || !ok || f.sends != 1 {
		t.Fatal(ok, err, f.sends)
	}
	if f.lastSend.To[0] != "owner@example.test" || f.lastSend.Subject != "New sign-in to RoostMail" || !strings.Contains(f.lastSend.HTML, "RoostMail") {
		t.Fatal("incorrect automatic email")
	}
	if countSQL(t, s, `SELECT count(*) FROM login_notifications WHERE id=$1::uuid AND state='sent' AND dispatch_started`, nid) != 1 {
		t.Fatal("acceptance not persisted")
	}
	_, err = s.db.Exec(ctx, `UPDATE inboxes SET active=false WHERE id=$1::uuid`, b.InboxID)
	if err != nil {
		t.Fatal(err)
	}
	current, err := s.NotificationSettings(ctx)
	if err != nil || current.Ready {
		t.Fatal("inactive sender ready", err)
	}
	list, err = s.NotificationMailboxes(ctx, actor, c.ID, "")
	if err != nil || len(list.Items) != 0 {
		t.Fatal("inactive sender listed", err)
	}
	if _, err = s.AcquireNotification(ctx, settings.Version, 0); err == nil {
		t.Fatal("inactive sender acquired")
	}
	_, err = s.db.Exec(ctx, `UPDATE inboxes SET active=true WHERE id=$1::uuid`, b.InboxID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.Exec(ctx, `UPDATE mail_sources SET generation=generation+1 WHERE id=$1::uuid`, b.SourceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.AcquireNotification(ctx, settings.Version, 0); err == nil {
		t.Fatal("changed mailbox generation acquired")
	}
}

func TestPostgresNotificationMailboxUncertainNeverResends(t *testing.T) {
	for _, mode := range []string{"timeout", "server", "malformed", "crash"} {
		t.Run(mode, func(t *testing.T) {
			s, f, actor, c, b := mailboxNoticeFixture(t)
			ctx := context.Background()
			settings, err := s.SaveNotificationSettings(ctx, actor, NotificationSettingsInput{Enabled: true, ConnectionID: c.ID, SourceID: b.SourceID, Version: 1})
			if err != nil {
				t.Fatal(err)
			}
			nid := mailboxNotice(t, s, actor, settings.Version)
			wantCalls := 1
			if mode == "crash" {
				wantCalls = 0
				_, err = s.db.Exec(ctx, `UPDATE login_notifications SET dispatch_started=true,state='running',attempts=1,lease_token=$2::uuid,lease_until=now()-interval '1 second' WHERE id=$1::uuid`, nid, id())
				if err != nil {
					t.Fatal(err)
				}
			} else {
				f.sendMode = mode
			}
			worker := notifications.New(s.db, s, s, "https://app.example.test", slog.New(slog.NewTextHandler(io.Discard, nil)))
			if ok, err := worker.ProcessOne(ctx); err != nil || !ok {
				t.Fatal(ok, err)
			}
			if f.sends != wantCalls || countSQL(t, s, `SELECT count(*) FROM login_notifications WHERE id=$1::uuid AND state='failed' AND error_code='notification_send_uncertain'`, nid) != 1 {
				t.Fatal("uncertainty not retained", f.sends)
			}
			_, err = s.db.Exec(ctx, `UPDATE login_notifications SET state='queued',available_at=now() WHERE id=$1::uuid`, nid)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = worker.ProcessOne(ctx); err != nil || f.sends != wantCalls {
				t.Fatal("uncertain send repeated", f.sends, err)
			}
		})
	}
}

func TestPostgresNotificationSenderMigration(t *testing.T) {
	for _, provider := range []string{"resend", "hostinger"} {
		t.Run(provider, func(t *testing.T) {
			ctx := context.Background()
			var s *Service
			var actor string
			var in NotificationSettingsInput
			if provider == "resend" {
				var c Connection
				var d Domain
				s, _, actor, c, d = notificationFixture(t)
				in = NotificationSettingsInput{Enabled: true, ConnectionID: c.ID, DomainID: d.ID, LocalPart: "security", Version: 1}
			} else {
				var c Connection
				var b Binding
				s, _, actor, c, b = mailboxNoticeFixture(t)
				in = NotificationSettingsInput{Enabled: true, ConnectionID: c.ID, SourceID: b.SourceID, Version: 1}
			}
			saved, err := s.SaveNotificationSettings(ctx, actor, in)
			if err != nil {
				t.Fatal(err)
			}
			nid := mailboxNotice(t, s, actor, saved.Version)
			sqlDB := stdlib.OpenDB(*s.db.Config().ConnConfig)
			defer sqlDB.Close()
			migrations, err := fs.Sub(db.Migrations, "migrations")
			if err != nil {
				t.Fatal(err)
			}
			migrator, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations, goose.WithDisableGlobalRegistry(true))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = migrator.DownTo(ctx, 27); err != nil {
				t.Fatal(err)
			}
			if _, err = migrator.Up(ctx); err != nil {
				t.Fatal(err)
			}
			if _, err = migrator.Up(ctx); err != nil {
				t.Fatal(err)
			}
			current, err := s.NotificationSettings(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if provider == "resend" {
				if !current.Ready || current.FromAddress != saved.FromAddress || current.Version != saved.Version || countSQL(t, s, `SELECT count(*) FROM login_notifications WHERE id=$1::uuid AND state='queued'`, nid) != 1 {
					t.Fatal("Resend settings/work not preserved")
				}
			} else if current.Enabled || countSQL(t, s, `SELECT count(*) FROM login_notifications WHERE id=$1::uuid AND state='cancelled'`, nid) != 1 {
				t.Fatal("downgraded mailbox sender remained enabled")
			}
		})
	}
}
