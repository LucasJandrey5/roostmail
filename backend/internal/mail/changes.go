package mail

import (
	"context"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"roostmail/backend/internal/platform/signals"
)

type changeSubscriber struct {
	actor, inbox string
	wake         chan struct{}
}

// Changes multiplexes a single database listener into bounded, coalesced hints.
// Content and authority always come from the normal protected local API.
type Changes struct {
	mu   sync.Mutex
	subs map[*changeSubscriber]struct{}
}

func NewChanges() *Changes { return &Changes{subs: make(map[*changeSubscriber]struct{})} }
func (c *Changes) Run(ctx context.Context, db *pgxpool.Pool) {
	signals.Listen(ctx, db, signals.Mail, c.notify)
}
func (c *Changes) notify(inbox string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for sub := range c.subs {
		if inbox != "" && inbox != sub.inbox {
			continue
		}
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}
func (c *Changes) subscribe(actor, inbox string) (*changeSubscriber, func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	count := 0
	for sub := range c.subs {
		if sub.actor == actor {
			count++
		}
	}
	if count >= 8 || len(c.subs) >= 256 {
		return nil, nil
	}
	sub := &changeSubscriber{actor: actor, inbox: inbox, wake: make(chan struct{}, 1)}
	c.subs[sub] = struct{}{}
	return sub, func() { c.mu.Lock(); delete(c.subs, sub); c.mu.Unlock() }
}
