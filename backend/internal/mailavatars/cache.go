package mailavatars

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

const prefix = "roostmail:sender-avatars:v1:"

// Old misses predate home-page redirect discovery and must be retried.
const negativeMarker = "-site-v3"

type Cache struct {
	redis  *redis.Client
	prefix string
}

func New(client *redis.Client) *Cache { return &Cache{redis: client, prefix: prefix} }

var enqueue = redis.NewScript(`
local value = redis.call('GET', KEYS[1])
if value == '-' or value == '-redirect-v2' then redis.call('DEL', KEYS[1]) end
if redis.call('EXISTS', KEYS[1]) == 1 then return 1 end
if redis.call('ZSCORE', KEYS[2], ARGV[1]) then return 1 end
if redis.call('ZCARD', KEYS[2]) >= 512 then return 0 end
redis.call('ZADD', KEYS[2], 'NX', ARGV[2], ARGV[1])
return 1`)

// Get never fetches externally. A cache miss queues bounded background work.
func (c *Cache) Get(ctx context.Context, domain string) (data []byte, pending bool, err error) {
	if Domain("sender@"+domain) != domain {
		return nil, false, nil
	}
	data, err = c.redis.Get(ctx, c.prefix+"data:"+domain).Bytes()
	if err == nil && string(data) != "-" && string(data) != "-redirect-v2" {
		if string(data) == negativeMarker {
			data = nil
		}
		return data, false, nil
	}
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, false, err
	}
	v, err := enqueue.Run(ctx, c.redis, []string{c.prefix + "data:" + domain, c.prefix + "queue"}, domain, time.Now().Unix()).Int()
	return nil, v == 1, err
}

var claim = redis.NewScript(`
local item = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'LIMIT', 0, 1)
if #item == 0 then return '' end
redis.call('ZADD', KEYS[1], ARGV[2], item[1])
return item[1]`)

var complete = redis.NewScript(`
redis.call('SET', KEYS[1], ARGV[2], 'EX', ARGV[3])
redis.call('ZREM', KEYS[2], ARGV[1])
redis.call('ZADD', KEYS[3], ARGV[4], ARGV[1])
local old = redis.call('ZRANGE', KEYS[3], 0, -2049)
for _, domain in ipairs(old) do
 redis.call('DEL', ARGV[5] .. domain)
 redis.call('ZREM', KEYS[3], domain)
end
return 1`)

// Run has a single bounded fetch at a time; leases survive worker restarts.
func (c *Cache) Run(ctx context.Context) {
	client := newClient()
	for ctx.Err() == nil {
		worked, err := c.process(ctx, func(ctx context.Context, domain string) []byte { return fetch(ctx, client, domain) })
		if !worked || err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}

func (c *Cache) process(ctx context.Context, load func(context.Context, string) []byte) (bool, error) {
	now := time.Now().Unix()
	domain, err := claim.Run(ctx, c.redis, []string{c.prefix + "queue"}, now, now+30).Text()
	if err != nil || domain == "" {
		return false, err
	}
	var data []byte
	if Domain("sender@"+domain) == domain {
		data = load(ctx, domain)
	}
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	ttl := 7 * 24 * time.Hour
	if len(data) == 0 {
		data, ttl = []byte(negativeMarker), 24*time.Hour
	}
	err = complete.Run(ctx, c.redis, []string{c.prefix + "data:" + domain, c.prefix + "queue", c.prefix + "entries"}, domain, data, int(ttl.Seconds()), now, c.prefix+"data:").Err()
	return true, err
}
