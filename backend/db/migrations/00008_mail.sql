-- +goose Up
CREATE TABLE mail_inbox_state (
    inbox_id uuid PRIMARY KEY REFERENCES inboxes(id),
    list_revision bigint NOT NULL DEFAULT 0 CHECK (list_revision>=0),
    message_sequence bigint NOT NULL DEFAULT 0 CHECK (message_sequence>=0),
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO mail_inbox_state(inbox_id) SELECT id FROM inboxes;
-- One provider identity within its own connection, one permanent local inbox.
-- Domains and another provider's resources are never prerequisites for a source.
CREATE TABLE mail_sources (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    inbox_id uuid NOT NULL UNIQUE REFERENCES inboxes(id),
    connection_id uuid NOT NULL,
    provider text NOT NULL,
    remote_inbox_id text NOT NULL CHECK (char_length(remote_inbox_id) BETWEEN 1 AND 512),
    generation bigint NOT NULL DEFAULT 1 CHECK (generation>0),
    history_state text NOT NULL DEFAULT 'none' CHECK (history_state IN ('none','partial','complete')),
    history_status text NOT NULL DEFAULT 'not_implemented' CHECK (history_status IN ('not_implemented','pending','running','complete','paused','failed')),
    history_error_code text NOT NULL DEFAULT '',
    history_updated_at timestamptz,
    receiving_status text NOT NULL DEFAULT 'not_implemented' CHECK (receiving_status IN ('not_implemented','pending','ready','delayed','paused','failed')),
    receiving_error_code text NOT NULL DEFAULT '',
    receiving_updated_at timestamptz,
    sending_status text NOT NULL DEFAULT 'not_implemented' CHECK (sending_status IN ('not_implemented','pending','ready','paused','failed')),
    sending_error_code text NOT NULL DEFAULT '',
    sending_updated_at timestamptz,
    FOREIGN KEY(connection_id,provider) REFERENCES provider_connections(id,provider),
    UNIQUE(connection_id,remote_inbox_id), UNIQUE(id,inbox_id)
);
CREATE TABLE mail_threads (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), inbox_id uuid NOT NULL, source_id uuid NOT NULL,
    remote_thread_id text NOT NULL, folder text NOT NULL CHECK (folder IN ('inbox','archive','spam','trash')),
    folder_version bigint NOT NULL DEFAULT 0 CHECK (folder_version>=0), folder_changed_at timestamptz NOT NULL DEFAULT now(),
    archive_cutoff_at timestamptz, subject text, latest_sender text, preview text,
    last_activity_at timestamptz NOT NULL, message_count bigint NOT NULL DEFAULT 0 CHECK (message_count>=0),
    has_outbound boolean NOT NULL DEFAULT false, has_attachments boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY(source_id,inbox_id) REFERENCES mail_sources(id,inbox_id),
    UNIQUE(source_id,remote_thread_id), UNIQUE(id,inbox_id,source_id), UNIQUE(id,inbox_id)
);
CREATE INDEX mail_threads_folder ON mail_threads(inbox_id,folder,last_activity_at DESC,id DESC);
CREATE INDEX mail_threads_sent ON mail_threads(inbox_id,last_activity_at DESC,id DESC) WHERE has_outbound AND folder NOT IN ('spam','trash');
CREATE TABLE mail_messages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), inbox_id uuid NOT NULL, source_id uuid NOT NULL, thread_id uuid NOT NULL,
    remote_message_id text NOT NULL, ingest_sequence bigint NOT NULL CHECK (ingest_sequence>0),
    occurred_at timestamptz NOT NULL, direction text NOT NULL CHECK (direction IN ('inbound','outbound')),
    metadata jsonb NOT NULL, text_body text, html_body text,
    content_state text NOT NULL DEFAULT 'available' CHECK (content_state IN ('available','unavailable')),
    content_error_code text NOT NULL DEFAULT '', first_seen_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (COALESCE(octet_length(text_body),0)+COALESCE(octet_length(html_body),0)<=8388608),
    FOREIGN KEY(thread_id,inbox_id,source_id) REFERENCES mail_threads(id,inbox_id,source_id),
    UNIQUE(source_id,remote_message_id), UNIQUE(id,inbox_id,thread_id), UNIQUE(inbox_id,ingest_sequence)
);
CREATE INDEX mail_messages_order ON mail_messages(inbox_id,thread_id,occurred_at,id);
CREATE INDEX mail_messages_snapshot ON mail_messages(inbox_id,thread_id,ingest_sequence);
CREATE INDEX mail_messages_unread ON mail_messages(inbox_id,thread_id,id) WHERE direction='inbound';
CREATE TABLE mail_attachments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), message_id uuid NOT NULL, inbox_id uuid NOT NULL, thread_id uuid NOT NULL,
    remote_attachment_id text NOT NULL, filename text, content_type text, size_bytes bigint CHECK (size_bytes>=0), content_id text,
    FOREIGN KEY(message_id,inbox_id,thread_id) REFERENCES mail_messages(id,inbox_id,thread_id), UNIQUE(message_id,remote_attachment_id)
);
CREATE INDEX mail_attachments_message ON mail_attachments(inbox_id,message_id);
CREATE TABLE mail_thread_read_versions (
    user_id uuid NOT NULL REFERENCES users(id), thread_id uuid NOT NULL, inbox_id uuid NOT NULL,
    version bigint NOT NULL DEFAULT 0 CHECK (version>=0), updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(user_id,thread_id,inbox_id), FOREIGN KEY(thread_id,inbox_id) REFERENCES mail_threads(id,inbox_id)
);
CREATE TABLE mail_message_reads (
    user_id uuid NOT NULL REFERENCES users(id), message_id uuid NOT NULL, inbox_id uuid NOT NULL, thread_id uuid NOT NULL,
    read_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(user_id,message_id),
    FOREIGN KEY(message_id,inbox_id,thread_id) REFERENCES mail_messages(id,inbox_id,thread_id)
);
CREATE INDEX mail_reads_thread ON mail_message_reads(user_id,inbox_id,thread_id);
CREATE TABLE mail_folder_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, inbox_id uuid NOT NULL, thread_id uuid NOT NULL,
    actor_id uuid REFERENCES users(id), old_folder text NOT NULL, new_folder text NOT NULL, version bigint NOT NULL,
    reason text NOT NULL CHECK (reason IN ('user_move','new_inbound')), occurred_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY(thread_id,inbox_id) REFERENCES mail_threads(id,inbox_id)
);
CREATE INDEX mail_folder_audit ON mail_folder_events(inbox_id,thread_id,id);


-- A bound address cannot drift through the ordinary local inbox API.
-- +goose StatementBegin
CREATE FUNCTION guard_provider_inbox_address() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.address IS DISTINCT FROM OLD.address AND EXISTS
        (SELECT 1 FROM mail_sources WHERE inbox_id=OLD.inbox_id) THEN
        RAISE EXCEPTION 'provider-bound address' USING ERRCODE='23514',CONSTRAINT='provider_bound_address';
    END IF;
    RETURN NEW;
END; $$;
-- +goose StatementEnd
CREATE TRIGGER provider_bound_address BEFORE UPDATE ON inbox_addresses FOR EACH ROW EXECUTE FUNCTION guard_provider_inbox_address();
-- +goose StatementBegin
CREATE FUNCTION initialize_mail_inbox() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO mail_inbox_state(inbox_id) VALUES(NEW.id);
    RETURN NULL;
END; $$;
-- +goose StatementEnd
CREATE TRIGGER mail_inbox AFTER INSERT ON inboxes FOR EACH ROW EXECUTE FUNCTION initialize_mail_inbox();
-- A credential change fences work and invalidates readiness independently.
-- +goose StatementBegin
CREATE FUNCTION invalidate_mail_connection() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.generation<>OLD.generation THEN
        UPDATE mail_sources SET generation=generation+1,
            history_status=CASE WHEN history_status='not_implemented' THEN history_status ELSE 'paused' END,
            receiving_status=CASE WHEN receiving_status='not_implemented' THEN receiving_status ELSE 'paused' END,
            sending_status=CASE WHEN sending_status='not_implemented' THEN sending_status ELSE 'paused' END
        WHERE connection_id=NEW.id;
    END IF;
    RETURN NULL;
END; $$;
-- +goose StatementEnd
CREATE TRIGGER mail_connection AFTER UPDATE OF generation ON provider_connections FOR EACH ROW EXECUTE FUNCTION invalidate_mail_connection();

-- +goose Down
DROP TRIGGER mail_connection ON provider_connections;
DROP FUNCTION invalidate_mail_connection();
DROP TRIGGER mail_inbox ON inboxes;
DROP FUNCTION initialize_mail_inbox();
DROP TRIGGER provider_bound_address ON inbox_addresses;
DROP FUNCTION guard_provider_inbox_address();
DROP TABLE mail_folder_events,mail_message_reads,mail_thread_read_versions,mail_attachments,mail_messages,mail_threads,mail_sources,mail_inbox_state;
