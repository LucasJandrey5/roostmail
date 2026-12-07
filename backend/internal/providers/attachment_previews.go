package providers

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mail"
	"roostmail/backend/internal/mailfiles"
	"time"
)

// One bounded background original retrieval fills all image previews in a message.
// Stored occurrence digests prevent a changed provider original entering an old message.
func (s *Service) ProcessAttachmentPreview(ctx context.Context) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('roostmail/attachment-preview-worker',0))`)
	if err != nil {
		return false, err
	}
	var running bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mail_attachment_preview_jobs WHERE lease_until>now())`).Scan(&running)
	if err != nil || running {
		return false, err
	}
	var mid, cid, sid, remote, folder, expected string
	var uid, gen, sgen int64
	var occurred time.Time
	var interactive bool
	var messageKey string
	err = tx.QueryRow(ctx, `SELECT j.message_id::text,c.id::text,s.id::text,s.remote_inbox_id,c.generation,s.generation,
 o.folder,o.uid,o.digest,m.occurred_at,j.interactive,m.remote_message_id FROM mail_attachment_preview_jobs j
 JOIN mail_messages m ON m.id=j.message_id JOIN mail_sources s ON s.id=m.source_id
 JOIN provider_connections c ON c.id=s.connection_id JOIN hostinger_mailboxes h ON h.source_id=s.id
 JOIN inboxes i ON i.id=s.inbox_id
 JOIN LATERAL (SELECT folder,uid,digest FROM hostinger_occurrences WHERE source_id=s.id AND message_key=m.remote_message_id ORDER BY observed_at DESC LIMIT 1) o ON true
 WHERE j.attempts<3 AND j.due_at<=now() AND (j.lease_until IS NULL OR j.lease_until<now())
 AND c.status='connected' AND c.credential IS NOT NULL AND h.available AND i.active
 ORDER BY j.interactive DESC,j.due_at,j.message_id FOR UPDATE OF j SKIP LOCKED LIMIT 1`).Scan(&mid, &cid, &sid, &remote, &gen, &sgen, &folder, &uid, &expected, &occurred, &interactive, &messageKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	lease := id()
	_, err = tx.Exec(ctx, `UPDATE mail_attachment_preview_jobs SET lease_token=$2::uuid,lease_until=now()+interval '60 seconds' WHERE message_id=$1::uuid`, mid, lease)
	if err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	lane := "history"
	if interactive {
		lane = "foreground"
	}
	work, cancel := context.WithTimeout(context.WithValue(ctx, hostingerLaneKey{}, lane), 45*time.Second)
	defer cancel()
	token, current, fetchErr := s.credential(work, cid)
	var message mail.IncomingMessage
	terminal := false
	if fetchErr == nil && current != gen {
		fetchErr = errCode("provider_connection_changed")
	}
	if fetchErr == nil {
		// Try at most three known occurrences; never accept changed bytes or a reused UID.
		occurrences, err := s.db.Query(work, `SELECT folder,uid,digest FROM hostinger_occurrences WHERE source_id=$1::uuid AND message_key=$2 ORDER BY observed_at DESC,folder,uid LIMIT 3`, sid, messageKey)
		if err != nil {
			return true, err
		}
		type occurrence struct {
			folder, digest string
			uid            int64
		}
		candidates := []occurrence{}
		for occurrences.Next() {
			var candidate occurrence
			if err = occurrences.Scan(&candidate.folder, &candidate.uid, &candidate.digest); err != nil {
				occurrences.Close()
				return true, err
			}
			candidates = append(candidates, candidate)
		}
		err = occurrences.Err()
		occurrences.Close()
		if err != nil {
			return true, err
		}
		// Retain the claimed occurrence if reconciliation removed its row meanwhile.
		if len(candidates) == 0 {
			candidates = append(candidates, occurrence{folder, expected, uid})
		}

		for _, candidate := range candidates {
			var object mailfiles.Object
			savedErr := s.db.QueryRow(work, `SELECT file_key,digest,file_size FROM mail_raw_sources WHERE source_id=$1::uuid AND folder=$2 AND uid=$3 AND digest=$4`, sid, candidate.folder, candidate.uid, candidate.digest).Scan(&object.Key, &object.SHA256, &object.Size)
			store, hasStore := s.files.(rawStore)
			temporary := false
			if savedErr == nil && hasStore {
				original, e := store.ReadLimit(work, object, mailfiles.MaxRawBytes)
				if e == nil {
					_, message, fetchErr = mail.ParseStoredMIME(original, occurred, "inbox")
					original.Close()
					message.ID = messageKey
					terminal = fetchErr != nil
					break
				}
				_, _ = s.db.Exec(work, `UPDATE mail_raw_sources SET state='failed',error_code='raw_storage_invalid',retry_at=now() WHERE source_id=$1::uuid AND file_key=$2`, sid, object.Key)
			}
			if savedErr != nil && savedErr != pgx.ErrNoRows {
				fetchErr = savedErr
				break
			}
			fetched := s.fetchRaw(work, token, remote, candidate.folder, candidate.uid)
			object, fetchErr = fetched.object, fetched.err
			temporary = fetchErr == nil
			if fetchErr == nil && object.SHA256 != candidate.digest {
				_ = s.files.Delete(object.Key)
				fetchErr = errCode("hostinger_content_invalid")
				terminal = true
				continue
			}
			if host.Status(fetchErr) == 404 {
				terminal = true
				continue
			}
			if fetchErr != nil {
				terminal = false
				break
			}
			if !hasStore {
				fetchErr = errCode("storage_unavailable")
				break
			}
			original, e := store.ReadLimit(work, object, mailfiles.MaxRawBytes)
			if e == nil {
				_, message, e = mail.ParseStoredMIME(original, occurred, "inbox")
				original.Close()
			}
			if temporary {
				_ = s.files.Delete(object.Key)
			}
			message.ID = messageKey
			fetchErr = e
			terminal = e != nil
			break
		}

	}
	if fetchErr != nil {
		if terminal {
			_, err = s.db.Exec(ctx, `UPDATE mail_attachment_preview_jobs SET attempts=3,error_code='original_unavailable',updated_at=now(),lease_token=NULL,lease_until=NULL WHERE message_id=$1::uuid AND lease_token=$2::uuid`, mid, lease)
		} else {
			_, err = s.db.Exec(ctx, `UPDATE mail_attachment_preview_jobs SET attempts=LEAST(attempts+1,3),error_code='retrieval_failed',updated_at=now(),due_at=now()+interval '5 seconds',lease_token=NULL,lease_until=NULL WHERE message_id=$1::uuid AND lease_token=$2::uuid`, mid, lease)
		}
		return true, err
	}
	mail.NewService(s.db, s.key).WithFiles(s.files).StageFiles(work, sid, &message)
	finish, err := s.db.Begin(ctx)
	if err != nil {
		return true, err
	}
	defer finish.Rollback(ctx)
	var valid bool
	err = finish.QueryRow(ctx, `SELECT c.generation=$2 AND s.generation=$3 AND c.status='connected' AND c.credential IS NOT NULL AND h.available AND i.active AND j.lease_token=$4::uuid AND j.lease_until>now()
 FROM mail_sources s JOIN provider_connections c ON c.id=s.connection_id JOIN hostinger_mailboxes h ON h.source_id=s.id
 JOIN inboxes i ON i.id=s.inbox_id JOIN mail_attachment_preview_jobs j ON j.message_id=$5::uuid
 WHERE s.id=$1::uuid FOR SHARE OF c,s,h,i FOR UPDATE OF j`, sid, gen, sgen, lease, mid).Scan(&valid)
	if err != nil {
		return true, err
	}
	if !valid {
		_, err = finish.Exec(ctx, `UPDATE mail_attachment_preview_jobs SET attempts=3,error_code='retrieval_failed',updated_at=now(),lease_token=NULL,lease_until=NULL WHERE message_id=$1::uuid AND lease_token=$2::uuid`, mid, lease)
	} else {
		if err = mail.PersistFiles(ctx, finish, mid, message); err != nil {
			return true, err
		}
		for _, a := range message.Attachments {
			if a.Preview == nil {
				continue
			}
			_, err = finish.Exec(ctx, `UPDATE mail_attachments SET preview_checked=true,thumbnail_png=$3,preview_png=$4
 WHERE message_id=$1::uuid AND remote_attachment_id=$2 AND NOT preview_checked`, mid, a.ID, a.Preview.Thumbnail, a.Preview.Image)
			if err != nil {
				return true, err
			}
		}
		// Parts omitted by an old parser or unsupported by this one stay unavailable.
		_, err = finish.Exec(ctx, `UPDATE mail_attachments SET preview_checked=true WHERE message_id=$1::uuid AND NOT preview_checked`, mid)
		fileFailure := ""
		if s.files != nil {
			for _, a := range message.Attachments {
				if a.Original != nil && a.Original.Error != "" {
					fileFailure = a.Original.Error
				}
			}
		}
		if err == nil && fileFailure != "" {
			if fileFailure == "original_unavailable" {
				_, err = finish.Exec(ctx, `UPDATE mail_attachment_preview_jobs SET attempts=3,error_code='original_unavailable',updated_at=now(),lease_token=NULL,lease_until=NULL WHERE message_id=$1::uuid AND lease_token=$2::uuid`, mid, lease)
			} else {
				_, err = finish.Exec(ctx, `UPDATE mail_attachment_preview_jobs SET attempts=LEAST(attempts+1,3),error_code='retrieval_failed',updated_at=now(),due_at=now()+interval '5 seconds',lease_token=NULL,lease_until=NULL WHERE message_id=$1::uuid AND lease_token=$2::uuid`, mid, lease)
			}
		} else if err == nil {
			_, err = finish.Exec(ctx, `DELETE FROM mail_attachment_preview_jobs WHERE message_id=$1::uuid AND lease_token=$2::uuid`, mid, lease)
		}
	}
	if err != nil {
		return true, err
	}
	return true, finish.Commit(ctx)
}
