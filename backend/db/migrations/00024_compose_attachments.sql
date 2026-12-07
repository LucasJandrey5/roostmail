-- +goose Up
CREATE TABLE mail_compose_files (
 id uuid PRIMARY KEY,
 owner_id uuid NOT NULL REFERENCES users(id),
 inbox_id uuid NOT NULL REFERENCES inboxes(id),
 draft_id uuid NOT NULL REFERENCES mail_drafts(id),
 filename text NOT NULL CHECK(octet_length(filename) BETWEEN 1 AND 255),
 file_key text NOT NULL UNIQUE CHECK(file_key ~ '^[a-f0-9]{64}$'),
 file_sha256 text NOT NULL CHECK(file_sha256 ~ '^[a-f0-9]{64}$'),
 file_size bigint NOT NULL CHECK(file_size BETWEEN 0 AND 5242880),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX mail_compose_files_owner ON mail_compose_files(owner_id,created_at);
CREATE TRIGGER mail_compose_file_cleanup AFTER DELETE ON mail_compose_files FOR EACH ROW EXECUTE FUNCTION mail_queue_file_deletion();
ALTER TABLE mail_drafts ADD COLUMN attachment_ids uuid[] NOT NULL DEFAULT '{}' CHECK(cardinality(attachment_ids)<=20);
ALTER TABLE mail_outgoing ADD COLUMN attachment_ids uuid[] NOT NULL DEFAULT '{}' CHECK(cardinality(attachment_ids)<=20);
-- +goose Down
ALTER TABLE mail_outgoing DROP COLUMN attachment_ids;
ALTER TABLE mail_drafts DROP COLUMN attachment_ids;
DROP TABLE mail_compose_files;
