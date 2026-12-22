package providers

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	host "roostmail/backend/internal/integrations/hostinger"
)

type hostingerGate struct{ cache *redis.Client }
type hostingerLaneKey struct{}

// A bounded weighted schedule reserves three of four starts for foreground
// work when both classes wait. Either class can use the whole idle budget.
const hostingerBudgetScript = `
local clock=redis.call('TIME')
local now=clock[1]*1000+math.floor(clock[2]/1000)
redis.call('ZREMRANGEBYSCORE',KEYS[2],'-inf',now)
redis.call('ZREMRANGEBYSCORE',KEYS[3],'-inf',now)
local own=KEYS[2]
if ARGV[2]=='history' then own=KEYS[3] end
redis.call('ZADD',own,now+2000,ARGV[1])
redis.call('PEXPIRE',own,3000)
local wait=redis.call('PTTL',KEYS[1])
if wait>0 then return wait end
local slot=tonumber(redis.call('GET',KEYS[4]) or '0')%4
if redis.call('ZCARD',KEYS[2])>0 and redis.call('ZCARD',KEYS[3])>0 then
 if (slot==3 and ARGV[2]~='history') or (slot~=3 and ARGV[2]=='history') then return 50 end
end
redis.call('SET',KEYS[1],'1','PX',250)
redis.call('INCR',KEYS[4])
redis.call('PEXPIRE',KEYS[4],60000)
redis.call('ZREM',own,ARGV[1])
return 0`

func (g hostingerGate) Wait(ctx context.Context, token string) error {
	if g.cache == nil {
		return nil
	}
	// This is an installation budget, not an assertion of a provider quota.
	key := "roostmail:hostinger:budget:" + fingerprint(token)
	lane, _ := ctx.Value(hostingerLaneKey{}).(string)
	waiter := id()
	keys := []string{key, key + ":foreground", key + ":history", key + ":slots"}
	waiting := true
	defer func() {
		if !waiting {
			return
		}
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		own := keys[1]
		if lane == "history" {
			own = keys[2]
		}
		_ = g.cache.ZRem(cleanup, own, waiter).Err()
	}()
	for {
		wait, e := g.cache.Eval(ctx, hostingerBudgetScript, keys, waiter, lane).Int64()
		if e != nil {
			return e
		}
		if wait <= 0 {
			waiting = false
			return nil
		}
		// Only resumable jobs can yield. Never turn a queued send into a retry.
		if wait > 250 && ctx.Value(resumableKey{}) != nil {
			return &host.Error{Kind: "provider_throttled", RetryAfter: time.Duration(wait) * time.Millisecond}
		}
		timer := time.NewTimer(time.Duration(min(wait, 250)) * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
func (g hostingerGate) Cooldown(ctx context.Context, token string, d time.Duration) {
	if g.cache != nil {
		_ = g.cache.Eval(ctx, `if redis.call('PTTL',KEYS[1])<tonumber(ARGV[1]) then redis.call('SET',KEYS[1],'1','PX',ARGV[1]) end;return 1`, []string{"roostmail:hostinger:budget:" + fingerprint(token)}, d.Milliseconds()).Err()
	}
}
