-- +goose Up
CREATE TABLE inbox_navigation_preferences (
 user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 inbox_id uuid NOT NULL REFERENCES inboxes(id) ON DELETE CASCADE,
 position integer NOT NULL CHECK (position >= 0),
 color text NOT NULL CHECK (color IN ('neutral','blue','violet','green','amber','rose','teal','orange','slate')),
 PRIMARY KEY (user_id, inbox_id)
);
CREATE INDEX inbox_navigation_order ON inbox_navigation_preferences(user_id, position, inbox_id);

-- +goose Down
DROP TABLE inbox_navigation_preferences;
