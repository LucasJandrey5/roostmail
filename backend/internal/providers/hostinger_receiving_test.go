package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// A receiving job alone must drain bursts, without advancing the history job.
func TestHostingerReceivingDrainsBurstsWithoutHistory(t *testing.T) {
	for _, size := range []int{11, 101, 1001} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			s, f, admin := hostingerSetup(t)
			for uid := int64(1); uid <= int64(size); uid++ {
				f.messages["ACone/INBOX"][uid] = hostingerRaw(uid)
			}
			connection := hostingerConnection(t, s, admin, "one")
			runHostinger(t, s, "discovery")
			for step := 0; step < size+100 && countSQL(t, s, `SELECT count(*) FROM hostinger_receiving_boundaries`) == 0; step++ {
				runHostinger(t, s, "receiving")
			}
			if n := countSQL(t, s, `SELECT count(*) FROM mail_messages`); n != size {
				t.Fatalf("captured %d/%d", n, size)
			}
			if n := countSQL(t, s, `SELECT count(*) FROM mail_capture_items WHERE message_id IS NULL`); n != 0 {
				t.Fatalf("unlinked observations %d", n)
			}
			if n := countSQL(t, s, `SELECT count(*) FROM hostinger_receiving_boundaries WHERE head_uid=$1`, size); n != 1 {
				t.Fatal("missing completed boundary")
			}
			if size == 11 {
				runHostinger(t, s, "receiving")
			}
			summary, e := s.HostingerSummary(context.Background(), connection.ID)
			if e != nil {
				t.Fatal(e)
			}
			h := summary.Mailboxes[0].Capture
			if h.Originals != int64(size) || h.Converting != 0 || h.Failed != 0 || h.Pending != 0 || h.Oldest != nil || h.RawBytes <= 0 || size == 11 && h.CatchingUp || summary.Storage.State != "available" {
				t.Fatal("capture diagnostics", h, summary.Storage, e)
			}
			if n := countSQL(t, s, `SELECT count(*) FROM hostinger_jobs WHERE kind='history' AND cursor<>'{}'::jsonb`); n != 0 {
				t.Fatal("receiving depended on history")
			}
		})
	}
}

func receivingCursor(t *testing.T, s *Service) hostingerScan {
	t.Helper()
	var b []byte
	if e := s.db.QueryRow(context.Background(), `SELECT cursor FROM hostinger_jobs WHERE kind='receiving'`).Scan(&b); e != nil {
		t.Fatal(e)
	}
	var c hostingerScan
	if e := json.Unmarshal(b, &c); e != nil {
		t.Fatal(e)
	}
	return c
}

func TestHostingerReceivingRangesSurviveDeletionRestartAndNewArrivals(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	for uid := int64(1); uid <= 211; uid++ {
		f.messages["ACone/INBOX"][uid] = hostingerRaw(uid)
	}
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	// Pause after the first ascending page, not at a moving offset.
	for step := 0; step < 150; step++ {
		runHostinger(t, s, "receiving")
		c := receivingCursor(t, s)
		if c.Range && c.Items == nil && c.RangeAfter[0] == 100 {
			break
		}
	}
	saved := receivingCursor(t, s)
	if !saved.Range || saved.RangeAfter[0] != 100 {
		t.Fatal("did not reach durable keyset boundary")
	}
	f.mu.Lock()
	for uid := int64(1); uid <= 50; uid++ {
		delete(f.messages["ACone/INBOX"], uid)
	}
	f.messages["ACone/INBOX"][212] = hostingerRaw(212)
	f.mu.Unlock()
	// Restart the service and wake recent Inbox work while older work is retained.
	restarted := *s
	if _, e := s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1 WHERE source_id=$1::uuid AND kind='receiving'`, b.SourceID); e != nil {
		t.Fatal(e)
	}
	for step := 0; step < 160; step++ {
		runHostinger(t, &restarted, "receiving")
		if countSQL(t, s, `SELECT count(*) FROM mail_messages`) == 212 {
			break
		}
	}
	if n := countSQL(t, s, `SELECT count(*) FROM mail_messages`); n != 212 {
		t.Fatalf("deletion shifted or restart lost work: %d", n)
	}
	// Complete the fixed head, then a new pass advances to 212 without duplicates.
	for step := 0; step < 50 && countSQL(t, s, `SELECT count(*) FROM hostinger_receiving_boundaries WHERE head_uid=212`) == 0; step++ {
		runHostinger(t, &restarted, "receiving")
	}
	if countSQL(t, s, `SELECT count(*) FROM hostinger_receiving_boundaries WHERE head_uid=212`) != 1 {
		t.Fatal("next pass lost arrival above fixed head")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 212 {
		t.Fatal("duplicate identity")
	}
}

func TestHostingerReceivingResetsRegressedAndChangedGenerationBoundaries(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprint(changed), func(t *testing.T) {
			s, f, admin := hostingerSetup(t)
			ctx := context.Background()
			for uid := int64(1); uid <= 21; uid++ {
				f.messages["ACone/INBOX"][uid] = hostingerRaw(uid)
			}
			c := hostingerConnection(t, s, admin, "one")
			runHostinger(t, s, "discovery")
			b := sourceFor(t, s, c.ID)
			// A legacy or obsolete boundary must not hide this folder's older entries.
			head := 1000
			if changed {
				head = 15
			}
			_, e := s.db.Exec(ctx, `INSERT INTO hostinger_receiving_boundaries(source_id,folder,generation,source_generation,head_uid) SELECT s.id,'INBOX',c.generation,s.generation+$3,$2 FROM mail_sources s JOIN provider_connections c ON c.id=s.connection_id WHERE s.id=$1::uuid`, b.SourceID, head, map[bool]int{false: 0, true: 1}[changed])
			if e != nil {
				t.Fatal(e)
			}
			for step := 0; step < 60 && countSQL(t, s, `SELECT count(*) FROM mail_messages`) < 21; step++ {
				runHostinger(t, s, "receiving")
			}
			if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 21 {
				t.Fatal("obsolete boundary trusted")
			}
		})
	}
}

func TestHostingerReceivingRangeRateLimitRetainsCursor(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	for uid := int64(1); uid <= 21; uid++ {
		f.messages["ACone/INBOX"][uid] = hostingerRaw(uid)
	}
	hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	for step := 0; step < 20 && !receivingCursor(t, s).Range; step++ {
		runHostinger(t, s, "receiving")
	}
	before := receivingCursor(t, s)
	if !before.Range {
		t.Fatal("range not started")
	}
	limited := false
	s.hostinger.HTTP.Transport = rangeTransport{next: f, limited: &limited}
	_, e := s.ProcessHostingerOne(context.Background(), "receiving", "")
	if e == nil || safeCode(e) != "provider_throttled" {
		t.Fatal("expected rate limit", e)
	}
	after := receivingCursor(t, s)
	if after.RangeAfter[0] != before.RangeAfter[0] || after.Item != before.Item {
		t.Fatal("rate limit discarded interval")
	}
	// A new hint and restart must respect the persisted connection deadline.
	ctx := context.Background()
	if _, err := s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1 WHERE kind='receiving'`); err != nil {
		t.Fatal(err)
	}
	restarted := *s
	if worked, err := restarted.ProcessHostingerOne(ctx, "receiving", ""); worked || err != nil {
		t.Fatal("cooldown bypassed", err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE hostinger_connections SET cooldown_until=now()-interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	for step := 0; step < 40 && countSQL(t, s, `SELECT count(*) FROM mail_messages`) < 21; step++ {
		runHostinger(t, s, "receiving")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 21 {
		t.Fatal("rate-limited range did not recover")
	}
}

type rangeTransport struct {
	next    http.RoundTripper
	limited *bool
}

func (r rangeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, "/messages/search") && !*r.limited {
		*r.limited = true
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": []string{"1"}}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	}
	return r.next.RoundTrip(req)
}
