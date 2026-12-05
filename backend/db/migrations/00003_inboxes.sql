-- +goose Up
CREATE TABLE inboxes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE inbox_addresses (
    inbox_id uuid PRIMARY KEY REFERENCES inboxes(id),
    address text NOT NULL UNIQUE CHECK (address = lower(address) AND octet_length(address) <= 254)
);

CREATE TABLE inbox_memberships (
    inbox_id uuid NOT NULL REFERENCES inboxes(id),
    user_id uuid NOT NULL REFERENCES users(id),
    can_send boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (inbox_id, user_id)
);
CREATE INDEX inbox_memberships_user_idx ON inbox_memberships(user_id, inbox_id);

CREATE TABLE inbox_access_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    inbox_id uuid NOT NULL REFERENCES inboxes(id),
    user_id uuid NOT NULL REFERENCES users(id),
    actor_id uuid NOT NULL REFERENCES users(id),
    occurred_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    previous_level text CHECK (previous_level IN ('read', 'read_send')),
    new_level text CHECK (new_level IN ('read', 'read_send')),
    CHECK (previous_level IS DISTINCT FROM new_level)
);
CREATE INDEX inbox_access_events_inbox_idx ON inbox_access_events(inbox_id, id DESC);

-- +goose Down
DROP TABLE inbox_access_events;
DROP TABLE inbox_memberships;
DROP TABLE inbox_addresses;
DROP TABLE inboxes;
