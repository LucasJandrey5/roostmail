package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	host "roostmail/backend/internal/integrations/hostinger"
)

type transportFuncHostinger func(*http.Request) (*http.Response, error)

func (f transportFuncHostinger) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHostingerBudgetReservesReceivingAndHistoryCapacity(t *testing.T) {
	url := os.Getenv("PROVIDER_TEST_REDIS_URL")
	if url == "" {
		t.Skip("PROVIDER_TEST_REDIS_URL required")
	}
	opts, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	cache := redis.NewClient(opts)
	defer cache.Close()
	token := "budget-fixture-" + id()
	key := "roostmail:hostinger:budget:" + fingerprint(token)
	defer cache.Del(context.Background(), key, key+":foreground", key+":history", key+":slots")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = cache.Set(ctx, key, "1", time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	g := hostingerGate{cache: cache}
	completed := make(chan string, 16)
	errors := make(chan error, 16)
	var wg sync.WaitGroup
	for _, lane := range []string{"receiving", "history"} {
		n := 12
		if lane == "history" {
			n = 4
		}
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(lane string) {
				defer wg.Done()
				if err := g.Wait(context.WithValue(ctx, hostingerLaneKey{}, lane), token); err != nil {
					errors <- err
					return
				}
				completed <- lane
			}(lane)
		}
	}
	wg.Wait()
	close(errors)
	close(completed)
	for err := range errors {
		t.Fatal(err)
	}
	order := []string{}
	for lane := range completed {
		order = append(order, lane)
	}
	if len(order) != 16 {
		t.Fatal("request lost")
	}
	for start := 0; start < 16; start += 4 {
		history := 0
		for _, lane := range order[start : start+4] {
			if lane == "history" {
				history++
			}
		}
		if history != 1 {
			t.Fatal("receiving/history capacity not reserved", order)
		}
	}
	// A different token has an independent budget, even during provider cooldown.
	g.Cooldown(ctx, token, time.Minute)
	other := token + "-other"
	otherKey := "roostmail:hostinger:budget:" + fingerprint(other)
	defer cache.Del(context.Background(), otherKey, otherKey+":foreground", otherKey+":history", otherKey+":slots")
	if err = g.Wait(ctx, other); err != nil {
		t.Fatal(err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if g.Wait(canceled, token) == nil {
		t.Fatal("canceled wait accepted")
	}
}

func TestHostingerLegacyPageCheckpointKeepsItsOffsetUntilNextPass(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	for uid := int64(1); uid <= 126; uid++ {
		f.messages["ACone/INBOX"][uid] = hostingerRaw(uid)
	}
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	// A pre-upgrade cursor is midway through pages of ten, without page_size.
	legacy := hostingerScan{Folders: []host.Folder{{Path: "INBOX", MessageCount: 126}}, Page: 2, Digest: "old-manifest", Total: 126}
	raw, _ := json.Marshal(legacy)
	_, err := s.db.Exec(ctx, `UPDATE hostinger_jobs SET cursor=$2 WHERE source_id=$1::uuid AND kind='history'`, b.SourceID, raw)
	if err != nil {
		t.Fatal(err)
	}
	var sizes []string
	s.hostinger.HTTP.Transport = transportFuncHostinger(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/messages") {
			sizes = append(sizes, r.URL.Query().Get("perPage"))
		}
		return f.RoundTrip(r)
	})
	runHostinger(t, s, "history")
	if len(sizes) != 1 || sizes[0] != "10" {
		t.Fatal("old page offset reinterpreted", sizes)
	}
	var saved hostingerScan
	if err = s.db.QueryRow(ctx, `SELECT cursor FROM hostinger_jobs WHERE source_id=$1::uuid AND kind='history'`, b.SourceID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Page != 2 || saved.PageSize != 10 || saved.Item != 2 {
		t.Fatal("checkpoint did not advance per item", saved.Page, saved.PageSize, saved.Item)
	}
	for n := 0; n < 300 && countSQL(t, s, `SELECT count(*) FROM mail_sources WHERE history_status='complete'`) == 0; n++ {
		runHostinger(t, s, "history")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 126 {
		t.Fatal("old checkpoint lost mail")
	}
	if !strings.Contains(strings.Join(sizes, ","), "100") {
		t.Fatal("new pass never adopted larger pages")
	}
}

func TestHostingerMidPassHintPrioritizesFreshInboxAndRetainsPendingArchive(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	for uid := int64(1); uid <= 10; uid++ {
		f.messages["ACone/INBOX"][uid] = hostingerRaw(uid)
	}
	f.messages["ACone/AAAArchive"] = map[int64]string{}
	for uid := int64(1); uid <= 10; uid++ {
		f.messages["ACone/AAAArchive"][uid] = hostingerRaw(uid + 100)
	}
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	for i := 0; i < 11; i++ {
		runHostinger(t, s, "receiving")
	}
	f.messages["ACone/INBOX"][11] = hostingerRaw(11)
	_, err := s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1 WHERE source_id=$1::uuid AND kind='receiving'`, b.SourceID)
	if err != nil {
		t.Fatal(err)
	}
	runHostinger(t, s, "receiving")
	if countSQL(t, s, `SELECT count(*) FROM mail_messages WHERE metadata->>'subject'='Message 11'`) != 1 {
		t.Fatal("new Inbox message waited behind archive")
	}
	// More hints cannot recursively restart this pass and starve the old page.
	for i := 0; i < 65; i++ {
		_, err = s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1 WHERE source_id=$1::uuid AND kind='receiving'`, b.SourceID)
		if err != nil {
			t.Fatal(err)
		}
		runHostinger(t, s, "receiving")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages WHERE metadata->>'subject'='Message 101'`) != 1 {
		t.Fatal("callbacks starved archive")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 21 {
		t.Fatal("overlapping receiving duplicated content")
	}
}

func TestHostingerBatchFailureResumesAfterItsCommittedItem(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	for uid := int64(1); uid <= 2; uid++ {
		f.messages["ACone/INBOX"][uid] = hostingerRaw(uid)
	}
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	var failed atomic.Bool
	s.hostinger.HTTP.Transport = transportFuncHostinger(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/1/source") && !failed.Swap(true) {
			return &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return f.RoundTrip(r)
	})
	if worked, err := s.ProcessHostingerOne(ctx, "history", ""); !worked || safeCode(err) != "provider_response" {
		t.Fatal("partial fetch did not fail", worked, err)
	}
	var raw []byte
	if err := s.db.QueryRow(ctx, `SELECT cursor FROM hostinger_jobs WHERE source_id=$1::uuid AND kind='history'`, b.SourceID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var saved hostingerScan
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Item != 1 || countSQL(t, s, `SELECT count(*) FROM mail_raw_sources`) != 1 {
		t.Fatal("committed original lost its checkpoint before conversion")
	}
	// A replacement process resumes the persisted page instead of discarding it.
	s = &Service{db: s.db, key: s.key, hostinger: s.hostinger, validators: s.validators, files: s.files, rawLimit: s.rawLimit}
	for n := 0; n < 12 && countSQL(t, s, `SELECT count(*) FROM mail_sources WHERE history_status='complete'`) == 0; n++ {
		runHostinger(t, s, "history")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 2 || countSQL(t, s, `SELECT count(*) FROM mail_sources WHERE history_status='complete'`) != 1 {
		t.Fatal("partial parallel batch did not converge without duplicates")
	}
}

func TestHostingerResumableGateYieldsDuringCooldown(t *testing.T) {
	url := os.Getenv("PROVIDER_TEST_REDIS_URL")
	if url == "" {
		t.Skip("PROVIDER_TEST_REDIS_URL required")
	}
	opts, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	cache := redis.NewClient(opts)
	defer cache.Close()
	token := "cooldown-" + id()
	key := "roostmail:hostinger:budget:" + fingerprint(token)
	defer cache.Del(context.Background(), key, key+":foreground")
	g := hostingerGate{cache}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	g.Cooldown(ctx, token, time.Minute)
	err = g.Wait(context.WithValue(ctx, resumableKey{}, true), token)
	if safeCode(err) != "provider_throttled" || cache.ZCard(ctx, key+":foreground").Val() != 0 {
		t.Fatal("worker retained during cooldown", err)
	}
}
