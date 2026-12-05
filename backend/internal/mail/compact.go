package mail

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Headers deliberately exclude bodies, recipient lists and attachment payloads.
// Fixed-size ranges let the client render a bounded window around any message.
type MessageHeader struct {
	ID              string    `json:"id"`
	InboxID         string    `json:"inbox_id"`
	ThreadID        string    `json:"thread_id"`
	From            *string   `json:"from"`
	Subject         *string   `json:"subject"`
	Preview         *string   `json:"preview"`
	Direction       string    `json:"direction"`
	OccurredAt      time.Time `json:"occurred_at"`
	IsRead          bool      `json:"is_read"`
	IsFavorite      bool      `json:"is_favorite"`
	HasAttachments  bool      `json:"has_attachments"`
	SenderAvatarURL *string   `json:"sender_avatar_url,omitempty"`
}
type HeaderPage struct {
	Thread        Thread          `json:"thread"`
	Items         []MessageHeader `json:"items"`
	Offset        int             `json:"offset"`
	Total         int             `json:"total"`
	FocusID       string          `json:"focus_id"`
	SnapshotToken string          `json:"snapshot_token"`
	ReadVersion   string          `json:"read_version"`
}

const headerPageSize = 50

func (s *Service) Headers(ctx context.Context, actor, inbox, thread, snapshot, anchor string, offset int) (HeaderPage, error) {
	out := HeaderPage{Items: []MessageHeader{}}
	tx, _, e := s.begin(ctx, actor, inbox, false)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if out.Thread, e = getThread(ctx, tx, actor, inbox, thread); e != nil {
		return out, e
	}
	if offset < 0 || offset%headerPageSize != 0 || (snapshot != "" && anchor != "") || (snapshot == "" && offset != 0) {
		return out, errInvalid
	}
	c := cursor{Kind: "snapshot", Actor: actor, Inbox: inbox, Thread: thread, Expires: s.now().Add(15 * time.Minute).Unix()}
	if snapshot != "" {
		if c, e = s.parse(snapshot, c); e != nil {
			return out, errSnapshot
		}
	} else if e = tx.QueryRow(ctx, `SELECT message_sequence FROM mail_inbox_state WHERE inbox_id=$1::uuid`, inbox).Scan(&c.Watermark); e != nil {
		return out, e
	}
	if out.ReadVersion, e = readVersion(ctx, tx, actor, inbox, thread); e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=$2::uuid AND ingest_sequence<=$3`, inbox, thread, c.Watermark).Scan(&out.Total); e != nil {
		return out, e
	}
	if snapshot == "" && out.Total > 0 {
		var at time.Time
		if anchor != "" {
			if !validID(anchor) {
				return out, errInvalid
			}
			e = tx.QueryRow(ctx, `SELECT id::text,occurred_at FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=$2::uuid AND ingest_sequence<=$3 AND id=$4::uuid`, inbox, thread, c.Watermark, anchor).Scan(&out.FocusID, &at)
		} else {
			e = tx.QueryRow(ctx, `SELECT m.id::text,m.occurred_at FROM mail_messages m WHERE m.inbox_id=$1::uuid AND m.thread_id=$2::uuid AND m.ingest_sequence<=$3 AND m.direction='inbound' AND NOT EXISTS(SELECT 1 FROM mail_shared_reads r WHERE r.message_id=m.id) ORDER BY m.occurred_at,m.id LIMIT 1`, inbox, thread, c.Watermark).Scan(&out.FocusID, &at)
			if errors.Is(e, pgx.ErrNoRows) {
				e = tx.QueryRow(ctx, `SELECT id::text,occurred_at FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=$2::uuid AND ingest_sequence<=$3 ORDER BY occurred_at DESC,id DESC LIMIT 1`, inbox, thread, c.Watermark).Scan(&out.FocusID, &at)
			}
		}
		if e != nil {
			return out, rowError(e)
		}
		var index int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=$2::uuid AND ingest_sequence<=$3 AND (occurred_at,id)<($4::timestamptz,$5::uuid)`, inbox, thread, c.Watermark, at, out.FocusID).Scan(&index); e != nil {
			return out, e
		}
		offset = index / headerPageSize * headerPageSize
	} else if anchor != "" {
		return out, errNotFound
	}
	if offset >= out.Total && offset != 0 {
		return out, errInvalid
	}
	out.Offset = offset
	if out.SnapshotToken, e = s.sign(c); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT m.id::text,m.direction,m.occurred_at,m.metadata->>'from',m.metadata->>'subject',left(m.text_body,240),
 (m.direction='outbound' OR EXISTS(SELECT 1 FROM mail_shared_reads r WHERE r.message_id=m.id)),m.is_favorite,
 EXISTS(SELECT 1 FROM mail_attachments a WHERE a.inbox_id=m.inbox_id AND a.message_id=m.id)
 FROM mail_messages m WHERE m.inbox_id=$1::uuid AND m.thread_id=$2::uuid AND m.ingest_sequence<=$3 ORDER BY m.occurred_at,m.id LIMIT 50 OFFSET $4`, inbox, thread, c.Watermark, offset)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		m := MessageHeader{InboxID: inbox, ThreadID: thread}
		if e = rows.Scan(&m.ID, &m.Direction, &m.OccurredAt, &m.From, &m.Subject, &m.Preview, &m.IsRead, &m.IsFavorite, &m.HasAttachments); e != nil {
			rows.Close()
			return out, e
		}
		m.From = readableAddress(m.From)
		m.SenderAvatarURL = avatarURL(Message{ID: m.ID, InboxID: inbox, Envelope: Envelope{From: m.From}})
		out.Items = append(out.Items, m)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func (s *Service) MessageBody(ctx context.Context, actor, inbox, thread, id, snapshot string) (Message, error) {
	var out Message
	tx, _, e := s.begin(ctx, actor, inbox, false)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = getThread(ctx, tx, actor, inbox, thread); e != nil {
		return out, e
	}
	if !validID(id) {
		return out, errNotFound
	}
	c, e := s.parse(snapshot, cursor{Kind: "snapshot", Actor: actor, Inbox: inbox, Thread: thread})
	if e != nil {
		return out, errSnapshot
	}
	out, e = scanMessage(tx.QueryRow(ctx, messageSelect+` AND m.id=$3::uuid AND m.ingest_sequence<=$4`, inbox, thread, id, c.Watermark))
	if e != nil {
		return out, rowError(e)
	}
	encoded, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	if len(encoded) > (12<<20)-4096 {
		out.Text = nil
		out.HTML = nil
		out.ContentState = "unavailable"
		out.ContentErrorCode = ptr("mail_content_too_large")
	}
	return out, tx.Commit(ctx)
}
