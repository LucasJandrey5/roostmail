-- +goose Up
ALTER TABLE users ADD COLUMN regional_format text NOT NULL DEFAULT 'en-US'
 CHECK (regional_format IN ('en-US', 'pt-BR'));

-- +goose Down
ALTER TABLE users DROP COLUMN regional_format;
