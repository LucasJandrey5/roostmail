-- +goose Up
ALTER TABLE mail_attachments
 ADD COLUMN file_key text,
 ADD COLUMN file_sha256 text,
 ADD COLUMN file_size bigint,
 ADD COLUMN file_error text NOT NULL DEFAULT '',
 ADD CONSTRAINT attachment_file_bounds CHECK (
  (file_key IS NULL AND file_sha256 IS NULL AND file_size IS NULL) OR
  (file_key IS NOT NULL AND file_sha256 IS NOT NULL AND file_size IS NOT NULL
   AND file_key ~ '^[a-f0-9]{64}$' AND file_sha256 ~ '^[a-f0-9]{64}$' AND file_size BETWEEN 0 AND 26214400));
CREATE UNIQUE INDEX mail_attachment_file_key ON mail_attachments(file_key) WHERE file_key IS NOT NULL;
ALTER TABLE mail_attachment_preview_jobs ADD COLUMN interactive boolean NOT NULL DEFAULT false,
 ADD COLUMN error_code text NOT NULL DEFAULT '', ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();
CREATE TABLE mail_file_deletions (file_key text PRIMARY KEY, due_at timestamptz NOT NULL DEFAULT now()+interval '24 hours');
-- +goose StatementBegin
CREATE FUNCTION mail_queue_file_deletion() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.file_key IS NOT NULL AND (TG_OP='DELETE' OR OLD.file_key IS DISTINCT FROM NEW.file_key) THEN
  INSERT INTO mail_file_deletions(file_key) VALUES(OLD.file_key) ON CONFLICT DO NOTHING;
 END IF;
 RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER mail_attachment_file_cleanup AFTER DELETE OR UPDATE OF file_key ON mail_attachments
 FOR EACH ROW EXECUTE FUNCTION mail_queue_file_deletion();

-- +goose Down
DROP TRIGGER mail_attachment_file_cleanup ON mail_attachments;
DROP FUNCTION mail_queue_file_deletion();
DROP TABLE mail_file_deletions;
ALTER TABLE mail_attachment_preview_jobs DROP COLUMN interactive, DROP COLUMN error_code, DROP COLUMN updated_at;
DROP INDEX mail_attachment_file_key;
ALTER TABLE mail_attachments DROP CONSTRAINT attachment_file_bounds, DROP COLUMN file_key,
 DROP COLUMN file_sha256,DROP COLUMN file_size,DROP COLUMN file_error;
