package mail

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

func folderOK(folder string) bool {
	return folder == "inbox" || folder == "sent" || folder == "archive" || folder == "spam" || folder == "trash"
}
func viewOK(folder string) bool { return folder == "favorites" || folderOK(folder) }

func (s *Service) Threads(ctx context.Context, actor, inbox, folder, token string, limit int) (ThreadPage, error) {
	out := ThreadPage{Items: []Thread{}}
	tx, _, e := s.begin(ctx, actor, inbox, false)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if !viewOK(folder) || limit < 1 || limit > 100 {
		return out, errInvalid
	}
	var revision int64
	if e = tx.QueryRow(ctx, `SELECT list_revision FROM mail_inbox_state WHERE inbox_id=$1::uuid`, inbox).Scan(&revision); e != nil {
		return out, e
	}
	out.ListRevision = strconv.FormatInt(revision, 10)
	if out.HistoryState, e = history(ctx, tx, inbox); e != nil {
		return out, e
	}
	c := cursor{Kind: "threads", Actor: actor, Inbox: inbox, Folder: folder, Limit: limit, Revision: revision}
	if token != "" {
		if c, e = s.parse(token, c); e != nil {
			return out, e
		}
		if c.Revision != revision {
			return out, errStale
		}
	}
	var afterAt any
	var afterID any
	if c.AfterID != "" {
		afterAt = c.AfterAt
		afterID = c.AfterID
	}
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM mail_threads t WHERE t.inbox_id=$1::uuid AND (($2='favorites' AND EXISTS(SELECT 1 FROM mail_messages f WHERE f.inbox_id=t.inbox_id AND f.thread_id=t.id AND f.is_favorite)) OR ($2='sent' AND t.has_outbound AND t.folder NOT IN ('spam','trash')) OR ($2<>'sent' AND t.folder=$2))`, inbox, folder).Scan(&out.TotalThreads); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, threadSelect+` AND (($2='favorites' AND EXISTS(SELECT 1 FROM mail_messages f WHERE f.inbox_id=t.inbox_id AND f.thread_id=t.id AND f.is_favorite)) OR ($2='sent' AND t.has_outbound AND t.folder NOT IN ('spam','trash')) OR ($2<>'sent' AND t.folder=$2))
 AND ($3::timestamptz IS NULL OR (t.last_activity_at,t.id)<($3::timestamptz,$4::uuid)) ORDER BY t.last_activity_at DESC,t.id DESC LIMIT $5`, inbox, folder, afterAt, afterID, limit+1)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		t, e := scanThread(rows)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, t)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	rows.Close()
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		last := out.Items[limit-1]
		c.AfterAt = last.LastActivityAt
		c.AfterID = last.ID
		if out.NextCursor, e = s.sign(c); e != nil {
			return out, e
		}
	}
	return out, tx.Commit(ctx)
}

const messageSelect = `SELECT m.id::text,m.inbox_id::text,m.thread_id::text,m.direction,m.occurred_at,m.metadata,
 (m.direction='outbound' OR EXISTS(SELECT 1 FROM mail_shared_reads r WHERE r.message_id=m.id)),
 m.is_favorite,m.content_state,NULLIF(m.content_error_code,''),m.text_body,m.html_body,
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',a.id,'filename',a.filename,'content_type',a.content_type,'size_bytes',a.size_bytes,'content_id',a.content_id) ORDER BY a.id)
 FROM mail_attachments a WHERE a.inbox_id=m.inbox_id AND a.message_id=m.id),'[]'::jsonb)
 FROM mail_messages m WHERE m.inbox_id=$1::uuid AND m.thread_id=$2::uuid`

func scanMessage(row pgx.Row) (Message, error) {
	var m Message
	var envelope, attachments []byte
	e := row.Scan(&m.ID, &m.InboxID, &m.ThreadID, &m.Direction, &m.OccurredAt, &envelope, &m.IsRead, &m.IsFavorite, &m.ContentState, &m.ContentErrorCode, &m.Text, &m.HTML, &attachments)
	if e != nil {
		return m, e
	}
	if e = json.Unmarshal(envelope, &m.Envelope); e != nil {
		return m, e
	}
	m.Envelope.readableAddresses()
	m.SenderAvatarURL = avatarURL(m)
	e = json.Unmarshal(attachments, &m.Attachments)
	for i := range m.Attachments {
		a := &m.Attachments[i]
		a.DownloadURL = ptr("/api/v1/inboxes/" + m.InboxID + "/messages/" + m.ID + "/attachments/" + a.ID + "/download")
		if previewType(a.ContentType) {
			a.PreviewURL = ptr("/api/v1/inboxes/" + m.InboxID + "/messages/" + m.ID + "/attachments/" + a.ID + "/preview")
		}
	}
	return m, e
}
func readVersion(ctx context.Context, tx pgx.Tx, actor, inbox, thread string) (string, error) {
	var v string
	e := tx.QueryRow(ctx, `SELECT COALESCE((SELECT version FROM mail_shared_read_versions WHERE inbox_id=$1::uuid AND thread_id=$2::uuid),0)::text`, inbox, thread).Scan(&v)
	return v, e
}

type MessageSelection struct {
	Anchor string
	Start  string
}

func (s *Service) Messages(ctx context.Context, actor, inbox, thread, token string, limit int, selection ...MessageSelection) (MessagePage, error) {
	out := MessagePage{Items: []Message{}}
	tx, _, e := s.begin(ctx, actor, inbox, false)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if out.Thread, e = getThread(ctx, tx, actor, inbox, thread); e != nil {
		return out, e
	}
	if limit < 1 || limit > 50 {
		return out, errInvalid
	}
	var anchor, start string
	if len(selection) > 0 {
		anchor, start = selection[0].Anchor, selection[0].Start
	}
	if (start != "" && start != "unread_or_latest") || (start != "" && anchor != "") || (token != "" && (start != "" || anchor != "")) {
		return out, errInvalid
	}
	if out.ReadVersion, e = readVersion(ctx, tx, actor, inbox, thread); e != nil {
		return out, e
	}
	c := cursor{Kind: "messages", Actor: actor, Inbox: inbox, Thread: thread, Limit: limit, Expires: s.now().Add(15 * time.Minute).Unix()}
	if token != "" {
		if c, e = s.parse(token, c); e != nil {
			return out, e
		}
	} else if e = tx.QueryRow(ctx, `SELECT message_sequence FROM mail_inbox_state WHERE inbox_id=$1::uuid`, inbox).Scan(&c.Watermark); e != nil {
		return out, e
	}
	inclusive := false
	if start != "" {
		// Select within the same authorized snapshot; do not fetch skipped bodies.
		e = tx.QueryRow(ctx, `SELECT m.id::text,m.occurred_at FROM mail_messages m
 WHERE m.inbox_id=$1::uuid AND m.thread_id=$2::uuid AND m.ingest_sequence<=$3
 AND m.direction='inbound' AND NOT EXISTS(SELECT 1 FROM mail_shared_reads r WHERE r.message_id=m.id)
 ORDER BY m.occurred_at,m.id LIMIT 1`, inbox, thread, c.Watermark).Scan(&c.AfterID, &c.AfterAt)
		if errors.Is(e, pgx.ErrNoRows) {
			e = tx.QueryRow(ctx, `SELECT id::text,occurred_at FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=$2::uuid AND ingest_sequence<=$3 ORDER BY occurred_at DESC,id DESC LIMIT 1`, inbox, thread, c.Watermark).Scan(&c.AfterID, &c.AfterAt)
		}
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
		inclusive = c.AfterID != ""
	}
	if anchor != "" {
		if !validID(anchor) {
			return out, errInvalid
		}
		e = tx.QueryRow(ctx, `SELECT id::text,occurred_at FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=$2::uuid AND id=$3::uuid AND ingest_sequence<=$4`, inbox, thread, anchor, c.Watermark).Scan(&c.AfterID, &c.AfterAt)
		if e != nil {
			return out, rowError(e)
		}
		inclusive = true
	}
	initialCursor := c
	if c.AfterID != "" && !c.Backwards {
		var hasEarlier bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=$2::uuid AND ingest_sequence<=$3 AND (occurred_at,id)<($4::timestamptz,$5::uuid))`, inbox, thread, c.Watermark, c.AfterAt, c.AfterID).Scan(&hasEarlier)
		if e != nil {
			return out, e
		}
		if hasEarlier {
			before := c
			before.Backwards = true
			if out.PreviousCursor, e = s.sign(before); e != nil {
				return out, e
			}
		}
	}
	if out.SnapshotToken, e = s.sign(cursor{Kind: "snapshot", Actor: actor, Inbox: inbox, Thread: thread, Watermark: c.Watermark, Expires: c.Expires}); e != nil {
		return out, e
	}
	// Fetch one body at a time; the JSON budget includes escaping and metadata.
	base, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	pageOverhead := len(base) + 2200 // Includes the continuation token and JSON punctuation.
	size := pageOverhead
	for len(out.Items) < limit+1 {
		var at any
		var id any
		if c.AfterID != "" {
			at = c.AfterAt
			id = c.AfterID
		}
		comparison, order := ">", "m.occurred_at,m.id"
		if inclusive {
			comparison = ">="
		}
		if c.Backwards {
			comparison = "<"
			order = "m.occurred_at DESC,m.id DESC"
		}
		rows, e := tx.Query(ctx, messageSelect+` AND m.ingest_sequence<=$3 AND ($4::timestamptz IS NULL OR (m.occurred_at,m.id)`+comparison+`($4::timestamptz,$5::uuid)) ORDER BY `+order+` LIMIT 1`, inbox, thread, c.Watermark, at, id)
		inclusive = false
		if e != nil {
			return out, e
		}
		if !rows.Next() {
			e = rows.Err()
			rows.Close()
			if e != nil {
				return out, e
			}
			break
		}
		m, e := scanMessage(rows)
		rows.Close()
		if e != nil {
			return out, e
		}
		encoded, e := json.Marshal(m)
		if e != nil {
			return out, e
		}
		if len(encoded) > (12<<20)-pageOverhead {
			m.Text = nil
			m.HTML = nil
			m.ContentState = "unavailable"
			m.ContentErrorCode = ptr("mail_content_too_large")
			encoded, e = json.Marshal(m)
			if e != nil {
				return out, e
			}
		}
		if len(out.Items) == limit || size+len(encoded) > 12<<20 {
			next, e := s.sign(c)
			if e != nil {
				return out, e
			}
			if c.Backwards {
				out.PreviousCursor = next
			} else {
				out.NextCursor = next
			}
			break
		}
		out.Items = append(out.Items, m)
		size += len(encoded) + 1
		c.AfterID = m.ID
		c.AfterAt = m.OccurredAt
	}
	if c.Backwards {
		slices.Reverse(out.Items)
		initialCursor.Backwards = false
		if len(out.Items) > 0 {
			last := out.Items[len(out.Items)-1]
			initialCursor.AfterID = last.ID
			initialCursor.AfterAt = last.OccurredAt
		}
		out.NextCursor, e = s.sign(initialCursor)
		if e != nil {
			return out, e
		}
	}
	return out, tx.Commit(ctx)
}
