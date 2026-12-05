-- +goose Up
ALTER TABLE mail_drafts ADD COLUMN body_document jsonb
 CHECK (body_document IS NULL OR (jsonb_typeof(body_document)='object' AND octet_length(body_document::text)<=524288));

-- +goose Down
ALTER TABLE mail_drafts DROP COLUMN body_document;
