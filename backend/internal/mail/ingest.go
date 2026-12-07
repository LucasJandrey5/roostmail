package mail

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

func plain(value *string, limit int) *string {
	if value == nil {
		return nil
	}
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, *value)
	words := strings.Fields(clean)
	clean = strings.Join(words, " ")
	r := []rune(clean)
	if len(r) > limit {
		clean = string(r[:limit])
	}
	return &clean
}
func bounded(value *string, limit int) bool {
	return value == nil || utf8.RuneCountInString(*value) <= limit
}
func prepare(m IncomingMessage) (Envelope, []byte, string, error) {
	env := Envelope{m.From, stringsOrEmpty(m.To), stringsOrEmpty(m.CC), stringsOrEmpty(m.BCC), stringsOrEmpty(m.ReplyTo), m.Subject, m.MessageID}
	if !validRemoteID(m.ID) || m.ReceivedAt.IsZero() || (m.Direction != "inbound" && m.Direction != "outbound") {
		return env, nil, "", code("sync_failed")
	}
	if len(m.To)+len(m.CC)+len(m.BCC)+len(m.ReplyTo) > 1000 || len(m.Attachments) > 100 {
		return env, nil, "", code("sync_failed")
	}
	if !bounded(m.From, 2048) || !bounded(m.Subject, 16384) || !bounded(m.MessageID, 2048) {
		return env, nil, "", code("sync_failed")
	}
	for _, addresses := range [][]string{m.To, m.CC, m.BCC, m.ReplyTo} {
		for _, address := range addresses {
			if !bounded(&address, 2048) {
				return env, nil, "", code("sync_failed")
			}
		}
	}
	seen := map[string]bool{}
	for _, a := range m.Attachments {
		if a.ID == "" || len(a.ID) > 255 || seen[a.ID] || (a.Size != nil && (*a.Size < 0 || *a.Size > 9007199254740991)) || !bounded(a.Filename, 4096) || !bounded(a.ContentType, 255) || !bounded(a.ContentID, 1024) {
			return env, nil, "", code("sync_failed")
		}
		seen[a.ID] = true
	}
	b, e := json.Marshal(env)
	if e != nil {
		return env, nil, "", e
	}
	a, e := json.Marshal(m.Attachments)
	if e != nil {
		return env, nil, "", e
	}
	if len(b)+len(a) > 256<<10 {
		return env, nil, "", code("sync_failed")
	}
	size := 0
	if m.Text != nil {
		size += len(*m.Text)
	}
	if m.HTML != nil {
		size += len(*m.HTML)
	}
	reason := m.ContentError
	if reason != "" && reason != "mail_content_too_large" && reason != "mail_content_invalid" {
		return env, nil, "", code("sync_failed")
	}
	if size > 8<<20 {
		reason = "mail_content_too_large"
	}
	return env, b, reason, nil
}
func (s *Service) ingest(ctx context.Context, tx pgx.Tx, src source, rt IncomingThread, m IncomingMessage) error {
	if !validRemoteID(rt.ID) || !folderOK(rt.Folder) {
		return code("mail_invalid_request")
	}
	env, metadata, reason, e := prepare(m)
	if e != nil {
		return e
	}
	var seq int64
	e = tx.QueryRow(ctx, `SELECT message_sequence FROM mail_inbox_state WHERE inbox_id=$1::uuid FOR UPDATE`, src.InboxID).Scan(&seq)
	if e != nil {
		return e
	}
	folder := rt.Folder
	if folder == "sent" {
		folder = "inbox"
	}
	// Seed only once. Provider folder/seen flags never overwrite local state.
	_, e = tx.Exec(ctx, `INSERT INTO mail_threads(inbox_id,source_id,remote_thread_id,folder,last_activity_at,archive_cutoff_at)
 VALUES($1::uuid,$2::uuid,$3,$4,$5,CASE WHEN $4='archive' THEN GREATEST(now(),$6::timestamptz,$5::timestamptz) ELSE NULL END)
 ON CONFLICT(source_id,remote_thread_id) DO NOTHING`, src.InboxID, src.ID, rt.ID, folder, m.ReceivedAt, optionalTime(rt.ReceivedAt))
	if e != nil {
		return e
	}
	var thread string
	var cutoff *time.Time
	e = tx.QueryRow(ctx, `SELECT id::text,folder,archive_cutoff_at FROM mail_threads WHERE source_id=$1::uuid AND remote_thread_id=$2 FOR UPDATE`, src.ID, rt.ID).Scan(&thread, &folder, &cutoff)
	if e != nil {
		return e
	}
	var mid, existingThread string
	e = tx.QueryRow(ctx, `SELECT id::text,thread_id::text FROM mail_messages WHERE source_id=$1::uuid AND remote_message_id=$2`, src.ID, m.ID).Scan(&mid, &existingThread)
	fresh := errors.Is(e, pgx.ErrNoRows)
	if e != nil && !fresh {
		return e
	}
	if !fresh && existingThread != thread {
		return code("sync_failed")
	}
	content := "available"
	text, html := m.Text, m.HTML
	if reason != "" {
		content = "unavailable"
		text = nil
		html = nil
	}
	if fresh {
		seq++
		e = tx.QueryRow(ctx, `INSERT INTO mail_messages(inbox_id,source_id,thread_id,remote_message_id,ingest_sequence,occurred_at,direction,metadata,text_body,html_body,content_state,content_error_code)
 VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id::text`, src.InboxID, src.ID, thread, m.ID, seq, m.ReceivedAt, m.Direction, metadata, text, html, content, reason).Scan(&mid)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE mail_inbox_state SET message_sequence=$2 WHERE inbox_id=$1::uuid`, src.InboxID, seq)
		if e != nil {
			return e
		}
	} else {
		// A failed later fetch must never erase an available body. Identity/order stay immutable.
		_, e = tx.Exec(ctx, `UPDATE mail_messages SET metadata=$2,text_body=CASE WHEN $5='available' THEN $3 ELSE text_body END,
 html_body=CASE WHEN $5='available' THEN $4 ELSE html_body END,
 content_error_code=CASE WHEN $5='available' OR content_state='unavailable' THEN $6 ELSE content_error_code END,
 content_state=CASE WHEN $5='available' THEN $5 ELSE content_state END,updated_at=now() WHERE id=$1::uuid`, mid, metadata, text, html, content, reason)
		if e != nil {
			return e
		}
	}
	for _, a := range m.Attachments {
		var thumbnail, preview []byte
		if a.Preview != nil {
			thumbnail, preview = a.Preview.Thumbnail, a.Preview.Image
		}
		_, e = tx.Exec(ctx, `INSERT INTO mail_attachments(message_id,inbox_id,thread_id,remote_attachment_id,filename,content_type,size_bytes,content_id,preview_checked,thumbnail_png,preview_png)
 VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(message_id,remote_attachment_id) DO UPDATE SET filename=EXCLUDED.filename,content_type=EXCLUDED.content_type,size_bytes=EXCLUDED.size_bytes,content_id=EXCLUDED.content_id,
 preview_checked=mail_attachments.preview_checked OR EXCLUDED.preview_checked,
 thumbnail_png=COALESCE(EXCLUDED.thumbnail_png,mail_attachments.thumbnail_png),
 preview_png=COALESCE(EXCLUDED.preview_png,mail_attachments.preview_png)`, mid, src.InboxID, thread, a.ID, a.Filename, a.ContentType, a.Size, a.ContentID, a.Preview != nil, thumbnail, preview)
		if e != nil {
			return e
		}
	}
	if e = PersistFiles(ctx, tx, mid, m); e != nil {
		return e
	}
	if m.CaptureUID > 0 {
		tag, err := tx.Exec(ctx, `UPDATE mail_capture_items SET message_id=$4::uuid,state='pending',error_code='',updated_at=now() WHERE source_id=$1::uuid AND folder=$2 AND uid=$3 AND message_id IS DISTINCT FROM $4::uuid AND ($5='' OR raw_id::text=$5)`, src.ID, m.CaptureFolder, m.CaptureUID, mid, m.CaptureRawID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			if _, err = tx.Exec(ctx, `UPDATE mail_inbox_state SET capture_revision=capture_revision+1 WHERE inbox_id=$1::uuid`, src.InboxID); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `SELECT pg_notify('roostmail_mail_changed',$1)`, src.InboxID); err != nil {
				return err
			}
		}
	}
	reopened := fresh && m.Direction == "inbound" && folder == "archive" && cutoff != nil && m.ReceivedAt.After(*cutoff)
	if reopened {
		var version int64
		e = tx.QueryRow(ctx, `UPDATE mail_threads SET folder='inbox',folder_version=folder_version+1,folder_changed_at=now(),archive_cutoff_at=NULL WHERE id=$1::uuid RETURNING folder_version`, thread).Scan(&version)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO mail_folder_events(inbox_id,thread_id,old_folder,new_folder,version,reason) VALUES($1::uuid,$2::uuid,'archive','inbox',$3,'new_inbound')`, src.InboxID, thread, version)
		if e != nil {
			return e
		}
	}
	var latestMetadata []byte
	var latestText *string
	var occurred time.Time
	e = tx.QueryRow(ctx, `SELECT metadata,text_body,occurred_at FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=$2::uuid ORDER BY occurred_at DESC,id DESC LIMIT 1`, src.InboxID, thread).Scan(&latestMetadata, &latestText, &occurred)
	if e != nil {
		return e
	}
	if e = json.Unmarshal(latestMetadata, &env); e != nil {
		return e
	}
	subject, sender, preview := plain(env.Subject, 16384), plain(env.From, 2048), plain(latestText, 240)
	tag, e := tx.Exec(ctx, `WITH summary AS (SELECT count(*) AS n,bool_or(direction='outbound') AS outbound,
 EXISTS(SELECT 1 FROM mail_attachments WHERE inbox_id=$1::uuid AND thread_id=$2::uuid) AS attachments FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=$2::uuid)
 UPDATE mail_threads t SET subject=$3,latest_sender=$4,preview=$5,last_activity_at=$6,message_count=s.n,has_outbound=s.outbound,has_attachments=s.attachments,updated_at=now() FROM summary s
 WHERE t.id=$2::uuid AND (t.subject,t.latest_sender,t.preview,t.last_activity_at,t.message_count,t.has_outbound,t.has_attachments) IS DISTINCT FROM ($3::text,$4::text,$5::text,$6::timestamptz,s.n,s.outbound,s.attachments)`, src.InboxID, thread, subject, sender, preview, occurred)
	if e != nil {
		return e
	}
	if tag.RowsAffected() > 0 || reopened {
		_, e = tx.Exec(ctx, `UPDATE mail_inbox_state SET list_revision=list_revision+1,updated_at=now() WHERE inbox_id=$1::uuid`, src.InboxID)
		if e != nil {
			return e
		}
		// PostgreSQL delivers this hint only after canonical content commits.
		// It carries no message data; subscribers recheck live authority.
		if _, e = tx.Exec(ctx, `SELECT pg_notify('roostmail_mail_changed',$1)`, src.InboxID); e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, `UPDATE mail_sources SET history_state=CASE WHEN history_state='none' OR $2 THEN 'partial' ELSE history_state END WHERE id=$1::uuid`, src.ID, reason != "")
	return e
}
func optionalTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
