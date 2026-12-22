package hostinger

import (
	"context"
	"sync/atomic"
	"time"
)

// RequestTiming is scoped to one durable step. Concurrent source downloads
// contribute summed durations, never URLs, headers or message data.
type RequestTiming struct {
	Calls, Listings, Sources, Limited, WaitMS, HTTPMS, RetryMS atomic.Int64
}

type timingKey struct{}

func WithTiming(ctx context.Context, t *RequestTiming) context.Context {
	return context.WithValue(ctx, timingKey{}, t)
}

func (t *RequestTiming) limited(d time.Duration) {
	t.Limited.Add(1)
	for old := t.RetryMS.Load(); old < d.Milliseconds(); old = t.RetryMS.Load() {
		if t.RetryMS.CompareAndSwap(old, d.Milliseconds()) {
			break
		}
	}
}
