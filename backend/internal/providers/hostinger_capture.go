package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mail"
)

func listingText(value string, limit int) *string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
	r := []rune(strings.TrimSpace(value))
	if len(r) > limit {
		r = r[:limit]
	}
	if len(r) == 0 {
		return nil
	}
	v := string(r)
	return &v
}
func listingAddress(a *host.MessageAddress) *string {
	if a == nil {
		return nil
	}
	v := a.Address
	if a.Name != "" {
		v = fmt.Sprintf("%s <%s>", a.Name, a.Address)
	}
	return listingText(v, 2048)
}

func (s *Service) captureFence(ctx context.Context, tx pgx.Tx, j hostingerJob) error {
	// Serialize source writes before touching any job row. Conversion can
	// wake history, and history can wake conversion. A single locking join
	// may acquire a job first and deadlock with the opposite lane.
	var valid bool
	err := tx.QueryRow(ctx, `SELECT c.generation=$2 AND s.generation=$3 AND c.status='connected'
 FROM provider_connections c JOIN mail_sources s ON s.connection_id=c.id
 WHERE s.id=$1::uuid FOR SHARE OF c FOR UPDATE OF s`, j.SID, j.Generation, j.SourceGeneration).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return errCode("provider_connection_changed")
	}
	err = tx.QueryRow(ctx, `SELECT i.active AND h.available AND j.lease_token=$2::uuid AND j.lease_until>now()
 FROM mail_sources s JOIN inboxes i ON i.id=s.inbox_id JOIN hostinger_mailboxes h ON h.source_id=s.id
 JOIN hostinger_jobs j ON j.source_id=s.id WHERE s.id=$1::uuid AND j.id=$3::uuid
 FOR SHARE OF i,h,j`, j.SID, j.Token, j.ID).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return errCode("provider_connection_changed")
	}
	return nil
}

func (s *Service) saveHostingerPage(ctx context.Context, j hostingerJob, c *hostingerScan, folder host.Folder) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = s.captureFence(ctx, tx, j); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `SELECT 1 FROM mail_inbox_state WHERE inbox_id=$1::uuid FOR UPDATE`, j.Inbox); err != nil {
		return err
	}
	changed := false
	pending := make([]host.Message, 0, len(c.Items))
	for _, item := range c.Items {
		if item.UID < 1 || item.Path != folder.Path || item.Size < 0 {
			return errCode("provider_response")
		}
		env := mail.Envelope{From: listingAddress(item.From), Subject: listingText(item.Subject, 16384), InternetMessageID: listingText(item.MessageID, 2048), To: []string{}, CC: []string{}, BCC: []string{}, ReplyTo: []string{}}
		for _, a := range item.To[:min(len(item.To), 100)] {
			if v := listingAddress(&a); v != nil {
				env.To = append(env.To, *v)
			}
		}
		for _, a := range item.CC[:min(len(item.CC), 100)] {
			if v := listingAddress(&a); v != nil {
				env.CC = append(env.CC, *v)
			}
		}
		metadata, _ := json.Marshal(env)
		if len(metadata) > 128<<10 {
			env.To, env.CC = []string{}, []string{}
			metadata, _ = json.Marshal(env)
		}
		at := item.Date
		if at.IsZero() {
			at = time.Now()
		}
		tag, e := tx.Exec(ctx, `INSERT INTO mail_capture_items AS o(source_id,inbox_id,generation,source_generation,folder,uid,destination,metadata,occurred_at,reported_size)
 VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT(source_id,folder,uid) DO UPDATE SET generation=EXCLUDED.generation,source_generation=EXCLUDED.source_generation,metadata=EXCLUDED.metadata,reported_size=EXCLUDED.reported_size,occurred_at=EXCLUDED.occurred_at,observed_at=now(),updated_at=now()
 WHERE (o.generation,o.source_generation,o.metadata,o.reported_size,o.occurred_at) IS DISTINCT FROM (EXCLUDED.generation,EXCLUDED.source_generation,EXCLUDED.metadata,EXCLUDED.reported_size,EXCLUDED.occurred_at)`, j.SID, j.Inbox, j.Generation, j.SourceGeneration, folder.Path, item.UID, localFolder(folder), metadata, at, min(item.Size, int64(9007199254740991)))
		if e != nil {
			return e
		}
		changed = changed || tag.RowsAffected() > 0
		if j.Quick {
			// Only defer unchanged, already linked observations. A regular scan
			// still verifies the digest, even if every listing field is identical.
			var linked bool
			if tag.RowsAffected() == 0 {
				if e = tx.QueryRow(ctx, `SELECT message_id IS NOT NULL FROM mail_capture_items WHERE source_id=$1 AND folder=$2 AND uid=$3`, j.SID, folder.Path, item.UID).Scan(&linked); e != nil {
					return e
				}
			}
			if !linked {
				pending = append(pending, item)
			}
		}
	}
	if changed {
		if _, err = tx.Exec(ctx, `UPDATE mail_inbox_state SET capture_revision=capture_revision+1 WHERE inbox_id=$1::uuid`, j.Inbox); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `SELECT pg_notify('roostmail_mail_changed',$1)`, j.Inbox); err != nil {
			return err
		}
	}
	if j.Quick {
		c.Items = pending
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE hostinger_jobs SET cursor=CASE WHEN $4 THEN cursor ELSE $3 END,check_cursor=CASE WHEN $4 THEN $3 ELSE check_cursor END,
 inbox_path=CASE WHEN kind='receiving' AND $5 THEN $6 ELSE inbox_path END WHERE id=$1::uuid AND lease_token=$2::uuid`, j.ID, j.Token, b, j.Quick, localFolder(folder) == "inbox", folder.Path); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) captureFailure(ctx context.Context, j hostingerJob, folder string, uid int64, reason string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = s.captureFence(ctx, tx, j); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `SELECT 1 FROM mail_inbox_state WHERE inbox_id=$1::uuid FOR UPDATE`, j.Inbox); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE mail_capture_items SET state='unavailable',error_code=$6,updated_at=now() WHERE source_id=$1::uuid AND generation=$2 AND source_generation=$3 AND folder=$4 AND uid=$5 AND message_id IS NULL AND (state,error_code) IS DISTINCT FROM ('unavailable',$6::text)`, j.SID, j.Generation, j.SourceGeneration, folder, uid, reason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		if _, err = tx.Exec(ctx, `UPDATE mail_inbox_state SET capture_revision=capture_revision+1 WHERE inbox_id=$1::uuid`, j.Inbox); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `SELECT pg_notify('roostmail_mail_changed',$1)`, j.Inbox); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// A new verified digest must not hide behind a previously linked reused UID.
// Conversely, a recovered exact occurrence links without rewriting good content.
func (s *Service) captureIdentity(ctx context.Context, j hostingerJob, folder string, uid int64, sum string, link bool) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = s.captureFence(ctx, tx, j); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `SELECT 1 FROM mail_inbox_state WHERE inbox_id=$1::uuid FOR UPDATE`, j.Inbox); err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `UPDATE mail_capture_items c SET message_id=CASE WHEN $7 THEN (SELECT m.id FROM hostinger_occurrences o JOIN mail_messages m ON m.source_id=o.source_id AND m.remote_message_id=o.message_key WHERE o.source_id=c.source_id AND o.folder=c.folder AND o.uid=c.uid AND o.digest=$6) ELSE NULL END,state='pending',error_code='',updated_at=now()
 WHERE c.source_id=$1::uuid AND c.generation=$2 AND c.source_generation=$3 AND c.folder=$4 AND c.uid=$5
 AND (($7 AND c.message_id IS NULL AND EXISTS(SELECT 1 FROM hostinger_occurrences o JOIN mail_messages m ON m.source_id=o.source_id AND m.remote_message_id=o.message_key WHERE o.source_id=c.source_id AND o.folder=c.folder AND o.uid=c.uid AND o.digest=$6)) OR (NOT $7 AND c.message_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM hostinger_occurrences o JOIN mail_messages m ON m.source_id=o.source_id AND m.remote_message_id=o.message_key WHERE o.source_id=c.source_id AND o.folder=c.folder AND o.uid=c.uid AND o.digest=$6 AND m.id=c.message_id)))`, j.SID, j.Generation, j.SourceGeneration, folder, uid, sum, link)
	if err != nil {
		return err
	}
	if result.RowsAffected() > 0 {
		if _, err = tx.Exec(ctx, `UPDATE mail_inbox_state SET capture_revision=capture_revision+1 WHERE inbox_id=$1::uuid`, j.Inbox); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `SELECT pg_notify('roostmail_mail_changed',$1)`, j.Inbox); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
