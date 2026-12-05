-- +goose Up
-- Favorites belong to the local inbox, independently of users and provider flags.
ALTER TABLE mail_messages ADD COLUMN is_favorite boolean NOT NULL DEFAULT false;
CREATE INDEX mail_messages_favorites ON mail_messages(inbox_id,thread_id,occurred_at DESC,id DESC) WHERE is_favorite;

-- +goose Down
DROP INDEX mail_messages_favorites;
ALTER TABLE mail_messages DROP COLUMN is_favorite;
