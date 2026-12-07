-- +goose Up
CREATE TABLE mail_raw_sources (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), source_id uuid NOT NULL, inbox_id uuid NOT NULL,
 folder text NOT NULL, uid bigint NOT NULL CHECK(uid>0), digest text NOT NULL CHECK(digest~'^[a-f0-9]{64}$'),
 file_key text NOT NULL CHECK(file_key~'^[a-f0-9]{64}$'), file_size bigint NOT NULL CHECK(file_size BETWEEN 0 AND 134217728),
 occurred_at timestamptz NOT NULL, destination text NOT NULL CHECK(destination IN ('inbox','sent','archive','spam','trash')),
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','complete','failed')),
 parser_version integer NOT NULL DEFAULT 0, error_code text NOT NULL DEFAULT '',
 attempts integer NOT NULL DEFAULT 0, retry_at timestamptz NOT NULL DEFAULT now(),
 message_id uuid REFERENCES mail_messages(id), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(source_id,inbox_id) REFERENCES mail_sources(id,inbox_id), UNIQUE(source_id,folder,uid,digest)
);
CREATE INDEX mail_raw_conversion ON mail_raw_sources(source_id,state,retry_at);
ALTER TABLE mail_capture_items ADD COLUMN raw_id uuid REFERENCES mail_raw_sources(id);
UPDATE hostinger_jobs SET due_at=now(),requested=requested+1 WHERE kind='content';

-- +goose Down
ALTER TABLE mail_capture_items DROP COLUMN raw_id;
DROP TABLE mail_raw_sources;
