-- +goose Up
ALTER TABLE sessions ADD COLUMN login_alert_pending boolean NOT NULL DEFAULT false;
ALTER TABLE sessions ADD COLUMN login_locale text NOT NULL DEFAULT 'en' CHECK (login_locale IN ('en', 'pt-BR'));

CREATE TABLE login_notifications (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    audit_id bigint NOT NULL UNIQUE REFERENCES login_attempts(id) ON DELETE CASCADE,
    recipient text NOT NULL,
    locale text NOT NULL CHECK (locale IN ('en', 'pt-BR')),
    state text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'running', 'sent', 'failed', 'expired', 'cancelled')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 6),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    available_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    lease_token uuid,
    lease_until timestamptz,
    payload jsonb,
    provider_id text,
    error_code text,
    sent_at timestamptz
);
CREATE INDEX login_notifications_due_idx ON login_notifications(available_at, created_at)
    WHERE state IN ('queued', 'running');

-- +goose Down
DROP TABLE login_notifications;
ALTER TABLE sessions DROP COLUMN login_locale, DROP COLUMN login_alert_pending;
