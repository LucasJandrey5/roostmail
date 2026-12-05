-- +goose Up
CREATE EXTENSION IF NOT EXISTS unaccent WITH SCHEMA public;
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;
ALTER TABLE mail_messages ADD COLUMN search_revision bigint NOT NULL DEFAULT 1;
ALTER TABLE mail_inbox_state ADD COLUMN search_revision bigint NOT NULL DEFAULT 0;
CREATE TABLE mail_search_reads (
 user_id uuid NOT NULL REFERENCES users(id), inbox_id uuid NOT NULL REFERENCES inboxes(id),
 revision bigint NOT NULL DEFAULT 1, PRIMARY KEY(user_id,inbox_id)
);
CREATE TABLE mail_search_pending (
 message_id uuid PRIMARY KEY REFERENCES mail_messages(id) ON DELETE CASCADE,
 inbox_id uuid NOT NULL REFERENCES inboxes(id), revision bigint NOT NULL,
 due_at timestamptz NOT NULL DEFAULT now(), token uuid, failed boolean NOT NULL DEFAULT false
);
CREATE INDEX mail_search_pending_due ON mail_search_pending(due_at,message_id);
CREATE INDEX mail_search_pending_inbox ON mail_search_pending(inbox_id);
CREATE TABLE mail_search_documents (
 message_id uuid PRIMARY KEY, inbox_id uuid NOT NULL, thread_id uuid NOT NULL,
 revision bigint NOT NULL, indexed_at timestamptz NOT NULL DEFAULT now(),
 senders text[] NOT NULL, recipients text[] NOT NULL,
 FOREIGN KEY(message_id,inbox_id,thread_id) REFERENCES mail_messages(id,inbox_id,thread_id) ON DELETE CASCADE
);
CREATE INDEX mail_search_documents_inbox ON mail_search_documents(inbox_id,message_id);
CREATE INDEX mail_search_senders ON mail_search_documents USING gin(senders);
CREATE INDEX mail_search_recipients ON mail_search_documents USING gin(recipients);
CREATE TABLE mail_search_chunks (
 message_id uuid NOT NULL REFERENCES mail_search_documents(message_id) ON DELETE CASCADE,
 inbox_id uuid NOT NULL REFERENCES inboxes(id), ordinal integer NOT NULL,
 field integer NOT NULL, body text NOT NULL, vector tsvector NOT NULL, literals text[] NOT NULL,
 PRIMARY KEY(message_id,ordinal)
);
CREATE INDEX mail_search_chunks_inbox ON mail_search_chunks(inbox_id,message_id);
CREATE INDEX mail_search_chunks_vector ON mail_search_chunks USING gin(vector);
CREATE INDEX mail_search_chunks_literals ON mail_search_chunks USING gin(literals);
CREATE TABLE mail_search_terms (
 inbox_id uuid NOT NULL REFERENCES inboxes(id), term text NOT NULL, documents bigint NOT NULL CHECK(documents>0),
 PRIMARY KEY(inbox_id,term)
);
CREATE INDEX mail_search_terms_trigram ON mail_search_terms USING gin(term public.gin_trgm_ops);
CREATE TABLE mail_search_membership (
 message_id uuid NOT NULL REFERENCES mail_search_documents(message_id) ON DELETE CASCADE,
 inbox_id uuid NOT NULL, term text NOT NULL, field integer NOT NULL, ordinal integer NOT NULL, occurred_at timestamptz NOT NULL,
 PRIMARY KEY(message_id,term)
);
CREATE INDEX mail_search_membership_rank ON mail_search_membership(inbox_id,term,field,occurred_at DESC,message_id);
-- Dictionary-dependent normalization is deliberately STABLE, not IMMUTABLE.
-- +goose StatementBegin
CREATE FUNCTION mail_search_normalize(value text) RETURNS text LANGUAGE sql STABLE AS $$
 SELECT lower(public.unaccent(normalize(value,NFC)))
$$;
CREATE FUNCTION mail_search_dirty() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' THEN
  IF (NEW.metadata,NEW.text_body,NEW.html_body,NEW.search_revision) IS NOT DISTINCT FROM
     (OLD.metadata,OLD.text_body,OLD.html_body,OLD.search_revision) THEN RETURN NEW; END IF;
  NEW.search_revision := OLD.search_revision+1;
 END IF;
 RETURN NEW;
END $$;
CREATE FUNCTION mail_search_enqueue() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' OR NEW.search_revision<>OLD.search_revision THEN
  INSERT INTO mail_search_pending(message_id,inbox_id,revision) VALUES(NEW.id,NEW.inbox_id,NEW.search_revision)
  ON CONFLICT(message_id) DO UPDATE SET revision=EXCLUDED.revision,due_at=now(),token=NULL,failed=false;
  UPDATE mail_inbox_state SET search_revision=search_revision+1 WHERE inbox_id=NEW.inbox_id;
 END IF;
 RETURN NEW;
END $$;
CREATE FUNCTION mail_search_attachment_dirty() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  UPDATE mail_messages SET search_revision=search_revision+1 WHERE id=OLD.message_id;
  RETURN OLD;
 END IF;
 IF TG_OP='INSERT' OR NEW.filename IS DISTINCT FROM OLD.filename THEN
  UPDATE mail_messages SET search_revision=search_revision+1 WHERE id=NEW.message_id;
 END IF;
 RETURN NEW;
END $$;
CREATE FUNCTION mail_search_read_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO mail_search_reads(user_id,inbox_id) VALUES(NEW.user_id,NEW.inbox_id)
 ON CONFLICT(user_id,inbox_id) DO UPDATE SET revision=mail_search_reads.revision+1;
 RETURN NEW;
END $$;
CREATE FUNCTION mail_search_remove_terms() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 DELETE FROM mail_search_terms v USING mail_search_membership m
 WHERE m.message_id=OLD.message_id AND v.inbox_id=OLD.inbox_id AND v.term=m.term AND v.documents=1;
 UPDATE mail_search_terms v SET documents=documents-1 FROM mail_search_membership m
 WHERE m.message_id=OLD.message_id AND v.inbox_id=OLD.inbox_id AND v.term=m.term;
 UPDATE mail_inbox_state SET search_revision=search_revision+1 WHERE inbox_id=OLD.inbox_id;
 RETURN OLD;
END $$;
-- +goose StatementEnd
CREATE TRIGGER mail_search_dirty BEFORE UPDATE ON mail_messages FOR EACH ROW EXECUTE FUNCTION mail_search_dirty();
CREATE TRIGGER mail_search_enqueue AFTER INSERT OR UPDATE ON mail_messages FOR EACH ROW EXECUTE FUNCTION mail_search_enqueue();
CREATE TRIGGER mail_search_attachment_dirty AFTER INSERT OR UPDATE OR DELETE ON mail_attachments FOR EACH ROW EXECUTE FUNCTION mail_search_attachment_dirty();
CREATE TRIGGER mail_search_read_revision AFTER INSERT OR UPDATE ON mail_thread_read_versions FOR EACH ROW EXECUTE FUNCTION mail_search_read_revision();
CREATE TRIGGER mail_search_remove_terms BEFORE DELETE ON mail_search_documents FOR EACH ROW EXECUTE FUNCTION mail_search_remove_terms();
INSERT INTO mail_search_pending(message_id,inbox_id,revision) SELECT id,inbox_id,search_revision FROM mail_messages;

-- +goose Down
DROP TRIGGER mail_search_attachment_dirty ON mail_attachments;
DROP TRIGGER mail_search_enqueue ON mail_messages;
DROP TRIGGER mail_search_dirty ON mail_messages;
DROP TRIGGER mail_search_read_revision ON mail_thread_read_versions;
DROP TABLE mail_search_chunks,mail_search_membership,mail_search_terms,mail_search_documents,mail_search_pending,mail_search_reads;
DROP FUNCTION mail_search_normalize(text),mail_search_dirty(),mail_search_enqueue(),mail_search_attachment_dirty(),mail_search_read_revision(),mail_search_remove_terms();
ALTER TABLE mail_messages DROP COLUMN search_revision;
ALTER TABLE mail_inbox_state DROP COLUMN search_revision;
-- Extensions can be shared by other features; do not drop them on rollback.
