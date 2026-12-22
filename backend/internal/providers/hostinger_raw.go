package providers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mail"
	"roostmail/backend/internal/mailfiles"
)

type rawStore interface {
	PutReader(context.Context, io.Reader, int64) (mailfiles.Object, error)
	ReadLimit(context.Context, mailfiles.Object, int64) (*os.File, error)
}

func (s *Service) fetchRaw(ctx context.Context, token, remote, folder string, uid int64) hostingerFetched {
	store, ok := s.files.(rawStore)
	if !ok {
		return hostingerFetched{err: errCode("storage_unavailable")}
	}
	var object mailfiles.Object
	err := s.hostinger.SourceStream(ctx, token, remote, folder, uid, func(r io.Reader) error { var e error; object, e = store.PutReader(ctx, r, s.rawMax()); return e })
	if errors.Is(err, mailfiles.ErrTooLarge) {
		err = &host.Error{Kind: "provider_response_too_large"}
	} else if errors.Is(err, mailfiles.ErrInput) {
		err = &host.Error{Kind: "provider_unavailable"}
	} else if err != nil && object.Key == "" {
		var upstream *host.Error
		if !errors.As(err, &upstream) {
			err = errCode("storage_unavailable")
		}
	}
	return hostingerFetched{object: object, err: err}
}

func (s *Service) saveRaw(ctx context.Context, j hostingerJob, folder host.Folder, item host.Message, object mailfiles.Object) error {
	current, err := s.hostingerContentCurrent(ctx, j, folder.Path, item.UID, object.SHA256)
	if err != nil {
		return err
	}
	// Verify an old object before entering the short write transaction. An
	// authoritative re-download also repairs same-size on-disk corruption.
	verifiedKey := ""
	var previous mailfiles.Object
	lookup := s.db.QueryRow(ctx, `SELECT file_key,digest,file_size FROM mail_raw_sources WHERE source_id=$1::uuid AND folder=$2 AND uid=$3 AND digest=$4`, j.SID, folder.Path, item.UID, object.SHA256).Scan(&previous.Key, &previous.SHA256, &previous.Size)
	if lookup != nil && !errors.Is(lookup, pgx.ErrNoRows) {
		return lookup
	}
	if lookup == nil {
		if store, ok := s.files.(rawStore); ok {
			if f, e := store.ReadLimit(ctx, previous, mailfiles.MaxRawBytes); e == nil {
				verifiedKey = previous.Key
				f.Close()
			}
		}
	}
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
	at := item.Date
	if at.IsZero() {
		at = time.Now()
	}
	var rawID string
	err = tx.QueryRow(ctx, `INSERT INTO mail_raw_sources(source_id,inbox_id,folder,uid,digest,file_key,file_size,occurred_at,destination) VALUES($1::uuid,$2::uuid,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(source_id,folder,uid,digest) DO NOTHING RETURNING id::text`, j.SID, j.Inbox, folder.Path, item.UID, object.SHA256, object.Key, object.Size, at, localFolder(folder)).Scan(&rawID)
	used := true
	if errors.Is(err, pgx.ErrNoRows) {
		var old mailfiles.Object
		var code string
		err = tx.QueryRow(ctx, `SELECT id::text,file_key,digest,file_size,error_code FROM mail_raw_sources WHERE source_id=$1::uuid AND folder=$2 AND uid=$3 AND digest=$4 FOR UPDATE`, j.SID, folder.Path, item.UID, object.SHA256).Scan(&rawID, &old.Key, &old.SHA256, &old.Size, &code)
		if err != nil {
			return err
		}
		if old.Key == verifiedKey && code != "raw_storage_invalid" {
			used = false
		} else {
			_, err = tx.Exec(ctx, `UPDATE mail_raw_sources SET file_key=$2,file_size=$3,state='pending',error_code='',retry_at=now(),updated_at=now() WHERE id=$1::uuid`, rawID, object.Key, object.Size)
		}
	}
	if err != nil {
		return err
	}
	if !current {
		if _, err = tx.Exec(ctx, `UPDATE mail_raw_sources SET state='pending',retry_at=now() WHERE id=$1::uuid AND state='complete'`, rawID); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE mail_capture_items SET raw_id=$4::uuid,updated_at=now() WHERE source_id=$1::uuid AND folder=$2 AND uid=$3 AND raw_id IS DISTINCT FROM $4::uuid`, j.SID, folder.Path, item.UID, rawID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		if _, err = tx.Exec(ctx, `UPDATE mail_inbox_state SET capture_revision=capture_revision+1 WHERE inbox_id=$1::uuid`, j.Inbox); err != nil {
			return err
		}
	}
	wake, err := tx.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now(),requested=requested+1 WHERE source_id=$1::uuid AND kind='content' AND generation=$2 AND source_generation=$3 AND EXISTS(SELECT 1 FROM mail_raw_sources WHERE id=$4::uuid AND (state='pending' OR parser_version<>$5))`, j.SID, j.Generation, j.SourceGeneration, rawID, hostingerParserVersion)
	if err != nil {
		return err
	}
	if wake.RowsAffected() > 0 {
		if _, err = tx.Exec(ctx, `SELECT pg_notify('roostmail_hostinger_wake','')`); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if !used {
		_ = s.files.Delete(object.Key)
	}
	return nil
}

func (s *Service) convertRaw(ctx context.Context, j hostingerJob, token string) (bool, error) {
	var rawID, destination, previousError string
	var item host.Message
	var object mailfiles.Object
	var attempt int
	var savedAt time.Time
	started := time.Now()
	err := s.db.QueryRow(ctx, `SELECT r.id::text,r.folder,r.uid,r.occurred_at,r.file_key,r.digest,r.file_size,r.destination,r.attempts,r.error_code,r.created_at FROM mail_raw_sources r WHERE r.source_id=$1::uuid AND (r.state='pending' OR r.parser_version<>$2 OR r.state='failed' AND r.error_code='raw_storage_invalid' AND r.retry_at<=now() AND EXISTS(SELECT 1 FROM mail_capture_items c WHERE c.raw_id=r.id)) ORDER BY r.created_at,r.id LIMIT 1`, j.SID, hostingerParserVersion).Scan(&rawID, &item.Path, &item.UID, &item.Date, &object.Key, &object.SHA256, &object.Size, &destination, &attempt, &previousError, &savedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	store, ok := s.files.(rawStore)
	if !ok {
		return true, errCode("storage_unavailable")
	}
	f, err := store.ReadLimit(ctx, object, mailfiles.MaxRawBytes)
	if err != nil {
		if previousError == "raw_storage_invalid" && !j.Blocked {
			fetched := s.fetchRaw(ctx, token, j.Remote, item.Path, item.UID)
			if fetched.err == nil {
				if fetched.object.SHA256 == object.SHA256 {
					special := map[string]string{"sent": `\Sent`, "spam": `\Junk`, "trash": `\Trash`, "archive": `\Archive`}[destination]
					return true, s.saveRaw(ctx, j, host.Folder{Path: item.Path, SpecialUse: &special}, item, fetched.object)
				}
				_ = s.files.Delete(fetched.object.Key)
			}
		}
		return true, s.finishRaw(ctx, j, rawID, item, object, "raw_storage_invalid", attempt, "")
	}
	defer f.Close()
	identity := fmt.Sprintf("%s\x00%d\x00%s", item.Path, item.UID, object.SHA256)
	key, err := s.hostingerMessageKey(ctx, j, token, item.Path, item.UID, object.SHA256, "hostinger:"+digest([]byte(identity)))
	if err != nil {
		return true, err
	}
	current, err := s.hostingerContentCurrent(ctx, j, item.Path, item.UID, object.SHA256)
	if err != nil {
		return true, err
	}
	reason := ""
	if !current {
		thread, message, parseErr := mail.ParseStoredMIME(f, item.Date, destination)
		if parseErr != nil {
			reason = mail.MIMEFailureStage(parseErr)
		} else {
			message.ID = key
			message.CaptureFolder, message.CaptureUID, message.CaptureRawID = item.Path, item.UID, rawID
			message.CaptureClaimID, message.CaptureClaimToken = j.ID, j.Token
			if message.Direction == "inbound" {
				message.BCC = nil
			}
			if err = mail.NewService(s.db, s.key).WithFiles(s.files).Ingest(ctx, j.SID, j.SourceGeneration, j.Generation, thread, message); err != nil {
				return true, err
			}
			if elapsed := time.Since(savedAt); elapsed > time.Second {
				slog.Info("Hostinger original converted", "saved_to_ingest_ms", elapsed.Milliseconds(), "conversion_ms", time.Since(started).Milliseconds())
			}
			reason = message.ContentError
		}
	}
	if reason != "" {
		var active bool
		if err = s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mail_capture_items WHERE raw_id=$1::uuid)`, rawID).Scan(&active); err != nil {
			return true, err
		}
		if active {
			special := map[string]string{"sent": `\Sent`, "spam": `\Junk`, "trash": `\Trash`, "archive": `\Archive`}[destination]
			item.Size = object.Size
			if err = s.hostingerContentFailure(ctx, j, host.Folder{Path: item.Path, SpecialUse: &special}, item, object.SHA256, reason); err != nil {
				return true, err
			}
		}
	}
	if reason != "" && reason != "mail_content_too_large" && reason != "mail_content_invalid" {
		key = ""
	}
	return true, s.finishRaw(ctx, j, rawID, item, object, reason, attempt, key)
}

func (s *Service) finishRaw(ctx context.Context, j hostingerJob, rawID string, item host.Message, object mailfiles.Object, reason string, attempt int, key string) error {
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
	var mid *string
	if key != "" {
		var id string
		if err = tx.QueryRow(ctx, `SELECT id::text FROM mail_messages WHERE source_id=$1::uuid AND remote_message_id=$2`, j.SID, key).Scan(&id); err != nil {
			return err
		}
		mid = &id
		_, err = tx.Exec(ctx, `INSERT INTO hostinger_occurrences(source_id,folder,uid,digest,message_key,parser_version) VALUES($1::uuid,$2,$3,$4,$5,$6) ON CONFLICT(source_id,folder,uid,digest) DO UPDATE SET parser_version=EXCLUDED.parser_version,observed_at=now()`, j.SID, item.Path, item.UID, object.SHA256, key, hostingerParserVersion)
		if err != nil {
			return err
		}
		if reason == "" {
			if _, err = tx.Exec(ctx, `DELETE FROM hostinger_message_errors WHERE source_id=$1::uuid AND folder=$2 AND uid=$3 AND (digest=$4 OR EXISTS(SELECT 1 FROM mail_capture_items WHERE raw_id=$5::uuid))`, j.SID, item.Path, item.UID, object.SHA256, rawID); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now(),requested=requested+1 WHERE source_id=$1::uuid AND kind='history' AND EXISTS(SELECT 1 FROM mail_sources WHERE id=$1::uuid AND history_state='partial')`, j.SID); err != nil {
				return err
			}
		}
	}
	state := "complete"
	if reason != "" {
		state = "failed"
	}
	delay := time.Minute * time.Duration(1<<min(attempt, 10))
	if delay > 24*time.Hour {
		delay = 24 * time.Hour
	}
	_, err = tx.Exec(ctx, `UPDATE mail_raw_sources SET state=$2,error_code=$3,parser_version=$4,attempts=CASE WHEN $3='' THEN 0 ELSE LEAST(attempts+1,20) END,retry_at=now()+$5*interval '1 second',message_id=$6::uuid,updated_at=now() WHERE id=$1::uuid`, rawID, state, reason, hostingerParserVersion, delay.Seconds(), mid)
	if err != nil {
		return err
	}
	if key != "" {
		_, err = tx.Exec(ctx, `WITH changed AS (UPDATE mail_capture_items SET message_id=$2::uuid,state='pending',error_code='',updated_at=now() WHERE raw_id=$1::uuid AND message_id IS DISTINCT FROM $2::uuid RETURNING inbox_id) UPDATE mail_inbox_state SET capture_revision=capture_revision+1 WHERE inbox_id IN (SELECT inbox_id FROM changed)`, rawID, mid)
		if err != nil {
			return err
		}
	}
	if reason == "raw_storage_invalid" {
		_, err = tx.Exec(ctx, `WITH changed AS (UPDATE mail_capture_items SET state='unavailable',error_code='storage_unavailable',updated_at=now() WHERE raw_id=$1::uuid AND message_id IS NULL AND error_code<>'storage_unavailable' RETURNING inbox_id) UPDATE mail_inbox_state SET capture_revision=capture_revision+1 WHERE inbox_id IN (SELECT inbox_id FROM changed)`, rawID)
		if err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `SELECT pg_notify('roostmail_mail_changed',$1)`, j.Inbox); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
