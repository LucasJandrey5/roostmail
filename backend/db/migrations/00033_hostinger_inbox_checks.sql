-- +goose Up
ALTER TABLE hostinger_connections
 ADD COLUMN cooldown_generation bigint,
 ADD COLUMN cooldown_until timestamptz,
 ADD COLUMN throttle_count integer NOT NULL DEFAULT 0,
 ADD COLUMN priority_checks boolean NOT NULL DEFAULT true,
 ADD COLUMN manual_checks boolean NOT NULL DEFAULT true;

-- A fast check never replaces a durable full scan or its scheduled poll.
ALTER TABLE hostinger_jobs
 ADD COLUMN check_scope uuid NOT NULL DEFAULT gen_random_uuid(),
 ADD COLUMN check_cursor jsonb,
 ADD COLUMN check_done bigint NOT NULL DEFAULT 0,
 ADD COLUMN check_started bigint NOT NULL DEFAULT 0,
 ADD COLUMN checked_at timestamptz,
 ADD COLUMN hinted_at timestamptz,
 ADD COLUMN poll_at timestamptz,
 ADD COLUMN yield_poll boolean NOT NULL DEFAULT false,
 ADD COLUMN manual_at timestamptz,
 ADD COLUMN inbox_path text;
UPDATE hostinger_jobs SET check_done=requested,check_started=requested WHERE kind='receiving';

CREATE TABLE mail_refresh_limits (
 user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 requested_at timestamptz NOT NULL DEFAULT now()
);

-- +goose StatementBegin
CREATE FUNCTION hostinger_hint() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (NEW.generation,NEW.source_generation) IS DISTINCT FROM (OLD.generation,OLD.source_generation) THEN
   NEW.check_scope=gen_random_uuid();
   NEW.check_cursor=NULL;
   NEW.check_started=NEW.requested;
   NEW.check_done=NEW.requested;
   NEW.checked_at=NULL;
   NEW.hinted_at=NULL;
   NEW.manual_at=NULL;
   NEW.poll_at=NULL;
   NEW.yield_poll=false;
   NEW.inbox_path=NULL;
   NEW.attempts=0;
   NEW.error_code='';
 ELSIF NEW.requested>OLD.requested THEN
   NEW.hinted_at=COALESCE(OLD.hinted_at,now());
   NEW.poll_at=COALESCE(NEW.poll_at,OLD.due_at);
   NEW.due_at=LEAST(NEW.due_at,now());
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER hostinger_hint BEFORE UPDATE OF requested,generation,source_generation ON hostinger_jobs
 FOR EACH ROW WHEN (NEW.kind='receiving') EXECUTE FUNCTION hostinger_hint();

-- +goose Down
DROP TRIGGER hostinger_hint ON hostinger_jobs;
DROP FUNCTION hostinger_hint();
DROP TABLE mail_refresh_limits;
ALTER TABLE hostinger_jobs DROP COLUMN check_scope, DROP COLUMN check_cursor, DROP COLUMN check_done, DROP COLUMN check_started,
 DROP COLUMN checked_at, DROP COLUMN hinted_at, DROP COLUMN poll_at, DROP COLUMN yield_poll, DROP COLUMN manual_at, DROP COLUMN inbox_path;
ALTER TABLE hostinger_connections DROP COLUMN cooldown_generation, DROP COLUMN cooldown_until,
 DROP COLUMN throttle_count, DROP COLUMN priority_checks, DROP COLUMN manual_checks;
