package providers

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mail"
	"roostmail/backend/internal/mailfiles"
)

// Bump after changing MIME conversion or derivative semantics. Old successful
// occurrences and failed parses must be checked with the new implementation.
const hostingerParserVersion = 2

func (s *Service) hostingerRetryContent(ctx context.Context, j hostingerJob, token string) (time.Duration, error) {
	if worked, err := s.convertRaw(ctx, j, token); worked || err != nil {
		return 0, err
	}
	var folder, destination string
	var item host.Message
	err := s.db.QueryRow(ctx, `SELECT folder,uid,message_date,message_size,destination FROM hostinger_message_errors e
 WHERE source_id=$1::uuid AND generation=$2 AND source_generation=$3 AND active AND (retry_at<=now() OR parser_version<>$4)
  ORDER BY retry_at,folder,uid LIMIT 1`, j.SID, j.Generation, j.SourceGeneration, hostingerParserVersion).Scan(&folder, &item.UID, &item.Date, &item.Size, &destination)
	if err == pgx.ErrNoRows {
		var due *time.Time
		err = s.db.QueryRow(ctx, `SELECT min(retry_at) FROM (SELECT retry_at FROM hostinger_message_errors e WHERE source_id=$1::uuid AND generation=$2 AND source_generation=$3 AND active  UNION ALL SELECT r.retry_at FROM mail_raw_sources r WHERE r.source_id=$1::uuid AND (r.state='pending' OR r.parser_version<>$4 OR r.state='failed' AND r.error_code='raw_storage_invalid') AND EXISTS(SELECT 1 FROM mail_capture_items c WHERE c.raw_id=r.id))due`, j.SID, j.Generation, j.SourceGeneration, hostingerParserVersion).Scan(&due)
		if due != nil {
			return max(time.Second, time.Until(*due)), err
		}
		return hostingerReconcileInterval, err
	}
	if err != nil {
		return time.Minute, err
	}
	item.Path = folder
	fetched := s.fetchRaw(ctx, token, j.Remote, folder, item.UID)
	special := map[string]string{"sent": `\Sent`, "spam": `\Junk`, "trash": `\Trash`, "archive": `\Archive`}[destination]
	c := hostingerScan{RetryContent: true}
	err = s.hostingerScanItem(ctx, j, token, mail.NewService(s.db, s.key).WithFiles(s.files), &c, host.Folder{Path: folder, SpecialUse: &special}, item, fetched)
	if err != nil {
		return time.Minute, err
	}
	// Recovery is verified by a normal full manifest; it never promotes coverage
	// based on the success of a single item.
	if c.Failures == 0 {
		_, err = s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now(),requested=requested+1 WHERE source_id=$1::uuid AND kind='history' AND generation=$2 AND source_generation=$3`, j.SID, j.Generation, j.SourceGeneration)
	}
	return 0, err
}

func (s *Service) hostingerContentFailure(ctx context.Context, j hostingerJob, folder host.Folder, item host.Message, sum, reason string) error {
	if err := s.captureFailure(ctx, j, folder.Path, item.UID, reason); err != nil {
		return err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Recheck the same source, generation and durable claim before storing any
	// failure or retry metadata. No provider response is logged or persisted.
	var valid bool
	err = tx.QueryRow(ctx, `SELECT c.generation=$2 AND s.generation=$3 AND c.status='connected' AND i.active AND h.available AND j.lease_token=$4::uuid AND j.lease_until>now()
 FROM mail_sources s JOIN provider_connections c ON c.id=s.connection_id JOIN inboxes i ON i.id=s.inbox_id JOIN hostinger_mailboxes h ON h.source_id=s.id JOIN hostinger_jobs j ON j.id=$5::uuid WHERE s.id=$1::uuid FOR SHARE OF c,s,i,h,j`, j.SID, j.Generation, j.SourceGeneration, j.Token, j.ID).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return errCode("provider_connection_changed")
	}
	_, err = tx.Exec(ctx, `UPDATE hostinger_message_errors SET active=false WHERE source_id=$1::uuid AND folder=$2 AND uid=$3 AND digest<>$4`, j.SID, folder.Path, item.UID, sum)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO hostinger_message_errors AS e(source_id,folder,uid,digest,error_code,generation,source_generation,parser_version,active,reason,attempts,retry_at,message_date,message_size,destination)
 VALUES($1::uuid,$2,$3,$4,'hostinger_content_invalid',$5,$6,$7,true,$8,1,now()+interval '1 minute',$9,$10,$11)
 ON CONFLICT(source_id,folder,uid,digest) DO UPDATE SET generation=EXCLUDED.generation,source_generation=EXCLUDED.source_generation,parser_version=EXCLUDED.parser_version,active=true,reason=EXCLUDED.reason,observed_at=now(),
 attempts=CASE WHEN e.generation=EXCLUDED.generation AND e.source_generation=EXCLUDED.source_generation AND e.parser_version=EXCLUDED.parser_version THEN LEAST(e.attempts+1,20) ELSE 1 END,
 retry_at=now()+make_interval(secs=>CASE WHEN e.generation=EXCLUDED.generation AND e.source_generation=EXCLUDED.source_generation AND e.parser_version=EXCLUDED.parser_version THEN LEAST(86400,60*power(2,LEAST(e.attempts,11))) ELSE 60 END),message_date=EXCLUDED.message_date,message_size=EXCLUDED.message_size,destination=EXCLUDED.destination`, j.SID, folder.Path, item.UID, sum, j.Generation, j.SourceGeneration, hostingerParserVersion, reason, item.Date, item.Size, localFolder(folder))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE mail_sources SET history_state='partial' WHERE id=$1::uuid AND generation=$2`, j.SID, j.SourceGeneration)
	if err != nil {
		return err
	}
	if j.Kind != "content" {
		_, err = tx.Exec(ctx, `UPDATE hostinger_jobs SET due_at=LEAST(due_at,(SELECT min(retry_at) FROM hostinger_message_errors WHERE source_id=$1::uuid AND active AND generation=$2 AND source_generation=$3)),requested=requested+1 WHERE source_id=$1::uuid AND kind='content' AND generation=$2 AND source_generation=$3`, j.SID, j.Generation, j.SourceGeneration)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Service) hostingerCachedFailure(ctx context.Context, j hostingerJob, folder string, uid int64, sum string) (bool, error) {
	tag, err := s.db.Exec(ctx, `UPDATE hostinger_message_errors e SET observed_at=now() FROM mail_sources s,provider_connections c,hostinger_jobs j
 WHERE e.source_id=$1::uuid AND e.folder=$2 AND e.uid=$3 AND e.digest=$4 AND e.active AND e.generation=$5 AND e.source_generation=$6 AND e.parser_version=$7
 AND s.id=e.source_id AND s.generation=$6 AND c.id=s.connection_id AND c.generation=$5 AND c.status='connected' AND j.id=$8::uuid AND j.lease_token=$9::uuid AND j.lease_until>now()`, j.SID, folder, uid, sum, j.Generation, j.SourceGeneration, hostingerParserVersion, j.ID, j.Token)
	return tag.RowsAffected() > 0, err
}

func (s *Service) hostingerClearFailures(ctx context.Context, j hostingerJob, folder string, uid int64) error {
	_, err := s.db.Exec(ctx, `WITH cleared AS (UPDATE hostinger_message_errors e SET active=false FROM mail_sources s,provider_connections c,hostinger_jobs j WHERE e.source_id=$1::uuid AND e.folder=$2 AND e.uid=$3 AND e.active
 AND s.id=e.source_id AND s.generation=$4 AND c.id=s.connection_id AND c.generation=$5 AND c.status='connected' AND j.id=$6::uuid AND j.lease_token=$7::uuid AND j.lease_until>now() RETURNING e.source_id)
 UPDATE hostinger_jobs SET due_at=now(),requested=requested+1 WHERE source_id=$1::uuid AND kind='history' AND generation=$5 AND source_generation=$4 AND EXISTS(SELECT 1 FROM cleared)`, j.SID, folder, uid, j.SourceGeneration, j.Generation, j.ID, j.Token)
	return err
}

func (s *Service) hostingerContentCurrent(ctx context.Context, j hostingerJob, folder string, uid int64, sum string) (bool, error) {
	var current bool
	err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM hostinger_occurrences o JOIN mail_sources s ON s.id=o.source_id JOIN provider_connections c ON c.id=s.connection_id JOIN inboxes i ON i.id=s.inbox_id JOIN hostinger_mailboxes h ON h.source_id=s.id
 JOIN mail_messages m ON m.source_id=o.source_id AND m.remote_message_id=o.message_key JOIN hostinger_jobs j ON j.id=$8::uuid
 WHERE o.source_id=$1::uuid AND o.folder=$2 AND o.uid=$3 AND o.digest=$4 AND o.parser_version=$5 AND s.generation=$6 AND c.generation=$7 AND c.status='connected' AND i.active AND h.available AND j.lease_token=$9::uuid AND j.lease_until>now()
 AND m.content_state='available' AND NOT EXISTS(SELECT 1 FROM mail_attachments a WHERE a.message_id=m.id AND (NOT a.preview_checked AND a.content_type IN ('image/png','image/jpeg','image/gif') OR (a.file_key IS NULL OR a.file_error<>'') AND a.file_error<>'original_unavailable')))`, j.SID, folder, uid, sum, hostingerParserVersion, j.SourceGeneration, j.Generation, j.ID, j.Token).Scan(&current)
	if err != nil || !current || s.files == nil {
		return current, err
	}
	rows, err := s.db.Query(ctx, `SELECT a.file_key,a.file_sha256,a.file_size FROM mail_attachments a JOIN mail_messages m ON m.id=a.message_id JOIN hostinger_occurrences o ON o.source_id=m.source_id AND o.message_key=m.remote_message_id WHERE o.source_id=$1::uuid AND o.folder=$2 AND o.uid=$3 AND o.digest=$4`, j.SID, folder, uid, sum)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var object mailfiles.Object
		if err = rows.Scan(&object.Key, &object.SHA256, &object.Size); err != nil {
			return false, err
		}
		if !s.files.Exists(object) {
			return false, nil
		}
	}
	return true, rows.Err()
}
