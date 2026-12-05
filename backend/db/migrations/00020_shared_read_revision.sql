-- +goose Up
ALTER TABLE mail_inbox_state ADD COLUMN read_revision bigint NOT NULL DEFAULT 0 CHECK (read_revision>=0);

-- +goose Down
ALTER TABLE mail_inbox_state DROP COLUMN read_revision;
