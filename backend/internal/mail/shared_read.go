package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// ReadInput's expected version prevents an old automatic display from undoing
// another reader's explicit unread action. All writers use ingestion's inbox
// lock order, so snapshots and bulk cutoffs include only committed messages.
func lockReading(ctx context.Context, tx pgx.Tx, inbox string) (int64, error) {
	var watermark int64
	e := tx.QueryRow(ctx, `SELECT message_sequence FROM mail_inbox_state WHERE inbox_id=$1::uuid FOR UPDATE`, inbox).Scan(&watermark)
	return watermark, e
}

func readingChanged(ctx context.Context, tx pgx.Tx, inbox string) error {
	if _, e := tx.Exec(ctx, `UPDATE mail_inbox_state SET read_revision=read_revision+1,updated_at=now() WHERE inbox_id=$1::uuid`, inbox); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `SELECT pg_notify('roostmail_mail_changed',$1)`, inbox)
	return e
}

func setReading(ctx context.Context, tx pgx.Tx, inbox string, threads, ids []string, watermark int64, read bool) (int64, error) {
	const targets = `SELECT id,inbox_id,thread_id FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=ANY($2::uuid[]) AND direction='inbound' AND (($3::bigint>=0 AND ingest_sequence<=$3) OR id=ANY($4::uuid[]))`
	var query string
	if read {
		query = `INSERT INTO mail_shared_reads(message_id,inbox_id,thread_id) ` + targets + ` ON CONFLICT DO NOTHING`
	} else {
		query = `DELETE FROM mail_shared_reads WHERE inbox_id=$1::uuid AND message_id IN (SELECT id FROM (` + targets + `) targets)`
	}
	tag, e := tx.Exec(ctx, query, inbox, threads, watermark, ids)
	return tag.RowsAffected(), e
}

func bumpReadVersion(ctx context.Context, tx pgx.Tx, inbox, thread string) (string, error) {
	var version string
	e := tx.QueryRow(ctx, `INSERT INTO mail_shared_read_versions(inbox_id,thread_id,version) VALUES($1::uuid,$2::uuid,1)
 ON CONFLICT(inbox_id,thread_id) DO UPDATE SET version=mail_shared_read_versions.version+1,updated_at=now() RETURNING version::text`, inbox, thread).Scan(&version)
	return version, e
}

func (s *Service) Read(ctx context.Context, actor, inbox, thread string, in ReadInput) (ReadResult, error) {
	var out ReadResult
	tx, _, e := s.begin(ctx, actor, inbox, true)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = lockReading(ctx, tx, inbox); e != nil {
		return out, e
	}
	if _, e = getThread(ctx, tx, actor, inbox, thread); e != nil {
		return out, e
	}
	if in.IsRead == nil || !decimal.MatchString(in.ExpectedVersion) || (in.MessageIDs != nil) == (in.SnapshotToken != "") {
		return out, errInvalid
	}
	version, e := strconv.ParseInt(in.ExpectedVersion, 10, 64)
	if e != nil || version == int64(^uint64(0)>>1) {
		return out, errInvalid
	}
	watermark := int64(-1)
	ids := in.MessageIDs
	if in.SnapshotToken != "" {
		c, e := s.parse(in.SnapshotToken, cursor{Kind: "snapshot", Actor: actor, Inbox: inbox, Thread: thread})
		if e != nil {
			return out, errSnapshot
		}
		watermark, ids = c.Watermark, []string{}
	} else {
		if len(ids) < 1 || len(ids) > 100 {
			return out, errInvalid
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if !validID(id) || seen[id] {
				return out, errInvalid
			}
			seen[id] = true
		}
		var count int
		e = tx.QueryRow(ctx, `SELECT count(*) FROM mail_messages WHERE inbox_id=$1::uuid AND thread_id=$2::uuid AND id=ANY($3::uuid[])`, inbox, thread, ids).Scan(&count)
		if e != nil {
			return out, e
		}
		if count != len(ids) {
			return out, errNotFound
		}
	}
	current, e := readVersion(ctx, tx, actor, inbox, thread)
	if e != nil {
		return out, e
	}
	if current != in.ExpectedVersion {
		return out, errConflict
	}
	if _, e = setReading(ctx, tx, inbox, []string{thread}, ids, watermark, *in.IsRead); e != nil {
		return out, e
	}
	if out.ReadVersion, e = bumpReadVersion(ctx, tx, inbox, thread); e != nil {
		return out, e
	}
	if e = readingChanged(ctx, tx, inbox); e != nil {
		return out, e
	}
	if out.Thread, e = getThread(ctx, tx, actor, inbox, thread); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

type BulkReadInput struct {
	IsRead    *bool    `json:"is_read"`
	ThreadIDs []string `json:"thread_ids,omitempty"`
	Folder    *string  `json:"folder,omitempty"`
}

func (in *BulkReadInput) UnmarshalJSON(raw []byte) error {
	type plain BulkReadInput
	var decoded plain
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&decoded); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	_, ids := fields["thread_ids"]
	_, folder := fields["folder"]
	if ids == folder {
		return errInvalid
	}
	for _, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return errInvalid
		}
	}
	*in = BulkReadInput(decoded)
	return nil
}

type BulkReadResult struct {
	InboxID         string   `json:"inbox_id"`
	ChangedMessages int64    `json:"changed_messages"`
	Threads         []Thread `json:"threads"`
}

// BulkRead is an explicit last-intent-wins action. Selected conversations are
// validated atomically; a folder target covers all its pages, never later mail.
func (s *Service) BulkRead(ctx context.Context, actor, inbox string, in BulkReadInput) (BulkReadResult, error) {
	out := BulkReadResult{InboxID: inbox, Threads: []Thread{}}
	tx, _, e := s.begin(ctx, actor, inbox, true)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if in.IsRead == nil || (in.Folder == nil) == (in.ThreadIDs == nil) {
		return out, errInvalid
	}
	folder := ""
	if in.Folder != nil {
		folder = *in.Folder
		if !viewOK(folder) || !*in.IsRead {
			return out, errInvalid
		}
	} else {
		if len(in.ThreadIDs) < 1 || len(in.ThreadIDs) > 50 {
			return out, errInvalid
		}
		seen := map[string]bool{}
		for _, id := range in.ThreadIDs {
			if !validID(id) || seen[id] {
				return out, errInvalid
			}
			seen[id] = true
		}
	}
	watermark, e := lockReading(ctx, tx, inbox)
	if e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT t.id::text FROM mail_threads t WHERE t.inbox_id=$1::uuid AND t.message_count>0 AND
 (($2='' AND t.id=ANY($3::uuid[])) OR ($2='favorites' AND EXISTS(SELECT 1 FROM mail_messages m WHERE m.thread_id=t.id AND m.inbox_id=t.inbox_id AND m.is_favorite))
 OR ($2='sent' AND t.has_outbound AND t.folder NOT IN ('spam','trash')) OR ($2<>'' AND $2<>'sent' AND t.folder=$2)) ORDER BY t.id`, inbox, folder, in.ThreadIDs)
	if e != nil {
		return out, e
	}
	threads := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return out, e
		}
		threads = append(threads, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if in.Folder == nil && len(threads) != len(in.ThreadIDs) {
		return out, errNotFound
	}
	if out.ChangedMessages, e = setReading(ctx, tx, inbox, threads, []string{}, watermark, *in.IsRead); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO mail_shared_read_versions(inbox_id,thread_id,version)
 SELECT $1::uuid,id,1 FROM unnest($2::uuid[]) id
 ON CONFLICT(inbox_id,thread_id) DO UPDATE SET version=mail_shared_read_versions.version+1,updated_at=now()`, inbox, threads); e != nil {
		return out, e
	}
	if len(threads) > 0 {
		if e = readingChanged(ctx, tx, inbox); e != nil {
			return out, e
		}
	}
	if in.Folder == nil {
		for _, thread := range threads {
			t, e := getThread(ctx, tx, actor, inbox, thread)
			if e != nil {
				return out, e
			}
			out.Threads = append(out.Threads, t)
		}
	}
	return out, tx.Commit(ctx)
}
