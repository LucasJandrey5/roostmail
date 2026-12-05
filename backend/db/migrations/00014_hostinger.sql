-- +goose Up
-- Installation ownership is persisted before any remote subscription request.
CREATE TABLE hostinger_connections (
 connection_id uuid PRIMARY KEY REFERENCES provider_connections(id),
 enabled_by uuid NOT NULL REFERENCES users(id),
 order_id text NOT NULL DEFAULT '', discovered_at timestamptz,
 discovery_errors jsonb NOT NULL DEFAULT '[]',
 next_discovery_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE hostinger_mailboxes (
 source_id uuid PRIMARY KEY REFERENCES mail_sources(id),
 ownership_id uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
 available boolean NOT NULL DEFAULT true,
 webhook_id text NOT NULL DEFAULT '', webhook_url text NOT NULL DEFAULT '',
 webhook_secret bytea, webhook_verified_at timestamptz,
 receiving_mode text NOT NULL DEFAULT 'polling' CHECK(receiving_mode IN ('polling','webhook')),
 callback_error text NOT NULL DEFAULT '', last_callback_at timestamptz, last_reconciled_at timestamptz,
 history_processed bigint NOT NULL DEFAULT 0, history_total bigint NOT NULL DEFAULT 0,
 history_passes integer NOT NULL DEFAULT 0, history_completed_at timestamptz
);
CREATE TABLE hostinger_jobs (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), connection_id uuid NOT NULL REFERENCES provider_connections(id),
 source_id uuid REFERENCES hostinger_mailboxes(source_id),
 kind text NOT NULL CHECK(kind IN ('discovery','webhook','history','receiving')),
 generation bigint NOT NULL, source_generation bigint NOT NULL DEFAULT 0,
 cursor jsonb NOT NULL DEFAULT '{}', due_at timestamptz NOT NULL DEFAULT now(),
 lease_token uuid, lease_until timestamptz, requested bigint NOT NULL DEFAULT 0,
 attempts integer NOT NULL DEFAULT 0, error_code text NOT NULL DEFAULT '',
 CHECK((kind='discovery')=(source_id IS NULL))
);
CREATE UNIQUE INDEX hostinger_connection_job ON hostinger_jobs(connection_id) WHERE source_id IS NULL;
CREATE UNIQUE INDEX hostinger_source_job ON hostinger_jobs(source_id,kind) WHERE source_id IS NOT NULL;
CREATE INDEX hostinger_jobs_due ON hostinger_jobs(kind,due_at);
-- Occurrence plus full RFC822 digest detects reused UIDs without treating a
-- Message-ID as globally unique. Identical content at distinct occurrences stays distinct.
CREATE TABLE hostinger_occurrences (
 source_id uuid NOT NULL REFERENCES mail_sources(id), folder text NOT NULL, uid bigint NOT NULL CHECK(uid>0),
 digest text NOT NULL, message_key text NOT NULL, observed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(source_id,folder,uid,digest)
);
CREATE TABLE hostinger_message_errors (
 source_id uuid NOT NULL REFERENCES mail_sources(id), folder text NOT NULL, uid bigint NOT NULL,
 digest text NOT NULL, error_code text NOT NULL, observed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(source_id,folder,uid,digest)
);
CREATE TABLE mail_outgoing (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), inbox_id uuid NOT NULL REFERENCES inboxes(id),
 source_id uuid NOT NULL REFERENCES mail_sources(id), connection_id uuid NOT NULL REFERENCES provider_connections(id),
 actor_id uuid NOT NULL REFERENCES users(id), request_id uuid NOT NULL,
 generation bigint NOT NULL, source_generation bigint NOT NULL, payload jsonb NOT NULL,
 reply_message_id uuid REFERENCES mail_messages(id), reply_digest text,
 state text NOT NULL DEFAULT 'queued' CHECK(state IN ('queued','dispatching','accepted','sent','delivered','uncertain','rejected')),
 error_code text NOT NULL DEFAULT '', dispatch_token uuid, dispatch_until timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(actor_id,inbox_id,request_id)
);
CREATE INDEX mail_outgoing_pending ON mail_outgoing(created_at) WHERE state IN ('queued','dispatching');

-- +goose Down
DROP TABLE mail_outgoing,hostinger_message_errors,hostinger_occurrences,hostinger_jobs,hostinger_mailboxes,hostinger_connections;
