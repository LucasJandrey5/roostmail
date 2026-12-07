package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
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
