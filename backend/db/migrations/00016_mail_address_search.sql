-- +goose Up
-- Replay only messages whose address metadata can still contain MIME words.
-- Existing triggers fence stale projections/cursors and coalesce queue work.
UPDATE mail_messages SET search_revision=search_revision+1
WHERE COALESCE(metadata->>'from','') LIKE '%=?%'
 OR COALESCE(metadata->>'to','') LIKE '%=?%'
 OR COALESCE(metadata->>'cc','') LIKE '%=?%'
 OR COALESCE(metadata->>'bcc','') LIKE '%=?%'
 OR COALESCE(metadata->>'reply_to','') LIKE '%=?%';

-- +goose Down
-- Search revisions and rebuilt derived projections need no data rollback.
SELECT 1;
