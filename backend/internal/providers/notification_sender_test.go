package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	remote "roostmail/backend/internal/integrations/resend"
	"roostmail/backend/internal/notifications"
)

type noticeSender func(context.Context, string, string, remote.Email) (string, error)

func (f noticeSender) SendNotification(ctx context.Context, d notifications.Delivery, id string, m remote.Email) (string, error) {
	return f(ctx, d.Key, id, m)
}

func notificationFixture(t *testing.T) (*Service, *fakeTransport, string, Connection, Domain) {
	t.Helper()
	s, f, actor := fixture(t)
	c := save(t, s, actor, "re_notification_saved_key")
	domainFixture(f)
	domains, err := s.SenderDomains(context.Background(), actor, c.ID)
	if err != nil || len(domains.Items) != 1 {
		t.Fatal(domains, err)
	}
	domain := domains.Items[0]
	return s, f, actor, c, domain
}

func TestPostgresNotificationSenderSettingsAndLease(t *testing.T) {
	s, f, actor, c, d := notificationFixture(t)
	ctx := context.Background()
	initial, err := s.NotificationSettings(ctx)
	if err != nil || initial.Enabled || initial.Version != 1 {
		t.Fatal(initial, err)
	}
	in := NotificationSettingsInput{Enabled: true, ConnectionID: c.ID, DomainID: d.ID, LocalPart: "Security", Version: 1}
	before := len(f.calls)
	if _, err = s.SaveNotificationSettings(ctx, seed(t, s, "member"), in); !errors.Is(err, errCode("forbidden")) || len(f.calls) != before {
		t.Fatal("member reached provider", err)
	}
	for _, local := range []string{"", ".bad", "bad.", "bad..name", "bad@other.test", "bad\nBcc", strings.Repeat("x", 65)} {
		bad := in
		bad.LocalPart = local
		if _, err = s.SaveNotificationSettings(ctx, actor, bad); !errors.Is(err, errCode("notification_sender_invalid")) {
			t.Fatal("unsafe address accepted", local, err)
		}
	}
	other := save(t, s, actor, "re_notification_other_key")
	bad := in
	bad.ConnectionID = other.ID
	if _, err = s.SaveNotificationSettings(ctx, actor, bad); !errors.Is(err, errCode("provider_not_found")) {
		t.Fatal("cross-connection domain accepted", err)
	}
	remoteDomain := f.domains[d.ProviderID]
	remoteDomain.Status = "pending"
	remoteDomain.Records = nil
	f.domains[d.ProviderID] = remoteDomain
	if _, err = s.SaveNotificationSettings(ctx, actor, in); !errors.Is(err, errCode("notification_domain_not_ready")) {
		t.Fatal("unverified domain accepted", err)
	}
	remoteDomain.Status = "verified"
	f.domains[d.ProviderID] = remoteDomain
	settings, err := s.SaveNotificationSettings(ctx, actor, in)
	if err != nil || !settings.Enabled || !settings.Ready || settings.FromAddress != "security@example.test" || settings.Version != 2 {
		t.Fatal(settings, err)
	}
	raw, _ := json.Marshal(settings)
	if strings.Contains(string(raw), "re_notification") || strings.Contains(string(raw), "credential") {
		t.Fatal("credential exposed")
	}
	if f.createCalls != 0 {
		t.Fatal("sender configuration created a remote resource")
	}
	if _, err = s.SaveNotificationSettings(ctx, actor, in); !errors.Is(err, errCode("notification_settings_changed")) {
		t.Fatal("stale version overwrote settings", err)
	}
	delivery, err := s.AcquireNotification(ctx, settings.Version, 0)
	if err != nil || delivery.Key != "re_notification_saved_key" || delivery.Generation != c.Generation || !strings.Contains(delivery.From, "security@example.test") {
		t.Fatal("wrong delivery source", err)
	}
	if err = s.Disconnect(ctx, actor, c.ID); !errors.Is(err, errCode("provider_busy")) {
		t.Fatal("dispatch raced disconnect", err)
	}
	in.Version = settings.Version
	if _, err = s.SaveNotificationSettings(ctx, actor, in); !errors.Is(err, errCode("provider_busy")) {
		t.Fatal("dispatch raced settings update", err)
	}
	if _, err = s.AcquireNotification(ctx, settings.Version, 0); err == nil {
		t.Fatal("connection lease claimed twice")
	}
	if err = s.ReleaseNotification(ctx, delivery); err != nil {
		t.Fatal(err)
	}
	in.Enabled = false
	disabled, err := s.SaveNotificationSettings(ctx, actor, in)
	if err != nil || disabled.Enabled || disabled.Version != 3 {
		t.Fatal(disabled, err)
	}
	if _, err = s.AcquireNotification(ctx, settings.Version, 0); err == nil {
		t.Fatal("old configuration used")
	}
	in.Enabled = true
	in.Version = disabled.Version
	current, err := s.SaveNotificationSettings(ctx, actor, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveConnection(ctx, actor, c.ID, Resend, "Replaced", "re_notification_replacement_key"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AcquireNotification(ctx, current.Version, c.Generation); err == nil {
		t.Fatal("frozen job followed replaced credentials")
	}
	if err = s.Disconnect(ctx, actor, c.ID); err != nil {
		t.Fatal(err)
	}
	current, err = s.NotificationSettings(ctx)
	if err != nil || current.Ready || current.ErrorCode != "provider_disconnected" {
		t.Fatal("disconnect readiness", err)
	}
}

func TestPostgresNotificationDeliveryUsesSavedConnection(t *testing.T) {
	s, _, actor, c, d := notificationFixture(t)
	ctx := context.Background()
	settings, err := s.SaveNotificationSettings(ctx, actor, NotificationSettingsInput{Enabled: true, ConnectionID: c.ID, DomainID: d.ID, LocalPart: "alerts", Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	notice := func(version int64) string {
		t.Helper()
		var auditID int64
		err := s.db.QueryRow(ctx, `INSERT INTO login_attempts(user_id,attempted_email,user_agent,outcome,reason_code,request_id) VALUES($1::uuid,'owner@example.test','Chrome/','success','password_verified',$2::uuid) RETURNING id`, actor, id()).Scan(&auditID)
		if err != nil {
			t.Fatal(err)
		}
		nid := id()
		_, err = s.db.Exec(ctx, `INSERT INTO login_notifications(id,user_id,audit_id,recipient,locale,sender_version) VALUES($1::uuid,$2::uuid,$3,'owner@example.test','pt-BR',$4)`, nid, actor, auditID, version)
		if err != nil {
			t.Fatal(err)
		}
		return nid
	}
	nid := notice(settings.Version)
	calls := 0
	sender := noticeSender(func(_ context.Context, key, intent string, m remote.Email) (string, error) {
		calls++
		if key != "re_notification_saved_key" || intent != "login-notice/"+nid || !strings.Contains(m.From, "alerts@example.test") || m.Subject != "Novo acesso ao RoostMail" {
			t.Fatal("wrong credential/sender/locale")
		}
		return "accepted", nil
	})
	worker := notifications.New(s.db, sender, s, "https://app.example.test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if ok, err := worker.ProcessOne(ctx); err != nil || !ok || calls != 1 {
		t.Fatal("delivery failed", ok, err)
	}
	var lease bool
	if err = s.db.QueryRow(ctx, `SELECT mail_lease_token IS NOT NULL FROM provider_connections WHERE id=$1::uuid`, c.ID).Scan(&lease); err != nil || lease {
		t.Fatal("lease not released", err)
	}
	stale := notice(settings.Version - 1)
	if _, err := worker.ProcessOne(ctx); err != nil || calls != 1 {
		t.Fatal("stale configuration sent", err)
	}
	var state string
	if err = s.db.QueryRow(ctx, `SELECT state FROM login_notifications WHERE id=$1::uuid`, stale).Scan(&state); err != nil || state != "cancelled" {
		t.Fatal("old intent not cancelled", err)
	}
	notice(settings.Version)
	if _, err = s.SaveNotificationSettings(ctx, actor, NotificationSettingsInput{Enabled: false, Version: settings.Version}); err != nil {
		t.Fatal(err)
	}
	if ok, err := worker.ProcessOne(ctx); err != nil || ok || calls != 1 {
		t.Fatal("disabled notices sent", err)
	}
}
