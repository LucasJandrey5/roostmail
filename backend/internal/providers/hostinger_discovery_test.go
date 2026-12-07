package providers

import (
	"context"
	"testing"
	"time"

	host "roostmail/backend/internal/integrations/hostinger"
)

func TestHostingerManualCheckDiscoversNewMailbox(t *testing.T) {
	s, remote, admin := hostingerSetup(t)
	ctx := context.Background()
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	remote.mu.Lock()
	remote.boxes["one"] = append(remote.boxes["one"], host.Mailbox{ResourceID: "ACnew", Address: "new@example.test"})
	remote.mu.Unlock()
	listener, err := s.db.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Release()
	if _, err = listener.Exec(ctx, `LISTEN roostmail_hostinger_wake`); err != nil {
		t.Fatal(err)
	}
	if err = s.Check(ctx, seed(t, s, "member"), c.ID); safeCode(err) != "forbidden" {
		t.Fatal("member requested discovery", err)
	}
	if err = s.Check(ctx, admin, c.ID); err != nil {
		t.Fatal(err)
	}
	wakeCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, err = listener.Conn().WaitForNotification(wakeCtx); err != nil {
		t.Fatal("manual check did not wake worker", err)
	}
	summary, err := s.HostingerSummary(ctx, c.ID)
	if err != nil || summary.DiscoveryState != "pending" || len(summary.Mailboxes) != 1 {
		t.Fatal("check must queue real discovery", summary, err)
	}
	// Another request during an active scan keeps the claim and requests one follow-up.
	lease := id()
	if _, err = s.db.Exec(ctx, `UPDATE hostinger_jobs SET lease_token=$2::uuid,lease_until=now()+interval '1 minute' WHERE connection_id=$1::uuid AND source_id IS NULL`, c.ID, lease); err != nil {
		t.Fatal(err)
	}
	if err = s.Check(ctx, admin, c.ID); err != nil {
		t.Fatal(err)
	}
	if countSQL(t, s, `SELECT count(*) FROM hostinger_jobs WHERE connection_id=$1::uuid AND source_id IS NULL AND lease_token=$2::uuid AND requested=2`, c.ID, lease) != 1 {
		t.Fatal("manual check replaced claim or duplicated job")
	}
	if _, err = s.db.Exec(ctx, `UPDATE hostinger_jobs SET lease_until=now()-interval '1 second' WHERE connection_id=$1::uuid AND source_id IS NULL`, c.ID); err != nil {
		t.Fatal(err)
	}
	runHostinger(t, s, "discovery")
	summary, err = s.HostingerSummary(ctx, c.ID)
	if err != nil || summary.DiscoveryState != "complete" || len(summary.Mailboxes) != 2 {
		t.Fatal("new mailbox was not discovered", summary, err)
	}
	before := countSQL(t, s, `SELECT requested::int FROM hostinger_jobs WHERE connection_id=$1::uuid AND source_id IS NULL`, c.ID)
	remote.mu.Lock()
	remote.revoked = true
	remote.mu.Unlock()
	if err = s.Check(ctx, admin, c.ID); err == nil {
		t.Fatal("revoked token accepted")
	}
	if countSQL(t, s, `SELECT requested::int FROM hostinger_jobs WHERE connection_id=$1::uuid AND source_id IS NULL`, c.ID) != before {
		t.Fatal("failed credential check queued discovery")
	}
	if err = s.Disconnect(ctx, admin, c.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.Check(ctx, admin, c.ID); safeCode(err) != "provider_disconnected" {
		t.Fatal("disconnected check", err)
	}
	summary, err = s.HostingerSummary(ctx, c.ID)
	if err != nil || summary.DiscoveryState != "paused" {
		t.Fatal("disconnected summary", summary, err)
	}
}
