package providers

import (
	"context"
	"github.com/redis/go-redis/v9"
	remote "roostmail/backend/internal/integrations/resend"
	"time"
)

type rateGate struct{ cache *redis.Client }

func (g rateGate) Wait(ctx context.Context) error {
	if g.cache == nil {
		return nil
	}
	for {
		wait, err := g.cache.Eval(ctx, `local ttl=redis.call('PTTL',KEYS[1]); if ttl>0 then return ttl end;redis.call('SET',KEYS[1],'1','PX',250);return 0`, []string{"roostmail:resend:budget"}).Int64()
		if err != nil {
			return err
		}
		if wait <= 0 {
			return nil
		}
		timer := time.NewTimer(time.Duration(wait) * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
func (g rateGate) Cooldown(ctx context.Context, d time.Duration) {
	if g.cache == nil {
		return
	}
	_ = g.cache.Eval(ctx, `if redis.call('PTTL',KEYS[1])<tonumber(ARGV[1]) then redis.call('SET',KEYS[1],'1','PX',ARGV[1]) end;return 1`, []string{"roostmail:resend:budget"}, d.Milliseconds()).Err()
}

// MailGate is shared only by installation-owned Resend notices.
func MailGate(cache *redis.Client) remote.Gate { return rateGate{cache} }
