-- +goose Up
ALTER TABLE mail_attachments
 ADD COLUMN preview_checked boolean NOT NULL DEFAULT false,
 ADD COLUMN thumbnail_png bytea,
 ADD COLUMN preview_png bytea,
 ADD CONSTRAINT attachment_preview_bounds CHECK (
   (thumbnail_png IS NULL AND preview_png IS NULL) OR
   (preview_checked AND thumbnail_png IS NOT NULL AND preview_png IS NOT NULL AND octet_length(thumbnail_png) BETWEEN 1 AND 524288
    AND octet_length(preview_png) BETWEEN 1 AND 2097152));

CREATE TABLE mail_attachment_preview_jobs (
 message_id uuid PRIMARY KEY REFERENCES mail_messages(id) ON DELETE CASCADE,
 attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 3),
 due_at timestamptz NOT NULL DEFAULT now(),
 lease_token uuid,
 lease_until timestamptz
);
CREATE INDEX mail_attachment_preview_due ON mail_attachment_preview_jobs(due_at) WHERE attempts<3;

-- +goose Down
DROP TABLE mail_attachment_preview_jobs;
ALTER TABLE mail_attachments DROP CONSTRAINT attachment_preview_bounds,
 DROP COLUMN preview_checked, DROP COLUMN thumbnail_png, DROP COLUMN preview_png;
