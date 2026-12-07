-- +goose Up
ALTER TABLE inboxes ADD COLUMN connection_id uuid REFERENCES provider_connections(id);
UPDATE inboxes i SET connection_id=s.connection_id FROM mail_sources s WHERE s.inbox_id=i.id;
ALTER TABLE inboxes ADD CONSTRAINT inbox_connection_owner UNIQUE(id,connection_id);

-- Discoveries may adopt legacy unbound inboxes, but never another connection's inbox.
-- +goose StatementBegin
CREATE FUNCTION assign_inbox_connection() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE inboxes SET connection_id=NEW.connection_id
        WHERE id=NEW.inbox_id AND connection_id IS NULL;
    RETURN NEW;
END; $$;
-- +goose StatementEnd
CREATE TRIGGER inbox_connection BEFORE INSERT OR UPDATE ON mail_sources
    FOR EACH ROW EXECUTE FUNCTION assign_inbox_connection();
ALTER TABLE mail_sources ADD CONSTRAINT mail_source_inbox_connection
    FOREIGN KEY(inbox_id,connection_id) REFERENCES inboxes(id,connection_id);

-- +goose Down
ALTER TABLE mail_sources DROP CONSTRAINT mail_source_inbox_connection;
DROP TRIGGER inbox_connection ON mail_sources;
DROP FUNCTION assign_inbox_connection();
ALTER TABLE inboxes DROP CONSTRAINT inbox_connection_owner;
ALTER TABLE inboxes DROP COLUMN connection_id;
