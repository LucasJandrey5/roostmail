package mailavatars

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func redisTestCache(t *testing.T) *Cache {
	t.Helper()
	raw := os.Getenv("MAIL_TEST_REDIS_URL")
	if raw == "" {
		t.Skip("MAIL_TEST_REDIS_URL not set")
	}
	options, err := redis.ParseURL(raw)
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(options)
	ctx := context.Background()
	c := New(client)
	c.prefix = fmt.Sprintf("avatar-test:%d:", time.Now().UnixNano())
	t.Cleanup(func() {
		keys, _ := client.Keys(ctx, c.prefix+"*").Result()
		if len(keys) > 0 {
			client.Del(ctx, keys...)
		}
		client.Close()
	})
	return c
}

func TestRedisCacheQueueAndRecovery(t *testing.T) {
	c := redisTestCache(t)
	client, ctx := c.redis, context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, pending, err := c.Get(ctx, "example.org")
			if err != nil || !pending {
				t.Errorf("queue: %v %v", pending, err)
			}
		}()
	}
	wg.Wait()
	if count := client.ZCard(ctx, c.prefix+"queue").Val(); count != 1 {
		t.Fatal("no deduplication", count)
	}
	var calls atomic.Int32
	load := func(context.Context, string) []byte { calls.Add(1); return []byte("synthetic-png") }
	if worked, err := c.process(ctx, load); err != nil || !worked {
		t.Fatal(worked, err)
	}
	data, pending, err := c.Get(ctx, "example.org")
	if err != nil || pending || string(data) != "synthetic-png" || calls.Load() != 1 {
		t.Fatal(string(data), pending, err)
	}
	if ttl := client.TTL(ctx, c.prefix+"data:example.org").Val(); ttl < 6*24*time.Hour {
		t.Fatal(ttl)
	}
	client.Del(ctx, c.prefix+"data:example.org")
	c.Get(ctx, "example.org")
	lease, err := claim.Run(ctx, client, []string{c.prefix + "queue"}, time.Now().Unix(), time.Now().Add(time.Hour).Unix()).Text()
	if err != nil || lease == "" {
		t.Fatal(lease, err)
	}
	if worked, _ := c.process(ctx, load); worked {
		t.Fatal("leased job processed twice")
	}
	client.ZAdd(ctx, c.prefix+"queue", redis.Z{Score: 0, Member: lease})
	if worked, err := c.process(ctx, func(context.Context, string) []byte { return nil }); err != nil || !worked {
		t.Fatal(worked, err)
	}
	data, pending, err = c.Get(ctx, "example.org")
	if len(data) != 0 || pending || err != nil {
		t.Fatal("negative cache missed", pending, err)
	}
	if ttl := client.TTL(ctx, c.prefix+"data:example.org").Val(); ttl > 24*time.Hour || ttl < 23*time.Hour {
		t.Fatal(ttl)
	}
	for i := 0; i < 512; i++ {
		client.ZAdd(ctx, c.prefix+"queue", redis.Z{Score: 0, Member: fmt.Sprintf("d%d.example.org", i)})
	}
	if _, pending, err := c.Get(ctx, "other.example.org"); pending || err != nil {
		t.Fatal("unbounded queue", pending, err)
	}
	for i := 0; i < 2048; i++ {
		client.ZAdd(ctx, c.prefix+"entries", redis.Z{Score: -1, Member: fmt.Sprintf("expired%d.example.org", i)})
	}
	if err := complete.Run(ctx, client, []string{c.prefix + "data:new.example.org", c.prefix + "queue", c.prefix + "entries"}, "new.example.org", "png", 100, time.Now().Unix(), c.prefix+"data:").Err(); err != nil {
		t.Fatal(err)
	}
	if count := client.ZCard(ctx, c.prefix+"entries").Val(); count != 2048 {
		t.Fatal("unbounded cache", count)
	}
}

// A resolver upgrade must retry old misses without discarding positive images.
func TestRedisLegacyMissRefresh(t *testing.T) {
	c := redisTestCache(t)
	ctx := context.Background()
	legacy := map[string]string{
		"example.org": "-", "mail.example.co.uk": "-",
		"example.com.br": "-redirect-v2", "mail.example.com.br": "-redirect-v2",
	}
	for domain, marker := range legacy {
		if err := c.redis.Set(ctx, c.prefix+"data:"+domain, marker, time.Hour).Err(); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			data, pending, err := c.Get(ctx, domain)
			if err != nil || !pending || len(data) != 0 {
				t.Fatalf("old miss not requeued: %q %v %v", data, pending, err)
			}
		}
	}
	if count := c.redis.ZCard(ctx, c.prefix+"queue").Val(); count != int64(len(legacy)) {
		t.Fatal("legacy misses not deduplicated", count)
	}
	for i := 0; i < len(legacy); i++ {
		if worked, err := c.process(ctx, func(context.Context, string) []byte {
			if i%2 == 0 {
				return []byte("refreshed-png")
			}
			return nil
		}); err != nil || !worked {
			t.Fatal(worked, err)
		}
	}
	// A current negative result stays cached; otherwise every opening repeats work.
	for domain := range legacy {
		_, pending, err := c.Get(ctx, domain)
		if err != nil || pending {
			t.Fatal("refreshed result requeued", pending, err)
		}
	}
	if count := c.redis.ZCard(ctx, c.prefix+"queue").Val(); count != 0 {
		t.Fatal("queue did not drain", count)
	}
	if err := c.redis.Set(ctx, c.prefix+"data:positive.example.org", "existing-png", time.Hour).Err(); err != nil {
		t.Fatal(err)
	}
	data, pending, err := c.Get(ctx, "positive.example.org")
	if err != nil || pending || string(data) != "existing-png" {
		t.Fatal("positive cache changed", string(data), pending, err)
	}
	// If another worker installed an image after Get read the old marker, the
	// enqueue script must preserve it rather than deleting a newer result.
	if _, err := enqueue.Run(ctx, c.redis, []string{c.prefix + "data:positive.example.org", c.prefix + "queue"}, "positive.example.org", time.Now().Unix()).Int(); err != nil {
		t.Fatal(err)
	}
	if got := c.redis.Get(ctx, c.prefix+"data:positive.example.org").Val(); got != "existing-png" {
		t.Fatal("newer image erased", got)
	}
}
