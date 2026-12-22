package providers

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestHostingerHintCoalescingAndPollDeadline(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	f.messages["ACone/INBOX"][1] = hostingerRaw(1)
	for n := 0; n < 15; n++ {
		runHostinger(t, s, "receiving")
		if countSQL(t, s, `SELECT count(*) FROM hostinger_jobs WHERE kind='receiving' AND due_at>now()`) == 1 {
			break
		}
	}
	p := &hostingerPerformanceTransport{next: f}
	s.hostinger.HTTP.Transport = p
	if _, err := s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1 WHERE kind='receiving';UPDATE hostinger_jobs SET requested=requested+1 WHERE kind='receiving'`); err != nil {
		t.Fatal(err)
	}
	if worked, err := s.ProcessHostingerOne(ctx, "receiving", ""); !worked || err != nil {
		t.Fatal(err)
	}
	if p.calls.Load() != 1 || p.sources.Load() != 0 || countSQL(t, s, `SELECT count(*) FROM hostinger_jobs WHERE kind='receiving' AND check_done=2 AND due_at>now() AND check_cursor IS NULL`) != 1 {
		t.Fatal("re-read known mail or reset poll", p.calls.Load(), p.sources.Load())
	}
	// A hint racing with an already issued listing must lead to a newer check.
	s.hostinger.HTTP.Transport = transportFuncHostinger(func(r *http.Request) (*http.Response, error) {
		res, e := p.RoundTrip(r)
		if strings.HasSuffix(r.URL.Path, "/messages") && p.calls.Load() == 2 {
			f.messages["ACone/INBOX"][2] = hostingerRaw(2)
			if _, err := s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1 WHERE kind='receiving'`); err != nil {
				return nil, err
			}
		}
		return res, e
	})
	if _, err := s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1 WHERE kind='receiving'`); err != nil {
		t.Fatal(err)
	}
	for n := 3; n <= 4; n++ {
		if worked, err := s.ProcessHostingerOne(ctx, "receiving", ""); !worked || err != nil {
			t.Fatal(err)
		}
		if countSQL(t, s, `SELECT check_done FROM hostinger_jobs WHERE kind='receiving'`) != n {
			t.Fatal("wrong check acknowledged", n)
		}
	}
	runHostinger(t, s, "content")
	if p.sources.Load() != 1 || countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 2 {
		t.Fatal("missing new mail or duplicate fetch")
	}
}

func TestHostingerCooldownIsolatesConnection(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	blocked := hostingerConnection(t, s, admin, "one")
	hostingerConnection(t, s, admin, "two")
	runHostinger(t, s, "discovery")
	f.messages["ACtwo/INBOX"][3] = hostingerRaw(3)
	j := hostingerJob{CID: blocked.ID, Generation: 1}
	delay, err := s.recordThrottle(ctx, j, time.Minute)
	if err != nil || delay < time.Minute {
		t.Fatal(delay, err)
	}
	if _, err = s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1 WHERE kind='receiving'`); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		if _, err = s.ProcessHostingerOne(ctx, "receiving", ""); err != nil {
			t.Fatal(err)
		}
	}
	if countSQL(t, s, `SELECT count(*) FROM hostinger_jobs WHERE kind='receiving' AND check_done=1 AND connection_id<>$1`, j.CID) != 1 || countSQL(t, s, `SELECT count(*) FROM mail_capture_items WHERE raw_id IS NOT NULL`) != 1 {
		t.Fatal("healthy mailbox blocked")
	}
	if _, err = s.db.Exec(ctx, `UPDATE hostinger_connections SET cooldown_until=now()-interval '1 second' WHERE connection_id=$1`, j.CID); err != nil {
		t.Fatal(err)
	}
	if d, e := s.recordThrottle(ctx, j, time.Minute); e != nil || d < 2*time.Minute {
		t.Fatal(d, e)
	}
}

// Reproduce the opposing history/content wake-up order without waiting for
// PostgreSQL to abort a real deadlock. A blocked history step must leave its
// job row available to the converter holding the source lock.
func TestHostingerSourceLockPrecedesHistoryJob(t *testing.T) {
	s, _, admin := hostingerSetup(t)
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	j := hostingerJob{SID: b.SourceID, Token: id()}
	if err := s.db.QueryRow(ctx, `UPDATE hostinger_jobs SET lease_token=$2,lease_until=now()+interval '90 seconds'
 WHERE source_id=$1 AND kind='history' RETURNING id::text,generation,source_generation`, j.SID, j.Token).Scan(&j.ID, &j.Generation, &j.SourceGeneration); err != nil {
		t.Fatal(err)
	}
	converter, err := s.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer converter.Rollback(context.Background())
	if _, err = converter.Exec(ctx, `SELECT 1 FROM mail_sources WHERE id=$1 FOR UPDATE`, j.SID); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pid := int(tx.Conn().PgConn().PID())
	done := make(chan error, 1)
	go func() {
		e := s.captureFence(ctx, tx, j)
		_ = tx.Rollback(context.Background())
		done <- e
	}()
	for {
		var waiting bool
		if err = converter.QueryRow(ctx, `SELECT pg_backend_pid()=ANY(pg_blocking_pids($1))`, pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case e := <-done:
			t.Fatal("missing source lock", e)
		case <-time.After(5 * time.Millisecond):
		}
	}
	_, err = converter.Exec(ctx, `SELECT 1 FROM hostinger_jobs WHERE id=$1 FOR UPDATE NOWAIT`, j.ID)
	_ = converter.Rollback(ctx)
	if e := <-done; e != nil || err != nil {
		t.Fatal("inconsistent lock order", err, e)
	}
}
