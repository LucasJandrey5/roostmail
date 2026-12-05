-- +goose Up
ALTER TABLE installation_state ADD COLUMN totp_required boolean NOT NULL DEFAULT false;
ALTER TABLE sessions ADD COLUMN mfa_verified_at timestamptz;
ALTER TABLE sessions ADD COLUMN mfa_pending_until timestamptz NOT NULL DEFAULT (CURRENT_TIMESTAMP + INTERVAL '10 minutes');
ALTER TABLE login_attempts DROP CONSTRAINT login_attempts_outcome_check;
ALTER TABLE login_attempts ADD CONSTRAINT login_attempts_outcome_check CHECK (outcome IN ('success','failure','throttled','error','pending'));

CREATE TABLE user_totp (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    secret_encrypted bytea NOT NULL,
    last_counter bigint NOT NULL DEFAULT -1,
    enabled_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE totp_enrollments (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    session_hash bytea NOT NULL REFERENCES sessions(token_hash) ON DELETE CASCADE,
    secret_encrypted bytea NOT NULL,
    expires_at timestamptz NOT NULL DEFAULT (CURRENT_TIMESTAMP + INTERVAL '10 minutes')
);
CREATE TABLE totp_recovery_codes (
    user_id uuid NOT NULL REFERENCES user_totp(user_id) ON DELETE CASCADE,
    code_hash bytea NOT NULL CHECK (octet_length(code_hash)=32),
    PRIMARY KEY (user_id, code_hash)
);

-- +goose Down
DROP TABLE totp_recovery_codes;
DROP TABLE totp_enrollments;
DROP TABLE user_totp;
-- Pending events remain honest historical records after rollback.
ALTER TABLE sessions DROP COLUMN mfa_pending_until, DROP COLUMN mfa_verified_at;
ALTER TABLE installation_state DROP COLUMN totp_required;
