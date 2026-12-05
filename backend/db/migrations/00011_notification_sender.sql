-- +goose Up
-- This catalog belongs only to Resend sign-in notices, never to mailbox binding.
CREATE TABLE resend_sender_domains (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    connection_id uuid NOT NULL REFERENCES provider_connections(id),
    provider_id text NOT NULL,
    name text NOT NULL,
    region text NOT NULL,
    snapshot jsonb NOT NULL,
    lifecycle text NOT NULL DEFAULT 'active' CHECK (lifecycle IN ('active','suspended')),
    synced_at timestamptz NOT NULL DEFAULT now(),
    error_code text NOT NULL DEFAULT '',
    UNIQUE(connection_id,provider_id), UNIQUE(id,connection_id)
);
CREATE TABLE notification_sender_settings (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    enabled boolean NOT NULL DEFAULT false,
    connection_id uuid REFERENCES provider_connections(id),
    domain_id uuid,
    local_part text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1,
    updated_by uuid REFERENCES users(id),
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY(domain_id,connection_id) REFERENCES resend_sender_domains(id,connection_id),
    CHECK (NOT enabled OR (connection_id IS NOT NULL AND domain_id IS NOT NULL AND local_part<>''))
);
INSERT INTO notification_sender_settings(singleton) VALUES(true);
ALTER TABLE login_notifications ADD COLUMN sender_version bigint NOT NULL DEFAULT 0;
ALTER TABLE login_notifications ADD COLUMN source_generation bigint;
-- Previously unbound notices must never be rerouted through a newly selected key.
UPDATE login_notifications SET state='cancelled',error_code='notification_sender_changed',lease_token=NULL,lease_until=NULL
    WHERE state IN ('queued','running');

-- +goose Down
ALTER TABLE login_notifications DROP COLUMN source_generation, DROP COLUMN sender_version;
DROP TABLE notification_sender_settings;
DROP TABLE resend_sender_domains;
