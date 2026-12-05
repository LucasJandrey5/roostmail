package mail

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

// Common single-word queries can read the ordered exact postings. Stop only when
// enough distinct conversations are proven; otherwise use the complete query.
// This is an optimization, never a truncated fallback or a change in semantics.
func (s *Service) searchExactFirstPage(ctx context.Context, tx pgx.Tx, actor, inbox string, in SearchInput, word string, limit int, c cursor) (SearchPage, bool, error) {
	out := SearchPage{Items: []SearchHit{}}
	var term string
	var frequent bool
	e := tx.QueryRow(ctx, `SELECT mail_search_normalize($1),EXISTS(SELECT 1 FROM mail_search_terms WHERE inbox_id=$2::uuid AND term=mail_search_normalize($1) AND documents>=1000)`, word, inbox).Scan(&term, &frequent)
	if e != nil || !frequent {
		return out, false, e
	}
	rows, e := tx.Query(ctx, `SELECT v.message_id::text,m.thread_id::text,m.occurred_at,m.metadata,v.field,v.ordinal,m.is_favorite
 FROM mail_search_membership v JOIN mail_messages m ON m.id=v.message_id
 JOIN mail_search_documents d ON d.message_id=m.id AND d.revision=m.search_revision JOIN mail_threads t ON t.id=m.thread_id
 WHERE v.inbox_id=$1::uuid AND v.term=$2 AND m.inbox_id=$1::uuid
 AND (($3='' AND t.folder IN ('inbox','archive')) OR t.folder=$3 OR ($3='favorites' AND m.is_favorite) OR ($3='sent' AND m.direction='outbound' AND t.folder NOT IN ('spam','trash')))
 AND ($4='' OR d.senders @> ARRAY[$4]::text[]) AND ($5='' OR d.recipients @> ARRAY[$5]::text[])
 AND ($6::timestamptz IS NULL OR m.occurred_at>=$6) AND ($7::timestamptz IS NULL OR m.occurred_at<$7)
 AND (NOT $8 OR (m.direction='inbound' AND NOT EXISTS(SELECT 1 FROM mail_shared_reads r WHERE r.message_id=m.id)))
 AND (NOT $9 OR EXISTS(SELECT 1 FROM mail_attachments a WHERE a.message_id=m.id))
 ORDER BY v.field,v.occurred_at DESC,v.message_id LIMIT 512`, inbox, term, in.Folder, in.From, in.To, in.After, in.Before, in.Unread, in.Attachments)
	if e != nil {
		return out, false, e
	}
	type result struct {
		hit            SearchHit
		thread         string
		field, ordinal int
	}
	found := []result{}
	seen := map[string]bool{}
	for rows.Next() {
		var r result
		var metadata []byte
		e = rows.Scan(&r.hit.MessageID, &r.thread, &r.hit.OccurredAt, &metadata, &r.field, &r.ordinal, &r.hit.IsFavorite)
		if e != nil {
			rows.Close()
			return out, false, e
		}
		if seen[r.thread] {
			continue
		}
		seen[r.thread] = true
		var env Envelope
		if e = json.Unmarshal(metadata, &env); e != nil {
			rows.Close()
			return out, false, e
		}
		r.hit.Subject = env.Subject
		r.hit.Sender = readableAddress(env.From)
		r.hit.Match = "exact"
		found = append(found, r)
		if len(found) > limit {
			break
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, false, e
	}
	if len(found) <= limit {
		return out, false, nil
	}
	for _, r := range found[:limit] {
		r.hit.Thread, e = getThread(ctx, tx, actor, inbox, r.thread)
		if e != nil {
			return out, false, e
		}
		e = tx.QueryRow(ctx, `SELECT left(body,480) FROM mail_search_chunks WHERE message_id=$1::uuid AND ordinal=$2`, r.hit.MessageID, r.ordinal).Scan(&r.hit.Excerpt)
		if e != nil {
			return out, false, e
		}
		out.Items = append(out.Items, r.hit)
	}
	last := found[limit-1]
	c.AfterID = last.hit.MessageID
	c.AfterAt = last.hit.OccurredAt
	c.Tier = 0
	c.Cost = 0
	c.Score = int64(4 - last.field)
	out.NextCursor, e = s.sign(c)
	return out, true, e
}
