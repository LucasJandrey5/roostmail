package mail

import (
	"context"
	"encoding/json"
	"strconv"
	"time"
)

// Capture items are observations, not verified canonical message identities.
// They have independent pagination and never accept reading/organization writes.
type CaptureItem struct {
	ID         string    `json:"id"`
	InboxID    string    `json:"inbox_id"`
	Subject    *string   `json:"subject"`
	From       *string   `json:"from"`
	OccurredAt time.Time `json:"occurred_at"`
	Size       int64     `json:"size_bytes"`
	State      string    `json:"state"`
	Reason     string    `json:"reason"`
}
type CapturePage struct {
	Items      []CaptureItem `json:"items"`
	Total      int64         `json:"total"`
	Revision   string        `json:"revision"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

func (s *Service) Capture(ctx context.Context, actor, inbox, folder, token string, limit int) (CapturePage, error) {
	out := CapturePage{Items: []CaptureItem{}}
	tx, _, err := s.begin(ctx, actor, inbox, false)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if !folderOK(folder) || limit < 1 || limit > 50 {
		return out, errInvalid
	}
	var revision int64
	if err = tx.QueryRow(ctx, `SELECT capture_revision FROM mail_inbox_state WHERE inbox_id=$1::uuid`, inbox).Scan(&revision); err != nil {
		return out, err
	}
	out.Revision = strconv.FormatInt(revision, 10)
	c := cursor{Kind: "capture", Actor: actor, Inbox: inbox, Folder: folder, Limit: limit, Revision: revision}
	if token != "" {
		c, err = s.parse(token, c)
		if err != nil {
			return out, err
		}
		if c.Revision != revision {
			return out, errStale
		}
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM mail_capture_items WHERE inbox_id=$1::uuid AND destination=$2 AND message_id IS NULL`, inbox, folder).Scan(&out.Total); err != nil {
		return out, err
	}
	var afterAt, afterID any
	if c.AfterID != "" {
		afterAt, afterID = c.AfterAt, c.AfterID
	}
	rows, err := tx.Query(ctx, `SELECT id::text,inbox_id::text,metadata,occurred_at,reported_size,state,error_code FROM mail_capture_items WHERE inbox_id=$1::uuid AND destination=$2 AND message_id IS NULL AND ($3::timestamptz IS NULL OR (occurred_at,id)<($3::timestamptz,$4::uuid)) ORDER BY occurred_at DESC,id DESC LIMIT $5`, inbox, folder, afterAt, afterID, limit+1)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var item CaptureItem
		var data []byte
		var env Envelope
		if err = rows.Scan(&item.ID, &item.InboxID, &data, &item.OccurredAt, &item.Size, &item.State, &item.Reason); err != nil {
			return out, err
		}
		if err = json.Unmarshal(data, &env); err != nil {
			return out, err
		}
		item.Subject, item.From = plain(env.Subject, 16384), readableAddress(env.From)
		out.Items = append(out.Items, item)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows.Close()
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		last := out.Items[limit-1]
		c.AfterAt, c.AfterID = last.OccurredAt, last.ID
		out.NextCursor, err = s.sign(c)
		if err != nil {
			return out, err
		}
	}
	return out, tx.Commit(ctx)
}
