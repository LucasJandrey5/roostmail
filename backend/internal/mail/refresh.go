package mail

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// InboxCheck identifies a mailbox generation without exposing provider IDs.
// A completed revision can cover multiple coalesced refresh requests.
type InboxCheck struct {
	Scope     string     `json:"scope"`
	Revision  string     `json:"revision"`
	Completed string     `json:"completed"`
	State     string     `json:"state"`
	CheckedAt *time.Time `json:"checked_at"`
	RetryAt   *time.Time `json:"retry_at"`
}

const checkSource = ` FROM mail_sources s JOIN provider_connections c ON c.id=s.connection_id
 JOIN hostinger_connections p ON p.connection_id=c.id
 JOIN hostinger_mailboxes h ON h.source_id=s.id
 JOIN hostinger_jobs j ON j.source_id=s.id AND j.connection_id=c.id AND j.kind='receiving'
 WHERE s.inbox_id=$1::uuid AND h.available AND c.status='connected' AND c.credential IS NOT NULL
 AND p.priority_checks AND p.manual_checks AND j.generation=c.generation AND j.source_generation=s.generation`

func inboxCheck(ctx context.Context, tx pgx.Tx, inbox string) (*InboxCheck, error) {
	var out InboxCheck
	err := tx.QueryRow(ctx, `SELECT j.check_scope::text,j.requested::text,j.check_done::text,
 CASE WHEN p.cooldown_generation=c.generation AND p.cooldown_until>now() THEN 'delayed'
 WHEN j.requested=j.check_done THEN 'idle'
 WHEN j.error_code='provider_throttled' AND j.due_at>now() THEN 'delayed'
 WHEN j.error_code<>'' AND j.due_at>now() THEN 'failed'
 WHEN j.check_cursor IS NOT NULL OR (j.lease_until>now() AND j.check_started>j.check_done) THEN 'checking'
 ELSE 'queued' END,j.checked_at,
 CASE WHEN p.cooldown_generation=c.generation AND p.cooldown_until>now() THEN greatest(p.cooldown_until,j.due_at)
 WHEN j.error_code<>'' AND j.due_at>now() THEN j.due_at END`+checkSource, inbox).Scan(&out.Scope, &out.Revision, &out.Completed, &out.State, &out.CheckedAt, &out.RetryAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &out, err
}

func (s *Service) RefreshInbox(ctx context.Context, actor, inbox string) (*InboxCheck, error) {
	tx, access, err := s.begin(ctx, actor, inbox, true)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if !access.active {
		return nil, errSource
	}
	// Match ingestion lock order before taking the receiving job lock.
	if _, err = tx.Exec(ctx, `SELECT 1 FROM mail_sources WHERE inbox_id=$1 FOR SHARE`, inbox); err != nil {
		return nil, err
	}
	var job string
	var pending, recent, unclaimed bool
	err = tx.QueryRow(ctx, `SELECT j.id::text,j.requested>j.check_done,COALESCE(j.manual_at>now()-interval '10 seconds',false),
 j.requested>j.check_started`+checkSource+` FOR SHARE OF c,p,h,s FOR UPDATE OF j`, inbox).Scan(&job, &pending, &recent, &unclaimed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSource
	}
	if err != nil {
		return nil, err
	}
	// Share an outstanding request. If a listing has already started, a
	// fresh click may request one follow-up, subject to the same limits.
	if !pending || (!recent && !unclaimed) {
		if recent {
			return nil, errRefreshLimit
		}
		tag, e := tx.Exec(ctx, `INSERT INTO mail_refresh_limits(user_id) VALUES($1)
 ON CONFLICT(user_id) DO UPDATE SET requested_at=now()
 WHERE mail_refresh_limits.requested_at<=now()-interval '3 seconds'`, actor)
		if e != nil {
			return nil, e
		}
		if tag.RowsAffected() != 1 {
			return nil, errRefreshLimit
		}
		if _, err = tx.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1,manual_at=now(),error_code='' WHERE id=$1`, job); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, `SELECT pg_notify('roostmail_hostinger_wake','')`); err != nil {
			return nil, err
		}
	}
	result, err := inboxCheck(ctx, tx, inbox)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errSource
	}
	return result, tx.Commit(ctx)
}
