package providers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mail"
)

const HostingerPollInterval = time.Minute
const hostingerReconcileInterval = 15 * time.Minute

type hostingerJob struct {
	ID, CID, SID, Kind, Token, Remote, Inbox string
	Generation, SourceGeneration, Requested  int64
	Cursor                                   []byte
	Attempts                                 int
	Priority, Quick                          bool
	CheckCursor                              []byte
	InboxPath                                string
	Due                                      time.Time
	Hinted                                   *time.Time
	Blocked                                  bool
	Pace                                     float64
}

// ProcessHostingerOne uses one short durable claim. No transaction or connection
// credential lease spans a history scan or a remote request. Each lane has its
// own callers/capacity. Expired claims repeat safely through canonical ingestion.
func (s *Service) ProcessHostingerOne(ctx context.Context, kind, origin string) (bool, error) {
	j := hostingerJob{Token: id()}
	claim, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer claim.Rollback(ctx)
	if _, err = claim.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "roostmail/hostinger/lane/"+kind); err != nil {
		return false, err
	}
	capacity := 1
	if kind == "receiving" {
		capacity = 2
	}
	var running int
	if err = claim.QueryRow(ctx, `SELECT count(*) FROM hostinger_jobs WHERE kind=$1 AND lease_until>now()`, kind).Scan(&running); err != nil {
		return false, err
	}
	if running >= capacity {
		return false, nil
	}
	err = claim.QueryRow(ctx, `WITH candidate AS (
 SELECT j.id,policy.priority_checks,
 (j.kind='receiving' AND NOT j.yield_poll AND
    (j.check_cursor IS NOT NULL OR (policy.priority_checks AND j.requested>j.check_done))) AS quick,
 COALESCE(policy.cooldown_generation=j.generation AND policy.cooldown_until>now(),false) AS blocked,
 CASE WHEN j.kind='history' AND policy.cooldown_generation=j.generation AND policy.cooldown_until>now()-interval '5 minutes'
 THEN (least(5,policy.throttle_count) +
   CASE WHEN EXISTS(SELECT 1 FROM hostinger_connections other JOIN provider_connections pc ON pc.id=other.connection_id
     WHERE other.connection_id<>j.connection_id AND pc.generation=other.cooldown_generation
     AND other.cooldown_until>now()-interval '1 minute') THEN 2 ELSE 0 END)
   *greatest(0,1-extract(epoch FROM now()-policy.cooldown_until)/300)
 ELSE 0 END::float8 AS pace
 FROM hostinger_jobs j JOIN provider_connections c ON c.id=j.connection_id
 JOIN hostinger_connections policy ON policy.connection_id=c.id
 LEFT JOIN mail_sources m ON m.id=j.source_id LEFT JOIN inboxes i ON i.id=m.inbox_id
 LEFT JOIN hostinger_mailboxes h ON h.source_id=m.id
 WHERE j.kind=$1 AND j.due_at<=now() AND (j.lease_until IS NULL OR j.lease_until<now())
 AND c.credential IS NOT NULL AND c.status<>'disconnected' AND c.generation=j.generation
 AND (j.kind='discovery' OR m.generation=j.source_generation)
 AND (j.kind='content' OR policy.cooldown_generation IS DISTINCT FROM j.generation OR policy.cooldown_until<=now())
 AND (j.kind='discovery' OR (c.status='connected' AND i.active AND h.available))
 ORDER BY j.due_at - CASE WHEN j.kind='receiving' AND policy.priority_checks AND j.requested>j.check_done AND NOT j.yield_poll THEN interval '5 seconds' ELSE interval '0' END,j.id FOR UPDATE OF j SKIP LOCKED LIMIT 1)
 UPDATE hostinger_jobs j SET lease_token=$2::uuid,lease_until=now()+interval '90 seconds',
 check_started=CASE WHEN x.quick AND j.check_cursor IS NULL THEN j.requested ELSE j.check_started END
 FROM candidate x WHERE j.id=x.id
 RETURNING j.id::text,j.connection_id::text,COALESCE(j.source_id::text,''),j.kind,j.generation,j.source_generation,j.requested,j.cursor,j.attempts,x.priority_checks,x.quick,j.check_cursor,COALESCE(j.inbox_path,''),j.due_at,j.hinted_at,x.blocked,x.pace`, kind, j.Token).Scan(&j.ID, &j.CID, &j.SID, &j.Kind, &j.Generation, &j.SourceGeneration, &j.Requested, &j.Cursor, &j.Attempts, &j.Priority, &j.Quick, &j.CheckCursor, &j.InboxPath, &j.Due, &j.Hinted, &j.Blocked, &j.Pace)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = claim.Commit(ctx); err != nil {
		return false, err
	}
	started := time.Now()
	metrics := &host.RequestTiming{}
	workCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	workCtx = host.WithTiming(context.WithValue(workCtx, resumableKey{}, true), metrics)
	lane := kind
	if lane == "content" {
		lane = "history"
	}
	workCtx = context.WithValue(workCtx, hostingerLaneKey{}, lane)
	token, g, e := s.credential(workCtx, j.CID)
	delay := time.Second
	if e == nil && g != j.Generation {
		e = errCode("provider_connection_changed")
	}
	if e == nil && j.SID != "" {
		var current int64
		e = s.db.QueryRow(workCtx, `SELECT remote_inbox_id,inbox_id::text,generation FROM mail_sources WHERE id=$1::uuid`, j.SID).Scan(&j.Remote, &j.Inbox, &current)
		if e == nil && current != j.SourceGeneration {
			e = errCode("provider_connection_changed")
		}
	}
	if e == nil {
		switch kind {
		case "discovery":
			delay, e = s.hostingerDiscover(workCtx, j, token)
		case "webhook":
			delay, e = s.hostingerWebhook(workCtx, j, token, origin)
		case "content":
			delay, e = s.hostingerRetryContent(workCtx, j, token)
		case "history", "receiving":
			m := mail.NewService(s.db, s.key).WithFiles(s.files)
			if j.Quick {
				delay, e = s.checkInbox(workCtx, j, token, m)
			} else {
				delay, e = s.hostingerScan(workCtx, j, token, m)
			}
		}
	}
	code := ""
	if e != nil {
		code = safeCode(e)
		if kind == "history" {
			_, _ = s.db.Exec(ctx, `UPDATE hostinger_mailboxes h SET history_last_error=$3,history_http_status=$4 FROM mail_sources s,provider_connections c WHERE h.source_id=$1::uuid AND s.id=h.source_id AND s.generation=$2 AND c.id=s.connection_id AND c.generation=$5`, j.SID, j.SourceGeneration, code, host.Status(e), j.Generation)
		}
		delay = time.Duration(1<<min(j.Attempts, 6)) * 5 * time.Second
		if delay > 5*time.Minute {
			delay = 5 * time.Minute
		}
		var remote *host.Error
		if errors.As(e, &remote) && remote.Kind == "provider_throttled" {
			delay = remote.RetryAfter
		}
		if code == "provider_credentials" {
			_, _ = s.db.Exec(ctx, `UPDATE provider_connections SET status='restricted',error_code=$3 WHERE id=$1::uuid AND generation=$2`, j.CID, j.Generation, code)
		}
		if j.SID != "" && (kind == "history" || kind == "receiving") {
			column := "history"
			state := "failed"
			if kind == "receiving" {
				column = "receiving"
				state = "delayed"
			}
			_, _ = s.db.Exec(ctx, `UPDATE mail_sources SET `+column+`_status=$3,`+column+`_error_code=$4,`+column+`_updated_at=now() WHERE id=$1::uuid AND generation=$2`, j.SID, j.SourceGeneration, state, code)
		}
	}
	// Count real HTTP responses only. A concurrent waiter that yielded to
	// Redis shares the deadline and must not amplify the backoff.
	if metrics.Limited.Load() > 0 {
		cooldown, err := s.recordThrottle(ctx, j, time.Duration(metrics.RetryMS.Load())*time.Millisecond)
		if err != nil {
			// The Redis gate already saw the provider response. Release this
			// lease even if persisting the extended window failed.
			cooldown = time.Duration(metrics.RetryMS.Load()) * time.Millisecond
			e = err
			code = "provider_throttled"
		}
		if s.hostinger.Gate != nil {
			s.hostinger.Gate.Cooldown(ctx, token, cooldown)
		}
		delay = max(delay, cooldown)
	}
	if metrics.Calls.Load() > 0 && j.Pace > 0 {
		delay = max(delay, time.Duration(j.Pace*float64(time.Second)))
	}
	if e != nil || j.Quick || time.Since(j.Due) > 5*time.Second || metrics.WaitMS.Load() > 500 {
		var age int64
		if j.Hinted != nil {
			age = time.Since(*j.Hinted).Milliseconds()
		}
		slog.Info("Hostinger job step", "lane", kind, "priority", j.Quick, "queue_ms", started.Sub(j.Due).Milliseconds(), "hint_age_ms", age, "elapsed_ms", time.Since(started).Milliseconds(), "requests", metrics.Calls.Load(), "listings", metrics.Listings.Load(), "sources", metrics.Sources.Load(), "wait_ms", metrics.WaitMS.Load(), "http_ms", metrics.HTTPMS.Load(), "limited", metrics.Limited.Load(), "result", code, "delay_ms", delay.Milliseconds())
	}
	// While a check owns the job, poll_at preserves the normal schedule.
	// A new revision always survives a concurrent claim. A due regular step
	// can run between checks even under an unbroken stream of hints.
	_, finish := s.db.Exec(ctx, `UPDATE hostinger_jobs SET
 due_at=CASE WHEN requested>$3 OR (kind='receiving' AND $6 AND requested>check_done AND $5='') THEN now() ELSE now()+$4*interval '1 second' END,
 yield_poll=CASE WHEN $7 AND $5<>'' THEN COALESCE(poll_at<=now(),true) WHEN $7 THEN yield_poll ELSE false END,
 poll_at=CASE WHEN $7 AND requested>check_done THEN poll_at WHEN kind='receiving' AND requested>check_done AND $6 THEN now()+$4*interval '1 second' END,
 lease_token=NULL,lease_until=NULL,error_code=$5,attempts=CASE WHEN $5='' THEN 0 ELSE LEAST(attempts+1,20) END WHERE id=$1::uuid AND lease_token=$2::uuid`, j.ID, j.Token, j.Requested, delay.Seconds(), code, j.Priority, j.Quick)
	if e != nil {
		return true, e
	}
	return true, finish
}
func (s *Service) hostingerDiscover(ctx context.Context, j hostingerJob, token string) (time.Duration, error) {
	a, e := s.hostinger.Account(ctx, token)
	if e != nil {
		return time.Minute, e
	}
	var saved string
	e = s.db.QueryRow(ctx, `SELECT order_id FROM hostinger_connections WHERE connection_id=$1::uuid`, j.CID).Scan(&saved)
	if e != nil {
		return time.Minute, e
	}
	if saved != "" && saved != a.OrderID {
		return time.Minute, errCode("provider_rotation_mismatch")
	}
	tag, e := s.db.Exec(ctx, `UPDATE provider_connections SET status='connected',error_code='' WHERE id=$1::uuid AND generation=$2 AND credential IS NOT NULL AND status<>'disconnected'`, j.CID, j.Generation)
	if e != nil {
		return time.Minute, e
	}
	if tag.RowsAffected() != 1 {
		return time.Minute, errCode("provider_connection_changed")
	}
	// Validate this generation again before each binding and every durable write.
	conflicts := []map[string]string{}
	accessible := []string{}
	for _, b := range a.Mailboxes {
		binding, err := s.linkMailbox(ctx, "", j.CID, j.Generation, Mailbox{b.ResourceID, b.Address, string([]rune(b.Address)[:min(100, len([]rune(b.Address)))])}, true)
		if err != nil {
			if safeCode(err) == "provider_conflict" || safeCode(err) == "provider_invalid_input" {
				conflicts = append(conflicts, map[string]string{"address": b.Address, "code": safeCode(err)})
				continue
			}
			return time.Minute, err
		}
		accessible = append(accessible, binding.SourceID)
		tx, err := s.db.Begin(ctx)
		if err != nil {
			return time.Minute, err
		}
		var gen int64
		err = tx.QueryRow(ctx, `SELECT s.generation FROM provider_connections c JOIN mail_sources s ON s.connection_id=c.id WHERE c.id=$1::uuid AND c.generation=$2 AND c.status='connected' AND s.id=$3::uuid FOR SHARE OF c FOR UPDATE OF s`, j.CID, j.Generation, binding.SourceID).Scan(&gen)
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO hostinger_mailboxes(source_id) VALUES($1::uuid) ON CONFLICT(source_id) DO UPDATE SET available=true`, binding.SourceID)
		}
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO hostinger_jobs(connection_id,source_id,kind,generation,source_generation) SELECT $1::uuid,$2::uuid,k,$3,$4 FROM unnest(ARRAY['receiving','history','webhook','content']) k ON CONFLICT(source_id,kind) WHERE source_id IS NOT NULL DO UPDATE SET generation=EXCLUDED.generation,source_generation=EXCLUDED.source_generation,cursor=CASE WHEN (hostinger_jobs.generation<>EXCLUDED.generation OR hostinger_jobs.source_generation<>EXCLUDED.source_generation) THEN '{}'::jsonb ELSE hostinger_jobs.cursor END,lease_token=CASE WHEN (hostinger_jobs.generation<>EXCLUDED.generation OR hostinger_jobs.source_generation<>EXCLUDED.source_generation) THEN NULL ELSE hostinger_jobs.lease_token END,lease_until=CASE WHEN (hostinger_jobs.generation<>EXCLUDED.generation OR hostinger_jobs.source_generation<>EXCLUDED.source_generation) THEN NULL ELSE hostinger_jobs.lease_until END,due_at=CASE WHEN (hostinger_jobs.generation<>EXCLUDED.generation OR hostinger_jobs.source_generation<>EXCLUDED.source_generation) THEN now() ELSE hostinger_jobs.due_at END`, j.CID, binding.SourceID, j.Generation, gen)
		}
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE mail_sources SET history_status=CASE WHEN history_status IN ('not_implemented','paused') THEN 'pending' ELSE history_status END,receiving_status=CASE WHEN receiving_status IN ('not_implemented','paused') THEN 'pending' ELSE receiving_status END,sending_status=CASE WHEN sending_status IN ('not_implemented','paused') THEN 'pending' ELSE sending_status END WHERE id=$1::uuid`, binding.SourceID)
		}
		if err == nil {
			err = tx.Commit(ctx)
		} else {
			_ = tx.Rollback(ctx)
		}
		if err != nil {
			return time.Minute, err
		}
	}
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return time.Minute, e
	}
	defer tx.Rollback(ctx)
	var valid bool
	e = tx.QueryRow(ctx, `SELECT generation=$2 AND credential IS NOT NULL AND status<>'disconnected' FROM provider_connections WHERE id=$1::uuid FOR UPDATE`, j.CID, j.Generation).Scan(&valid)
	if e != nil {
		return time.Minute, e
	}
	if !valid {
		return time.Minute, errCode("provider_connection_changed")
	}
	_, e = tx.Exec(ctx, `WITH disabled AS (UPDATE hostinger_mailboxes h SET available=false FROM mail_sources s WHERE s.id=h.source_id AND s.connection_id=$1::uuid AND h.available AND NOT(s.id::text=ANY($2::text[])) RETURNING h.source_id)
 UPDATE mail_sources SET generation=generation+1 WHERE id IN (SELECT source_id FROM disabled)`, j.CID, accessible)
	if e != nil {
		return time.Minute, e
	}
	_, e = tx.Exec(ctx, `UPDATE mail_sources s SET receiving_status='paused',receiving_error_code='hostinger_mailbox_inaccessible',sending_status='paused',sending_error_code='hostinger_mailbox_inaccessible',history_status='paused' FROM hostinger_mailboxes h WHERE h.source_id=s.id AND s.connection_id=$1::uuid AND NOT h.available`, j.CID)
	if e != nil {
		return time.Minute, e
	}
	b, _ := json.Marshal(conflicts)
	_, e = tx.Exec(ctx, `UPDATE hostinger_connections SET order_id=$2,discovered_at=now(),discovery_errors=$3,next_discovery_at=now()+interval '5 minutes' WHERE connection_id=$1::uuid`, j.CID, a.OrderID, b)
	if e != nil {
		return time.Minute, e
	}
	_, e = tx.Exec(ctx, `UPDATE provider_connections SET status='connected',error_code='',last_checked_at=now() WHERE id=$1::uuid`, j.CID)
	if e != nil {
		return time.Minute, e
	}
	return 5 * time.Minute, tx.Commit(ctx)
}
func (s *Service) saveHostingerCursor(ctx context.Context, j hostingerJob, c any) error {
	b, e := json.Marshal(c)
	if e != nil {
		return e
	}
	scan, isScan := c.(hostingerScan)
	// Keep the same source-before-job lock order as captureFence.
	tag, e := s.db.Exec(ctx, `WITH locked AS MATERIALIZED (
 SELECT id,generation FROM mail_sources WHERE id=$10::uuid FOR UPDATE), saved AS (
 UPDATE hostinger_jobs j SET cursor=$3 FROM provider_connections p,locked s WHERE j.id=$1::uuid AND j.lease_token=$2::uuid AND p.id=j.connection_id AND p.generation=j.generation AND p.status='connected' AND j.generation=$4 AND s.id=j.source_id AND s.generation=j.source_generation AND j.source_generation=$5 RETURNING j.source_id), source_state AS (
 UPDATE mail_sources s SET history_status='running',history_error_code='',history_updated_at=now() FROM saved WHERE s.id=saved.source_id AND $6 RETURNING s.id)
 UPDATE hostinger_mailboxes h SET
 history_processed=CASE WHEN $6 THEN $7 ELSE h.history_processed END,
 history_total=CASE WHEN $6 THEN $8 ELSE h.history_total END,
 history_passes=CASE WHEN $6 THEN $9 ELSE h.history_passes END,
 history_progress_at=CASE WHEN $6 THEN now() ELSE h.history_progress_at END
 FROM saved WHERE h.source_id=saved.source_id`, j.ID, j.Token, b, j.Generation, j.SourceGeneration, isScan && j.Kind == "history" && scan.Folders != nil, scan.Processed, scan.Total, scan.Pass, j.SID)
	if e == nil && tag.RowsAffected() != 1 {
		return errCode("provider_connection_changed")
	}
	return e
}
