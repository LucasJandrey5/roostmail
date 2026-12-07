-- +goose Up
ALTER TABLE mail_search_documents ADD COLUMN coverage text NOT NULL DEFAULT 'complete' CHECK(coverage IN ('complete','partial'));
ALTER TABLE mail_search_documents ADD COLUMN error_code text NOT NULL DEFAULT '';
ALTER TABLE mail_search_pending ADD COLUMN error_code text NOT NULL DEFAULT '';
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mail_search_dirty() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' THEN
  IF (NEW.metadata,NEW.text_body,NEW.html_body,NEW.content_state,NEW.search_revision) IS NOT DISTINCT FROM
     (OLD.metadata,OLD.text_body,OLD.html_body,OLD.content_state,OLD.search_revision) THEN RETURN NEW; END IF;
  NEW.search_revision := OLD.search_revision+1;
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION mail_search_enqueue() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' OR NEW.search_revision<>OLD.search_revision THEN
  INSERT INTO mail_search_pending(message_id,inbox_id,revision) VALUES(NEW.id,NEW.inbox_id,NEW.search_revision)
  ON CONFLICT(message_id) DO UPDATE SET revision=EXCLUDED.revision,due_at=now(),token=NULL,failed=false,error_code='';
  UPDATE mail_inbox_state SET search_revision=search_revision+1 WHERE inbox_id=NEW.inbox_id;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
UPDATE mail_search_pending SET due_at=now(),token=NULL WHERE failed;
INSERT INTO mail_search_pending(message_id,inbox_id,revision)
 SELECT id,inbox_id,search_revision FROM mail_messages WHERE content_state<>'available'
 ON CONFLICT(message_id) DO UPDATE SET due_at=now(),token=NULL;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mail_search_dirty() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' THEN
  IF (NEW.metadata,NEW.text_body,NEW.html_body,NEW.search_revision) IS NOT DISTINCT FROM
     (OLD.metadata,OLD.text_body,OLD.html_body,OLD.search_revision) THEN RETURN NEW; END IF;
  NEW.search_revision := OLD.search_revision+1;
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION mail_search_enqueue() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' OR NEW.search_revision<>OLD.search_revision THEN
  INSERT INTO mail_search_pending(message_id,inbox_id,revision) VALUES(NEW.id,NEW.inbox_id,NEW.search_revision)
  ON CONFLICT(message_id) DO UPDATE SET revision=EXCLUDED.revision,due_at=now(),token=NULL,failed=false;
  UPDATE mail_inbox_state SET search_revision=search_revision+1 WHERE inbox_id=NEW.inbox_id;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
ALTER TABLE mail_search_pending DROP COLUMN error_code;
ALTER TABLE mail_search_documents DROP COLUMN error_code,DROP COLUMN coverage;
