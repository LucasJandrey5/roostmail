package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// These opt-in experiments never contact Hostinger. They exercise the production
// database/Redis/worker path with a latency-injected provider transport. A forced
// one-second pause is confined to a disposable-schema counterfactual. The
// ordinary variant exercises the shipped scheduler, never live provider mail.
type hostingerPerformanceTransport struct {
	next                         http.RoundTripper
	latency                      time.Duration
	calls, sources, active, peak atomic.Int64
}

func (p *hostingerPerformanceTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	p.calls.Add(1)
	if strings.HasSuffix(r.URL.Path, "/source") {
		p.sources.Add(1)
	}
	active := p.active.Add(1)
	defer p.active.Add(-1)
	for old := p.peak.Load(); active > old; old = p.peak.Load() {
		if p.peak.CompareAndSwap(old, active) {
			break
		}
	}
	timer := time.NewTimer(p.latency)
	defer timer.Stop()
	select {
	case <-r.Context().Done():
		return nil, r.Context().Err()
	case <-timer.C:
	}
	return p.next.RoundTrip(r)
}

type hostingerPerformanceGate struct {
	next   hostingerGate
	waitNS atomic.Int64
}

func (g *hostingerPerformanceGate) Wait(ctx context.Context, token string) error {
	start := time.Now()
	err := g.next.Wait(ctx, token)
	g.waitNS.Add(time.Since(start).Nanoseconds())
	return err
}
func (g *hostingerPerformanceGate) Cooldown(ctx context.Context, token string, d time.Duration) {
	g.next.Cooldown(ctx, token, d)
}
func performanceFixture(t *testing.T, latency time.Duration) (*Service, *hostingerFixture, *hostingerPerformanceTransport, *hostingerPerformanceGate, Connection, string) {
	t.Helper()
	if os.Getenv("HOSTINGER_PERFORMANCE_TESTS") != "1" {
		t.Skip("set HOSTINGER_PERFORMANCE_TESTS=1 for bounded synthetic timing experiments")
	}
	s, f, admin := hostingerSetup(t)
	scope := "performance-" + id()
	f.boxes[scope] = f.boxes["one"]
	c := hostingerConnection(t, s, admin, scope)
	runHostinger(t, s, "discovery")
	opts, e := redis.ParseURL(os.Getenv("PROVIDER_TEST_REDIS_URL"))
	if e != nil {
		t.Fatal("PROVIDER_TEST_REDIS_URL required", e)
	}
	cache := redis.NewClient(opts)
	if e = cache.Ping(context.Background()).Err(); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		_ = cache.Del(context.Background(), "roostmail:hostinger:budget:"+fingerprint(scope), "roostmail:hostinger:budget:"+fingerprint(scope)+":slots", "roostmail:hostinger:budget:"+fingerprint(scope)+":foreground", "roostmail:hostinger:budget:"+fingerprint(scope)+":history").Err()
		_ = cache.Close()
	})
	p := &hostingerPerformanceTransport{next: f, latency: latency}
	g := &hostingerPerformanceGate{next: hostingerGate{cache: cache}}
	s.hostinger.HTTP.Transport = p
	s.hostinger.Gate = g
	return s, f, p, g, c, scope
}

// The fixture drives the independent conversion lane just as the worker does.
func performanceStep(ctx context.Context, s *Service, kind string) (bool, error) {
	worked, e := s.ProcessHostingerOne(ctx, kind, "")
	if e != nil {
		return worked, e
	}
	for n := 0; n < 10; n++ {
		converted, e := s.ProcessHostingerOne(ctx, "content", "")
		if e != nil {
			return worked, e
		}
		if !converted {
			break
		}
	}
	return worked, nil
}
func reportPerformance(t *testing.T, value map[string]any) {
	t.Helper()
	b, e := json.Marshal(value)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("HOSTINGER_PERFORMANCE " + string(b))
}

func TestHostingerPerformanceHistoryScheduling(t *testing.T) {
	for _, variant := range []string{"optimized_scheduler", "optimized_with_pause_counterfactual"} {
		t.Run(variant, func(t *testing.T) {
			s, f, p, g, _, _ := performanceFixture(t, 100*time.Millisecond)
			for n := int64(1); n <= 12; n++ {
				f.messages["ACone/INBOX"][n] = hostingerRaw(n)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			started := time.Now()
			steps, idle := 0, 0
			for {
				worked, e := performanceStep(ctx, s, "history")
				if e != nil {
					t.Fatal(e)
				}
				if worked {
					steps++
				}
				if countSQL(t, s, `SELECT count(*) FROM mail_sources WHERE history_status='complete'`) == 1 {
					break
				}
				if variant == "optimized_with_pause_counterfactual" && worked {
					if _, e = s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now()+interval '1 second' WHERE kind='history'`); e != nil {
						t.Fatal(e)
					}
				}
				if !worked {
					idle++
					select {
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					case <-time.After(time.Second):
					}
				}
			}
			count := countSQL(t, s, `SELECT count(*) FROM mail_messages`)
			if count != 12 || p.sources.Load() != 24 {
				t.Fatal("history convergence/deduplication changed", count, p.sources.Load())
			}
			reportPerformance(t, map[string]any{"experiment": "history_full_two_passes", "variant": variant, "emails": count, "elapsed_seconds": time.Since(started).Seconds(), "http_calls": p.calls.Load(), "raw_fetches": p.sources.Load(), "redis_wait_seconds": float64(g.waitNS.Load()) / 1e9, "worker_steps": steps, "idle_polls": idle, "simulated_http_rtt_ms": 100, "budget_request_spacing_ms": 250})
		})
	}
}
func TestHostingerPerformanceBoundedBodyConcurrency(t *testing.T) {
	for _, parallel := range []int{1, 4} {
		t.Run(strconv.Itoa(parallel), func(t *testing.T) {
			s, f, p, g, _, scope := performanceFixture(t, 500*time.Millisecond)
			for n := int64(1); n <= 12; n++ {
				f.messages["ACone/INBOX"][n] = hostingerRaw(n)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			started := time.Now()
			jobs := make(chan int64, 12)
			for n := int64(1); n <= 12; n++ {
				jobs <- n
			}
			close(jobs)
			var wg sync.WaitGroup
			var count atomic.Int64
			errs := make(chan error, 12)
			for i := 0; i < parallel; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for uid := range jobs {
						b, e := s.hostinger.Source(ctx, scope, "ACone", "INBOX", uid)
						if e != nil {
							errs <- e
							return
						}
						if !strings.Contains(string(b), fmt.Sprintf("Body %d", uid)) {
							errs <- fmt.Errorf("unexpected synthetic source")
							return
						}
						count.Add(1)
					}
				}()
			}
			wg.Wait()
			close(errs)
			for e := range errs {
				t.Fatal(e)
			}
			if count.Load() != 12 || p.sources.Load() != 12 {
				t.Fatal("missing/duplicate fetches")
			}
			reportPerformance(t, map[string]any{"experiment": "raw_fetch_only_not_full_import", "parallel_limit": parallel, "emails": count.Load(), "elapsed_seconds": time.Since(started).Seconds(), "http_calls": p.calls.Load(), "peak_http_in_flight": p.peak.Load(), "redis_wait_seconds_sum_across_workers": float64(g.waitNS.Load()) / 1e9, "simulated_http_rtt_ms": 500, "budget_request_spacing_ms": 250})
		})
	}
}
func TestHostingerPerformanceReceivingMidPass(t *testing.T) {
	s, f, p, _, c, _ := performanceFixture(t, 100*time.Millisecond)
	for n := int64(1); n <= 10; n++ {
		f.messages["ACone/INBOX"][n] = hostingerRaw(n)
	}
	f.messages["ACone/INBOX.ZArchive"] = map[int64]string{}
	for n := int64(1); n <= 10; n++ {
		f.messages["ACone/INBOX.ZArchive"][n] = hostingerRaw(n + 100)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Process INBOX first, then inject a new INBOX message while the same receiving
	// pass still has another folder to visit. The authenticated callback's durable
	// effect is reproduced as the exact requested/due update, without sending mail.
	for i := 0; i < 11; i++ {
		if _, e := performanceStep(ctx, s, "receiving"); e != nil {
			t.Fatal(e)
		}
	}
	f.messages["ACone/INBOX"][11] = hostingerRaw(11)
	before := p.calls.Load()
	started := time.Now()
	if _, e := s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1,due_at=now() WHERE connection_id=$1::uuid AND kind='receiving'`, c.ID); e != nil {
		t.Fatal(e)
	}
	for countSQL(t, s, `SELECT count(*) FROM mail_messages WHERE metadata->>'subject'='Message 11'`) == 0 {
		worked, e := performanceStep(ctx, s, "receiving")
		if e != nil {
			t.Fatal(e)
		}
		if !worked {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(time.Second):
			}
		}
	}
	reportPerformance(t, map[string]any{"experiment": "callback_hint_mid_receiving_pass", "elapsed_until_local_message_seconds": time.Since(started).Seconds(), "additional_http_calls": p.calls.Load() - before, "simulated_http_rtt_ms": 100, "budget_request_spacing_ms": 250, "browser_refresh_interval_seconds": 15})
}

// Opt in separately because 100 serialized arrivals take minutes. This includes
// the normal receiving, history and conversion workers and the shared gate.
func TestHostingerLatencyUnderLoad(t *testing.T) {
	measureHostingerLatency(t, false)
}

func TestHostingerLatencyWhileThrottled(t *testing.T) {
	measureHostingerLatency(t, true)
}

func measureHostingerLatency(t *testing.T, throttle bool) {
	t.Helper()
	if os.Getenv("HOSTINGER_LATENCY_TESTS") != "1" {
		t.Skip("opt-in latency test")
	}
	s, f, p, _, _, _ := performanceFixture(t, 500*time.Millisecond)
	other := "other-" + id()
	f.boxes[other] = f.boxes["two"]
	for i := 3; i <= 11; i++ {
		box := f.boxes["two"][0]
		box.Address = fmt.Sprintf("box%d@example.test", i)
		box.ResourceID = fmt.Sprintf("ACextra%d", i)
		f.boxes[other] = append(f.boxes[other], box)
		f.messages[box.ResourceID+"/INBOX"] = map[int64]string{}
	}
	for i := int64(1); i <= 300; i++ {
		f.messages["ACtwo/INBOX"][i] = hostingerRaw(i + 1000)
	}
	hostingerConnection(t, s, seed(t, s, "admin"), other)
	runHostinger(t, s, "discovery")
	if n := countSQL(t, s, `SELECT count(*) FROM mail_sources`); n != 11 {
		t.Fatal("mailboxes", n)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	var eligible time.Time
	var retryStart atomic.Int64
	if throttle {
		// Throttle the busy connection before starting concurrent work.
		// Keep one hint pending and observe the first actual request start.
		if _, err := s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now()+interval '1 hour' WHERE kind='receiving';
 UPDATE hostinger_jobs SET requested=requested+1 WHERE kind='receiving'
 AND source_id=(SELECT id FROM mail_sources WHERE remote_inbox_id='ACtwo')`); err != nil {
			t.Fatal(err)
		}
		p.next = transportFuncHostinger(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{"Retry-After": []string{"10"}}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})
		if _, err := s.ProcessHostingerOne(ctx, "receiving", ""); err == nil || safeCode(err) != "provider_throttled" {
			t.Fatal("expected throttle", err)
		}
		if err := s.db.QueryRow(ctx, `SELECT cooldown_until FROM hostinger_connections WHERE throttle_count=1`).Scan(&eligible); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now() WHERE kind='receiving' AND requested=0`); err != nil {
			t.Fatal(err)
		}
		p.next = f
		s.hostinger.HTTP.Transport = transportFuncHostinger(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") == "Bearer "+other {
				retryStart.CompareAndSwap(0, time.Now().UnixNano())
			}
			return p.RoundTrip(r)
		})
	}
	errs := make(chan error, 4)
	for _, lane := range []string{"history", "receiving", "receiving", "content"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				worked, e := s.ProcessHostingerOne(ctx, lane, "")
				if e != nil {
					errs <- e
					return
				}
				if !worked {
					time.Sleep(50 * time.Millisecond)
				}
			}
		}()
	}
	var samples []time.Duration
	for i := int64(1); i <= 100; i++ {
		f.mu.Lock()
		f.messages["ACone/INBOX"][i] = hostingerRaw(i)
		f.mu.Unlock()
		start := time.Now()
		if _, e := s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+2 WHERE source_id=(SELECT id FROM mail_sources WHERE remote_inbox_id='ACone') AND kind='receiving'`); e != nil {
			t.Fatal(e)
		}
		for countSQL(t, s, `SELECT count(*) FROM mail_messages m JOIN mail_sources s ON s.id=m.source_id WHERE s.remote_inbox_id='ACone'`) < int(i) {
			select {
			case err := <-errs:
				t.Fatal(err)
			case <-time.After(50 * time.Millisecond):
			}
			if time.Since(start) > 20*time.Second {
				t.Fatal("arrival stalled", i)
			}
		}
		samples = append(samples, time.Since(start))
	}
	slices.Sort(samples)
	results := map[string]any{"arrivals": len(samples), "median_ms": samples[49].Milliseconds(), "p95_ms": samples[94].Milliseconds(), "max_ms": samples[99].Milliseconds(), "calls": p.calls.Load(), "sources": p.sources.Load()}
	if throttle {
		wait := time.Unix(0, retryStart.Load()).Sub(eligible)
		results["recovery_ms"] = wait.Milliseconds()
		if wait < 0 || wait > 10*time.Second || countSQL(t, s, `SELECT count(*) FROM hostinger_jobs WHERE kind='receiving' AND check_done>0 AND source_id=(SELECT id FROM mail_sources WHERE remote_inbox_id='ACtwo')`) != 1 {
			t.Fatal("premature or stalled retry", wait)
		}
	}
	reportPerformance(t, results)
	if samples[94] > 10*time.Second || countSQL(t, s, `SELECT count(*) FROM mail_messages m JOIN mail_sources s ON s.id=m.source_id WHERE s.remote_inbox_id='ACtwo'`) == 0 {
		t.Fatal("latency or history target failed")
	}
}

// Without callbacks, measure actual wall time from availability through
// staggered poll deadlines and local commit. Only the busy eleventh mailbox
// runs history, so history cannot satisfy the receiving assertions.
func TestHostingerPollingUnderLoad(t *testing.T) {
	if os.Getenv("HOSTINGER_LATENCY_TESTS") != "1" {
		t.Skip("opt-in latency test")
	}
	s, f, p, _, _, first := performanceFixture(t, 500*time.Millisecond)
	other := "poll-" + id()
	f.boxes[other] = f.boxes["two"]
	for i := 1; i < 10; i++ {
		token := first
		if i%2 == 1 {
			token = other
		}
		box := f.boxes["two"][0]
		box.Address = fmt.Sprintf("poll%d@example.test", i)
		box.ResourceID = fmt.Sprintf("ACpoll%d", i)
		f.boxes[token] = append(f.boxes[token], box)
		f.messages[box.ResourceID+"/INBOX"] = map[int64]string{}
	}
	hostingerConnection(t, s, seed(t, s, "admin"), other)
	runHostinger(t, s, "discovery")
	for i := int64(1); i <= 300; i++ {
		f.messages["ACtwo/INBOX"][i] = hostingerRaw(i + 1000)
	}
	for i := 0; i < 10; i++ {
		remote := fmt.Sprintf("ACpoll%d", i)
		if i == 0 {
			remote = "ACone"
		}
		for uid := int64(1); uid <= 10; uid++ {
			f.messages[remote+"/INBOX"][uid] = hostingerRaw(int64(i)*10 + uid)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	if _, err := s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now()+interval '1 hour' WHERE kind IN ('history','receiving');
 UPDATE hostinger_jobs SET due_at=now() WHERE kind='history' AND source_id=(SELECT id FROM mail_sources WHERE remote_inbox_id='ACtwo');
 WITH deadlines AS (SELECT id,row_number() OVER(ORDER BY remote_inbox_id)-1 AS n FROM mail_sources WHERE remote_inbox_id<>'ACtwo')
 UPDATE hostinger_jobs j SET due_at=now()+d.n*interval '6 seconds' FROM deadlines d WHERE d.id=j.source_id AND j.kind='receiving'`); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	errs := make(chan error, 4)
	for _, lane := range []string{"receiving", "receiving", "history", "content"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				worked, err := s.ProcessHostingerOne(ctx, lane, "")
				if err != nil {
					errs <- err
					return
				}
				if !worked {
					time.Sleep(100 * time.Millisecond)
				}
			}
		}()
	}
	var observations []time.Duration
	for len(observations) < 100 {
		select {
		case err := <-errs:
			t.Fatal(err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
		n := countSQL(t, s, `SELECT count(*) FROM mail_messages m JOIN mail_sources s ON s.id=m.source_id WHERE s.remote_inbox_id<>'ACtwo'`)
		if n > 100 {
			t.Fatal("duplicate mail")
		}
		for len(observations) < n {
			observations = append(observations, time.Since(started))
		}
	}
	reportPerformance(t, map[string]any{"poll_arrivals": len(observations), "median_ms": observations[49].Milliseconds(), "p95_ms": observations[94].Milliseconds(), "max_ms": observations[99].Milliseconds(), "calls": p.calls.Load(), "sources": p.sources.Load()})
	if observations[94] > 75*time.Second {
		t.Fatal("polling target exceeded")
	}
}
