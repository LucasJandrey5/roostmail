-- +goose Up
ALTER TABLE mail_sources ADD CONSTRAINT mail_sources_id_connection_unique UNIQUE(id,connection_id);
ALTER TABLE notification_sender_settings
    ADD COLUMN source_id uuid,
    ADD COLUMN mailbox_generation bigint,
    ADD COLUMN mailbox_address text NOT NULL DEFAULT '',
    ADD FOREIGN KEY(source_id,connection_id) REFERENCES mail_sources(id,connection_id),
    DROP CONSTRAINT notification_sender_settings_check;
ALTER TABLE notification_sender_settings ADD CONSTRAINT notification_sender_settings_check CHECK (
    NOT enabled OR (connection_id IS NOT NULL AND (
        (source_id IS NULL AND domain_id IS NOT NULL AND local_part<>'') OR
        (source_id IS NOT NULL AND domain_id IS NULL AND local_part='' AND mailbox_generation IS NOT NULL AND mailbox_generation>0 AND mailbox_address<>'')
    ))
);
-- A provider without remote idempotency must never repeat an uncertain dispatch.
ALTER TABLE login_notifications ADD COLUMN dispatch_started boolean NOT NULL DEFAULT false;

-- +goose Down
UPDATE login_notifications SET state='cancelled',error_code='notification_sender_changed',lease_token=NULL,lease_until=NULL
WHERE state IN ('queued','running') AND sender_version IN (SELECT version FROM notification_sender_settings WHERE source_id IS NOT NULL);
UPDATE notification_sender_settings SET enabled=false,source_id=NULL,mailbox_generation=NULL,mailbox_address='',version=version+1 WHERE source_id IS NOT NULL;
ALTER TABLE login_notifications DROP COLUMN dispatch_started;
ALTER TABLE notification_sender_settings DROP CONSTRAINT notification_sender_settings_check,
    DROP COLUMN source_id, DROP COLUMN mailbox_generation, DROP COLUMN mailbox_address;
ALTER TABLE notification_sender_settings ADD CONSTRAINT notification_sender_settings_check CHECK (NOT enabled OR (connection_id IS NOT NULL AND domain_id IS NOT NULL AND local_part<>''));
ALTER TABLE mail_sources DROP CONSTRAINT mail_sources_id_connection_unique;
