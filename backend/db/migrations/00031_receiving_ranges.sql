-- +goose Up
CREATE TABLE hostinger_receiving_boundaries (
 source_id uuid NOT NULL REFERENCES hostinger_mailboxes(source_id), folder text NOT NULL,
 generation bigint NOT NULL, source_generation bigint NOT NULL,
 head_uid bigint NOT NULL CHECK(head_uid>=0), completed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(source_id,folder)
);
UPDATE hostinger_jobs SET due_at=now(),requested=requested+1 WHERE kind='receiving';

-- +goose Down
DROP TABLE hostinger_receiving_boundaries;
