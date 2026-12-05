-- +goose Up
CREATE TABLE mail_shared_reads (
    message_id uuid PRIMARY KEY,
    inbox_id uuid NOT NULL,
    thread_id uuid NOT NULL,
    read_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY(message_id,inbox_id,thread_id) REFERENCES mail_messages(id,inbox_id,thread_id)
);
CREATE INDEX mail_shared_reads_thread ON mail_shared_reads(inbox_id,thread_id);
CREATE TABLE mail_shared_read_versions (
    inbox_id uuid NOT NULL,
    thread_id uuid NOT NULL,
    version bigint NOT NULL DEFAULT 0 CHECK (version>=0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(inbox_id,thread_id),
    FOREIGN KEY(thread_id,inbox_id) REFERENCES mail_threads(id,inbox_id)
);

-- Preserve messages already read by anyone. Legacy personal records are retained
-- solely for rollback; current application queries never consult or update them.
INSERT INTO mail_shared_reads(message_id,inbox_id,thread_id,read_at)
SELECT message_id,inbox_id,thread_id,min(read_at) FROM mail_message_reads
GROUP BY message_id,inbox_id,thread_id;
INSERT INTO mail_shared_read_versions(inbox_id,thread_id,version)
SELECT inbox_id,thread_id,max(version)+1 FROM mail_thread_read_versions
GROUP BY inbox_id,thread_id;
UPDATE mail_inbox_state SET list_revision=list_revision+1,updated_at=now();

-- +goose Down
-- Personal rollback restores the pre-conversion records; subsequent shared
-- changes cannot be attributed to an individual and are not copied to users.
DROP TABLE mail_shared_reads,mail_shared_read_versions;
UPDATE mail_inbox_state SET list_revision=list_revision+1,updated_at=now();
