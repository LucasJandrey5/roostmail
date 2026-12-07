-- +goose Up
ALTER TABLE mail_inbox_state ADD COLUMN capture_revision bigint NOT NULL DEFAULT 0 CHECK(capture_revision>=0);
CREATE TABLE mail_capture_items (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), source_id uuid NOT NULL, inbox_id uuid NOT NULL,
 generation bigint NOT NULL CHECK(generation>0), source_generation bigint NOT NULL CHECK(source_generation>0),
 folder text NOT NULL, uid bigint NOT NULL CHECK(uid>0),
 destination text NOT NULL CHECK(destination IN ('inbox','sent','archive','spam','trash')),
 metadata jsonb NOT NULL DEFAULT '{}' CHECK(octet_length(metadata::text)<=262144),
 occurred_at timestamptz NOT NULL, reported_size bigint NOT NULL DEFAULT 0 CHECK(reported_size>=0),
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','unavailable')),
 error_code text NOT NULL DEFAULT '', message_id uuid REFERENCES mail_messages(id),
 observed_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(source_id,inbox_id) REFERENCES mail_sources(id,inbox_id), UNIQUE(source_id,folder,uid)
);
CREATE INDEX mail_capture_pending ON mail_capture_items(inbox_id,destination,occurred_at DESC,id DESC) WHERE message_id IS NULL;
INSERT INTO mail_capture_items(source_id,inbox_id,generation,source_generation,folder,uid,destination,metadata,occurred_at,message_id)
 SELECT DISTINCT ON(o.source_id,o.folder,o.uid) o.source_id,s.inbox_id,c.generation,s.generation,o.folder,o.uid,
 CASE WHEN m.direction='outbound' THEN 'sent' ELSE t.folder END,m.metadata,m.occurred_at,m.id
 FROM hostinger_occurrences o JOIN mail_sources s ON s.id=o.source_id JOIN provider_connections c ON c.id=s.connection_id
 JOIN mail_messages m ON m.source_id=o.source_id AND m.remote_message_id=o.message_key JOIN mail_threads t ON t.id=m.thread_id
 ORDER BY o.source_id,o.folder,o.uid,o.observed_at DESC;
INSERT INTO mail_capture_items(source_id,inbox_id,generation,source_generation,folder,uid,destination,occurred_at,reported_size,state,error_code)
 SELECT DISTINCT ON(e.source_id,e.folder,e.uid) e.source_id,s.inbox_id,c.generation,s.generation,e.folder,e.uid,e.destination,
 COALESCE(e.message_date,e.observed_at),GREATEST(e.message_size,0),'unavailable',e.reason
 FROM hostinger_message_errors e JOIN mail_sources s ON s.id=e.source_id JOIN provider_connections c ON c.id=s.connection_id
 WHERE e.active AND e.generation=c.generation AND e.source_generation=s.generation
 ORDER BY e.source_id,e.folder,e.uid,e.observed_at DESC ON CONFLICT(source_id,folder,uid) DO NOTHING;

-- +goose Down
DROP TABLE mail_capture_items;
ALTER TABLE mail_inbox_state DROP COLUMN capture_revision;
