package mail

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	files FileStore
	db    *pgxpool.Pool
	key   []byte
	now   func() time.Time
}

func NewService(db *pgxpool.Pool, key []byte) *Service {
	return &Service{db: db, key: key, now: time.Now}
}

type authority struct{ admin, active, send bool }

// Readers use one database snapshot; writes hold authority rows through commit.
func (s *Service) begin(ctx context.Context, actor, inbox string, write bool) (pgx.Tx, authority, error) {
	var a authority
	if !validID(actor) || !validID(inbox) {
		return nil, a, errNotFound
	}
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	if write {
		opts = pgx.TxOptions{}
	}
	tx, e := s.db.BeginTx(ctx, opts)
	if e != nil {
		return nil, a, e
	}
	a, e = authorize(ctx, tx, actor, inbox, write)
	if e != nil {
		_ = tx.Rollback(ctx)
		return nil, a, e
	}
	return tx, a, nil
}
func authorize(ctx context.Context, tx pgx.Tx, actor, inbox string, lock bool) (authority, error) {
	a := authority{}
	suffix := ""
	if lock {
		suffix = " FOR SHARE"
	}
	e := tx.QueryRow(ctx, `SELECT role='admin' FROM users WHERE id=$1::uuid AND active`+suffix, actor).Scan(&a.admin)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, errNotFound
	}
	if e != nil {
		return a, e
	}
	e = tx.QueryRow(ctx, `SELECT active FROM inboxes WHERE id=$1::uuid`+suffix, inbox).Scan(&a.active)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, errNotFound
	}
	if e != nil {
		return a, e
	}
	if a.admin {
		a.send = a.active
		return a, nil
	}
	if !a.active {
		return a, errNotFound
	}
	e = tx.QueryRow(ctx, `SELECT can_send FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid`+suffix, inbox, actor).Scan(&a.send)
	if errors.Is(e, pgx.ErrNoRows) {
		return a, errNotFound
	}
	return a, e
}
func rowError(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return errNotFound
	}
	return e
}
func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
func stringsOrEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

const threadSelect = `SELECT t.id::text,t.inbox_id::text,t.subject,t.latest_sender,t.preview,t.last_activity_at,t.folder,t.folder_version::text,t.message_count,
 (SELECT count(*) FROM mail_messages m WHERE m.inbox_id=t.inbox_id AND m.thread_id=t.id AND m.direction='inbound'
 AND NOT EXISTS(SELECT 1 FROM mail_shared_reads r WHERE r.message_id=m.id)),t.has_outbound,t.has_attachments,
 (SELECT m.id::text FROM mail_messages m WHERE m.inbox_id=t.inbox_id AND m.thread_id=t.id ORDER BY m.occurred_at DESC,m.id DESC LIMIT 1),
 (SELECT m.id::text FROM mail_messages m WHERE m.inbox_id=t.inbox_id AND m.thread_id=t.id AND m.is_favorite ORDER BY m.occurred_at DESC,m.id DESC LIMIT 1),
 COALESCE((SELECT version FROM mail_shared_read_versions v WHERE v.inbox_id=t.inbox_id AND v.thread_id=t.id),0)::text
 FROM mail_threads t WHERE t.inbox_id=$1::uuid AND t.message_count>0`

func scanThread(row pgx.Row) (Thread, error) {
	var t Thread
	e := row.Scan(&t.ID, &t.InboxID, &t.Subject, &t.LatestSender, &t.Preview, &t.LastActivityAt, &t.Folder, &t.FolderVersion, &t.MessageCount, &t.UnreadMessageCount, &t.HasOutbound, &t.HasAttachments, &t.LatestMessageID, &t.FavoriteMessageID, &t.ReadVersion)
	t.HasUnread = t.UnreadMessageCount > 0
	t.LatestSender = readableAddress(t.LatestSender)
	return t, rowError(e)
}
func getThread(ctx context.Context, tx pgx.Tx, actor, inbox, thread string) (Thread, error) {
	if !validID(thread) {
		return Thread{}, errNotFound
	}
	return scanThread(tx.QueryRow(ctx, threadSelect+` AND t.id=$2::uuid`, inbox, thread))
}
func history(ctx context.Context, tx pgx.Tx, inbox string) (string, error) {
	var state string
	e := tx.QueryRow(ctx, `SELECT CASE
 WHEN EXISTS(SELECT 1 FROM mail_sources WHERE inbox_id=$1::uuid AND history_state<>'complete')
 THEN CASE WHEN EXISTS(SELECT 1 FROM mail_messages WHERE inbox_id=$1::uuid) THEN 'partial' ELSE COALESCE((SELECT history_state FROM mail_sources WHERE inbox_id=$1::uuid),'none') END
 WHEN EXISTS(SELECT 1 FROM mail_sources WHERE inbox_id=$1::uuid AND history_state='partial') THEN 'partial'
 WHEN EXISTS(SELECT 1 FROM mail_sources WHERE inbox_id=$1::uuid AND history_state='complete') THEN 'complete'
 WHEN EXISTS(SELECT 1 FROM mail_messages WHERE inbox_id=$1::uuid) THEN 'partial' ELSE 'none' END`, inbox).Scan(&state)
	return state, e
}
func pipelineStatus(ctx context.Context, tx pgx.Tx, inbox string) (StageStatus, StageStatus, StageStatus, StageStatus, error) {
	connection := StageStatus{State: "unbound"}
	history, receiving, sending := connection, connection, connection
	var active bool
	e := tx.QueryRow(ctx, `SELECT i.active,c.status,c.error_code,c.last_checked_at,
 s.history_status,s.history_error_code,s.history_updated_at,s.receiving_status,s.receiving_error_code,s.receiving_updated_at,
 s.sending_status,s.sending_error_code,s.sending_updated_at
 FROM mail_sources s JOIN inboxes i ON i.id=s.inbox_id JOIN provider_connections c ON c.id=s.connection_id WHERE s.inbox_id=$1::uuid`, inbox).Scan(&active, &connection.State, &connection.ErrorCode, &connection.UpdatedAt, &history.State, &history.ErrorCode, &history.UpdatedAt, &receiving.State, &receiving.ErrorCode, &receiving.UpdatedAt, &sending.State, &sending.ErrorCode, &sending.UpdatedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return connection, history, receiving, sending, nil
	}
	if e != nil {
		return connection, history, receiving, sending, e
	}
	if !active || connection.State != "connected" {
		reason := "connection_unavailable"
		if !active {
			reason = "inbox_inactive"
		}
		for _, stage := range []*StageStatus{&history, &receiving, &sending} {
			if stage.State != "not_implemented" {
				stage.State = "paused"
				stage.ErrorCode = reason
			}
		}
	}
	return connection, history, receiving, sending, nil
}
func (s *Service) Status(ctx context.Context, actor, inbox string) (Status, error) {
	out := Status{InboxID: inbox, Folders: []FolderCount{}}
	tx, authority, e := s.begin(ctx, actor, inbox, false)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if out.HistoryState, e = history(ctx, tx, inbox); e != nil {
		return out, e
	}
	if out.Connection, out.History, out.Receiving, out.Sending, e = pipelineStatus(ctx, tx, inbox); e != nil {
		return out, e
	}
	out.Capabilities = Capabilities{Read: true, OwnRead: true, SharedState: authority.active && authority.send, Draft: authority.active && authority.send}
	var implemented bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM hostinger_mailboxes h JOIN mail_sources s ON s.id=h.source_id WHERE s.inbox_id=$1::uuid AND h.available)`, inbox).Scan(&implemented)
	if e != nil {
		return out, e
	}
	out.Capabilities.Send = implemented && authority.send && authority.active && out.Connection.State == "connected"
	if implemented {
		h := &HostingerStatus{PollSeconds: 60}
		e = tx.QueryRow(ctx, `SELECT h.receiving_mode,h.callback_error,h.last_reconciled_at,h.last_callback_at,h.history_processed,h.history_total,h.history_passes,(SELECT count(*) FROM mail_messages m WHERE m.inbox_id=s.inbox_id AND m.direction='outbound'),p.history_status,p.receiving_status,p.history_phase,p.coverage,p.stored_messages,p.exceptions,p.last_progress_at,p.last_history_check_at,p.retry_at,p.exception_retry_at,p.last_error_code,p.last_http_status FROM hostinger_mailboxes h JOIN mail_sources s ON s.id=h.source_id JOIN hostinger_source_progress p ON p.source_id=s.id WHERE s.inbox_id=$1::uuid`, inbox).Scan(&h.Mode, &h.CallbackError, &h.LastReconciled, &h.LastCallback, &h.Processed, &h.Total, &h.Passes, &h.SentObserved, &out.History.State, &out.Receiving.State, &h.Progress.Phase, &h.Progress.Coverage, &h.Progress.Stored, &h.Progress.Exceptions, &h.Progress.LastProgress, &h.Progress.LastCheck, &h.Progress.RetryAt, &h.Progress.ExceptionRetryAt, &h.Progress.LastError, &h.Progress.HTTPStatus)
		if e != nil {
			return out, e
		}
		out.History.ErrorCode = ""
		if h.Progress.Phase == "retrying" {
			out.History.ErrorCode = h.Progress.LastError
		}
		if h.Progress.Phase == "partial" {
			out.History.ErrorCode = "hostinger_content_invalid"
		}
		if out.Receiving.State == "ready" {
			out.Receiving.ErrorCode = ""
		}
		h.Capture, e = ReadCaptureHealth(ctx, tx, inbox)
		if e != nil {
			return out, e
		}
		if authority.active {
			h.Check, e = inboxCheck(ctx, tx, inbox)
			if e != nil {
				return out, e
			}
		}
		out.Hostinger = h
		if out.Receiving.State == "ready" && h.LastReconciled != nil && time.Since(*h.LastReconciled) > 3*time.Minute {
			out.Receiving.State = "delayed"
		}
	}
	e = tx.QueryRow(ctx, `SELECT count(*),
 count(*) FILTER (WHERE t.folder='inbox' AND m.direction='inbound' AND NOT EXISTS(SELECT 1 FROM mail_shared_reads r WHERE r.message_id=m.id)),
 count(*) FILTER (WHERE m.direction='inbound'),count(*) FILTER (WHERE m.direction='outbound'),
 count(*) FILTER (WHERE m.is_favorite)
 FROM mail_messages m JOIN mail_threads t ON t.inbox_id=m.inbox_id AND t.id=m.thread_id
 WHERE m.inbox_id=$1::uuid`, inbox).Scan(&out.TotalMessages, &out.UnreadMessages, &out.ReceivedMessages, &out.SentMessages, &out.FavoriteMessages)
	if e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `WITH summaries AS (
 SELECT t.folder,t.has_outbound,count(*) AS total_messages,
 count(*) FILTER (WHERE m.direction='outbound') AS sent_messages,
 bool_or(m.direction='inbound' AND r.message_id IS NULL) AS unread
 FROM mail_threads t JOIN mail_messages m ON m.inbox_id=t.inbox_id AND m.thread_id=t.id
 LEFT JOIN mail_shared_reads r ON r.message_id=m.id
 WHERE t.inbox_id=$1::uuid AND t.message_count>0 GROUP BY t.id)
 SELECT f.folder,count(s.folder),count(s.folder) FILTER(WHERE s.unread),
 COALESCE(sum(CASE WHEN f.folder='sent' THEN s.sent_messages ELSE s.total_messages END),0) FROM
 (VALUES ('inbox',1),('sent',2),('archive',3),('spam',4),('trash',5)) f(folder,ordinal)
 LEFT JOIN summaries s ON (f.folder<>'sent' AND s.folder=f.folder) OR (f.folder='sent' AND s.has_outbound AND s.folder NOT IN ('spam','trash'))
 GROUP BY f.folder,f.ordinal ORDER BY f.ordinal`, inbox)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var f FolderCount
		if e = rows.Scan(&f.Folder, &f.TotalThreads, &f.UnreadThreads, &f.TotalMessages); e != nil {
			return out, e
		}
		out.Folders = append(out.Folders, f)
		if f.Folder == "inbox" {
			out.UnreadThreads = f.UnreadThreads
		}
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
