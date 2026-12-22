package providers

import (
	"context"
	"roostmail/backend/internal/mail"
	"testing"
	"time"
)

func TestManualRefreshAuthorityCoalescingAndCompletion(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	c := hostingerConnection(t, s, admin, "one")
	d := hostingerConnection(t, s, admin, "two")
	runHostinger(t, s, "discovery")
	a, b := sourceFor(t, s, c.ID), sourceFor(t, s, d.ID)
	m := mail.NewService(s.db, s.key)
	reader := seed(t, s, "member")
	if _, e := m.RefreshInbox(ctx, reader, a.InboxID); e == nil {
		t.Fatal("unassigned reader accepted")
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO inbox_memberships(inbox_id,user_id,can_send) VALUES ($1,$2,false),($3,$2,false)`, a.InboxID, reader, b.InboxID); err != nil {
		t.Fatal(err)
	}
	listen, err := s.db.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer listen.Release()
	if _, err = listen.Exec(ctx, "LISTEN roostmail_hostinger_wake"); err != nil {
		t.Fatal(err)
	}
	f.messages["ACone/INBOX"][1] = hostingerRaw(1)
	result, err := m.RefreshInbox(ctx, reader, a.InboxID)
	if err != nil || result.Revision != "1" || result.State != "queued" || result.Completed != "0" {
		t.Fatal(result, err)
	}
	wait, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, e := listen.Conn().WaitForNotification(wait); e != nil {
		t.Fatal(e)
	}
	if other, e := m.RefreshInbox(ctx, admin, a.InboxID); e != nil || other.Revision != result.Revision {
		t.Fatal("did not coalesce", e)
	}
	if _, e := m.RefreshInbox(ctx, reader, b.InboxID); e == nil || e.Error() != "mail_refresh_limited" {
		t.Fatal("missing user limit", e)
	}
	if _, e := s.db.Exec(ctx, `DELETE FROM inbox_memberships WHERE user_id=$1`, reader); e != nil {
		t.Fatal(e)
	}
	if _, e := m.RefreshInbox(ctx, reader, a.InboxID); e == nil {
		t.Fatal("revoked access accepted")
	}
	if _, e := m.Status(ctx, reader, a.InboxID); e == nil {
		t.Fatal("revoked status")
	}
	if _, e := s.ProcessHostingerOne(ctx, "receiving", ""); e != nil {
		t.Fatal(e)
	}
	status, e := m.Status(ctx, admin, a.InboxID)
	if e != nil {
		t.Fatal(e)
	}
	check := status.Hostinger.Check
	if check == nil || check.Scope != result.Scope || check.Completed != "1" || check.CheckedAt == nil || status.Hostinger.LastReconciled != nil || status.Hostinger.Capture.Converting != 1 {
		t.Fatal("incorrect completed check", check)
	}
	if _, e = m.RefreshInbox(ctx, admin, a.InboxID); e == nil || e.Error() != "mail_refresh_limited" {
		t.Fatal("mailbox limit", e)
	}
	if _, e = s.recordThrottle(ctx, hostingerJob{CID: d.ID, Generation: d.Generation}, time.Minute); e != nil {
		t.Fatal(e)
	}
	if delayed, e := m.RefreshInbox(ctx, admin, b.InboxID); e != nil || delayed.State != "delayed" || delayed.RetryAt == nil {
		t.Fatal("missing cooldown", e, delayed)
	}
	if _, e = s.db.Exec(ctx, `UPDATE inboxes SET active=false WHERE id=$1`, b.InboxID); e != nil {
		t.Fatal(e)
	}
	if _, e = m.RefreshInbox(ctx, admin, b.InboxID); e == nil {
		t.Fatal("inactive mailbox accepted")
	}
	if _, e = s.db.Exec(ctx, `UPDATE provider_connections SET generation=generation+1 WHERE id=$1`, c.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = m.RefreshInbox(ctx, admin, a.InboxID); e == nil {
		t.Fatal("stale source accepted")
	}
}
