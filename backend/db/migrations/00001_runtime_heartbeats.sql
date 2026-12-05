-- +goose Up
CREATE TABLE runtime_heartbeats (
    service text PRIMARY KEY,
    last_seen_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE runtime_heartbeats;
