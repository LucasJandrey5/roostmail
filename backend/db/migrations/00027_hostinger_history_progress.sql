-- +goose Up
ALTER TABLE hostinger_occurrences ADD COLUMN parser_version integer NOT NULL DEFAULT 0;
ALTER TABLE hostinger_mailboxes ADD COLUMN history_progress_at timestamptz;
ALTER TABLE hostinger_mailboxes ADD COLUMN history_last_error text NOT NULL DEFAULT '';
ALTER TABLE hostinger_mailboxes ADD COLUMN history_http_status integer NOT NULL DEFAULT 0;
ALTER TABLE hostinger_message_errors
 ADD COLUMN generation bigint NOT NULL DEFAULT 0,
 ADD COLUMN source_generation bigint NOT NULL DEFAULT 0,
 ADD COLUMN parser_version integer NOT NULL DEFAULT 0,
 ADD COLUMN active boolean NOT NULL DEFAULT false,
 ADD COLUMN reason text NOT NULL DEFAULT 'mime_invalid',
 ADD COLUMN attempts integer NOT NULL DEFAULT 0,
 ADD COLUMN retry_at timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN message_date timestamptz,
 ADD COLUMN message_size bigint NOT NULL DEFAULT 0,
 ADD COLUMN destination text NOT NULL DEFAULT 'archive';
CREATE INDEX hostinger_errors_retry ON hostinger_message_errors(source_id,retry_at) WHERE active;
ALTER TABLE hostinger_jobs DROP CONSTRAINT hostinger_jobs_kind_check;
ALTER TABLE hostinger_jobs ADD CONSTRAINT hostinger_jobs_kind_check CHECK(kind IN ('discovery','webhook','history','receiving','content'));
INSERT INTO hostinger_jobs(connection_id,source_id,kind,generation,source_generation)
 SELECT s.connection_id,s.id,'content',c.generation,s.generation FROM hostinger_mailboxes h
 JOIN mail_sources s ON s.id=h.source_id JOIN provider_connections c ON c.id=s.connection_id;

-- One projection supplies both administrator and authorized inbox status.
CREATE VIEW hostinger_source_progress AS
SELECT s.id AS source_id,s.inbox_id,s.connection_id,
 CASE WHEN NOT i.active OR c.status<>'connected' OR NOT h.available THEN 'paused'
      WHEN j.lease_until>now() OR j.error_code='' AND j.cursor->'folders' IS NOT NULL AND j.cursor->'folders'<>'null'::jsonb THEN 'running'
      WHEN j.error_code<>'' THEN 'pending' ELSE s.history_status END AS history_status,
 CASE WHEN NOT i.active OR c.status<>'connected' OR NOT h.available THEN 'paused'
      WHEN j.error_code<>'' AND NOT COALESCE(j.lease_until>now(),false) THEN 'retrying'
      WHEN j.lease_until>now() OR j.cursor->'folders' IS NOT NULL AND j.cursor->'folders'<>'null'::jsonb THEN
        CASE WHEN COALESCE(h.history_progress_at,s.history_updated_at)<now()-interval '3 minutes' AND NOT COALESCE(j.lease_until>now(),false) THEN 'waiting'
             WHEN h.history_completed_at IS NOT NULL THEN 'verifying' ELSE 'running' END
      WHEN s.history_status='complete' AND s.history_state='partial' THEN 'partial'
      ELSE s.history_status END AS history_phase,
 s.history_state AS coverage,h.history_progress_at AS last_progress_at,h.history_completed_at AS last_history_check_at,
 h.history_last_error AS last_error_code,h.history_http_status AS last_http_status,
 CASE WHEN j.error_code<>'' AND NOT COALESCE(j.lease_until>now(),false) THEN j.due_at END AS retry_at,
 (SELECT count(*) FROM mail_messages m WHERE m.source_id=s.id) AS stored_messages,
 (SELECT count(DISTINCT (e.folder,e.uid)) FROM hostinger_message_errors e WHERE e.source_id=s.id AND e.active AND e.generation=c.generation AND e.source_generation=s.generation) AS exceptions,
 (SELECT min(e.retry_at) FROM hostinger_message_errors e WHERE e.source_id=s.id AND e.active AND e.generation=c.generation AND e.source_generation=s.generation) AS exception_retry_at,
 CASE WHEN NOT i.active OR c.status<>'connected' OR NOT h.available THEN 'paused'
      WHEN h.last_reconciled_at IS NOT NULL AND h.last_reconciled_at<now()-interval '3 minutes' THEN 'delayed'
      WHEN s.receiving_error_code='hostinger_content_invalid' AND h.last_reconciled_at IS NOT NULL THEN 'ready'
      ELSE s.receiving_status END AS receiving_status
 FROM hostinger_mailboxes h JOIN mail_sources s ON s.id=h.source_id
 JOIN inboxes i ON i.id=s.inbox_id JOIN provider_connections c ON c.id=s.connection_id
 LEFT JOIN hostinger_jobs j ON j.source_id=s.id AND j.kind='history';

-- +goose Down
DROP VIEW hostinger_source_progress;
DELETE FROM hostinger_jobs WHERE kind='content';
ALTER TABLE hostinger_jobs DROP CONSTRAINT hostinger_jobs_kind_check;
ALTER TABLE hostinger_jobs ADD CONSTRAINT hostinger_jobs_kind_check CHECK(kind IN ('discovery','webhook','history','receiving'));
DROP INDEX hostinger_errors_retry;
ALTER TABLE hostinger_message_errors DROP COLUMN generation,DROP COLUMN source_generation,DROP COLUMN parser_version,DROP COLUMN active,DROP COLUMN reason,DROP COLUMN attempts,DROP COLUMN retry_at,DROP COLUMN message_date,DROP COLUMN message_size,DROP COLUMN destination;
ALTER TABLE hostinger_mailboxes DROP COLUMN history_progress_at,DROP COLUMN history_last_error,DROP COLUMN history_http_status;
ALTER TABLE hostinger_occurrences DROP COLUMN parser_version;
