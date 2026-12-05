-- +goose Up
CREATE TABLE provider_connections (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider text NOT NULL CHECK (provider IN ('resend','hostinger')),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    credential bytea,
    fingerprint text,
    generation bigint NOT NULL DEFAULT 1 CHECK (generation>0),
    status text NOT NULL DEFAULT 'connected' CHECK (status IN ('connected','unavailable','restricted','disconnected')),
    last_checked_at timestamptz,
    error_code text NOT NULL DEFAULT '',
    mail_lease_until timestamptz,
    mail_lease_token uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(id,provider),
    CHECK ((credential IS NULL) = (fingerprint IS NULL)),
    CHECK (status<>'connected' OR credential IS NOT NULL)
);
CREATE UNIQUE INDEX provider_connections_key ON provider_connections(provider,fingerprint) WHERE credential IS NOT NULL;
CREATE TABLE provider_audit_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    connection_id uuid NOT NULL REFERENCES provider_connections(id),
    actor_id uuid NOT NULL REFERENCES users(id),
    action text NOT NULL,
    outcome text NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE provider_audit_events,provider_connections;
