// Package signals carries best-effort wake-ups, never durable work or content.
package signals

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const Hostinger = "roostmail_hostinger_wake"
const Mail = "roostmail_mail_changed"

// Listen reserves one connection per process/channel, not per browser. A lost
// notification is harmless: PostgreSQL jobs and periodic local refresh recover.
// Empty payloads on (re)connection ask consumers to refresh durable state.
func Listen(ctx context.Context, db *pgxpool.Pool, channel string, receive func(string)) {
	for ctx.Err() == nil {
		listen(ctx, db, channel, receive)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func listen(ctx context.Context, db *pgxpool.Pool, channel string, receive func(string)) {
	conn, err := db.Acquire(ctx)
	if err != nil {
		return
	}
	defer func() {
		// A LISTEN connection must not reenter the ordinary query pool.
		closeCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = conn.Conn().Close(closeCtx)
		conn.Release()
	}()
	if _, err = conn.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize()); err != nil {
		return
	}
	receive("")
	for ctx.Err() == nil {
		n, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return
		}
		receive(n.Payload)
	}
}
