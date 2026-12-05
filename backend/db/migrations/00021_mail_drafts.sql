-- +goose Up
CREATE TABLE mail_drafts (
 id uuid PRIMARY KEY,
 inbox_id uuid NOT NULL REFERENCES inboxes(id),
 owner_id uuid NOT NULL REFERENCES users(id),
 version bigint NOT NULL DEFAULT 1 CHECK(version>0),
 to_input text NOT NULL DEFAULT '' CHECK(octet_length(to_input)<=10000),
 cc_input text NOT NULL DEFAULT '' CHECK(octet_length(cc_input)<=10000),
 bcc_input text NOT NULL DEFAULT '' CHECK(octet_length(bcc_input)<=10000),
 subject text NOT NULL DEFAULT '' CHECK(octet_length(subject)<=998),
 body text NOT NULL DEFAULT '' CHECK(octet_length(body)<=49152),
 reply_message_id uuid REFERENCES mail_messages(id),
 state text NOT NULL DEFAULT 'active' CHECK(state IN ('active','submitted','discarded')),
 mutation_id uuid NOT NULL,
 outgoing_id uuid UNIQUE REFERENCES mail_outgoing(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK((state='submitted')=(outgoing_id IS NOT NULL))
);
CREATE INDEX mail_drafts_owner_inbox ON mail_drafts(owner_id,inbox_id,updated_at DESC,id DESC) WHERE state<>'discarded';

-- +goose Down
DROP TABLE mail_drafts;
