package mail

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

// Counts describe retained local work, independently of a recent provider probe.
// Callers must authorize the inbox before querying this internal diagnostic.
type CaptureHealth struct {
	Pending         int64      `json:"pending_observations"`
	Unavailable     int64      `json:"unavailable_observations"`
	Originals       int64      `json:"saved_originals"`
	RawBytes        int64      `json:"saved_bytes"`
	Converting      int64      `json:"pending_conversions"`
	Failed          int64      `json:"failed_conversions"`
	StorageFailures int64      `json:"storage_failures"`
	Oldest          *time.Time `json:"oldest_pending_at"`
	CatchingUp      bool       `json:"catching_up"`
}

type captureQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func ReadCaptureHealth(ctx context.Context, q captureQuery, inbox string) (CaptureHealth, error) {
	var h CaptureHealth
	e := q.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM mail_capture_items WHERE inbox_id=$1::uuid AND message_id IS NULL AND state='pending'),
 (SELECT count(*) FROM mail_capture_items WHERE inbox_id=$1::uuid AND message_id IS NULL AND state='unavailable'),
 (SELECT count(*) FROM mail_raw_sources WHERE inbox_id=$1::uuid),
 (SELECT COALESCE(sum(file_size),0) FROM mail_raw_sources WHERE inbox_id=$1::uuid),
 (SELECT count(*) FROM mail_raw_sources WHERE inbox_id=$1::uuid AND state='pending'),
 (SELECT count(*) FROM mail_raw_sources WHERE inbox_id=$1::uuid AND state='failed'),
 (SELECT count(*) FROM mail_capture_items WHERE inbox_id=$1::uuid AND error_code IN ('storage_unavailable','raw_storage_invalid')),
 (SELECT min(observed_at) FROM mail_capture_items WHERE inbox_id=$1::uuid AND message_id IS NULL AND state='pending'),
 EXISTS(SELECT 1 FROM hostinger_jobs j JOIN mail_sources s ON s.id=j.source_id WHERE s.inbox_id=$1::uuid AND j.kind='receiving' AND jsonb_typeof(j.cursor->'folders')='array')`, inbox).Scan(&h.Pending, &h.Unavailable, &h.Originals, &h.RawBytes, &h.Converting, &h.Failed, &h.StorageFailures, &h.Oldest, &h.CatchingUp)
	return h, e
}
