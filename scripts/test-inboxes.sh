#!/bin/sh
set -eu

# The test suite owns this disposable installation, including accounts and mail
# configuration. It never initializes or resets the development installation.
inbox_test_project="roostmail-inboxes-$$"
export APP_PORT="${INBOX_TEST_PORT:-3127}"
cleanup() {
  docker compose -p "$inbox_test_project" -f deploy/compose.dev.yaml down --volumes --remove-orphans
}
trap cleanup EXIT HUP INT TERM
docker compose -p "$inbox_test_project" -f deploy/compose.dev.yaml up -d --wait --wait-timeout 180
docker compose -p "$inbox_test_project" -f deploy/compose.dev.yaml run --rm --no-deps \
  -e 'INBOX_TEST_DATABASE_URL=postgres://roostmail:local_development_only@postgres:5432/roostmail?sslmode=disable' \
  -e INBOX_TEST_REDIS_URL=redis://redis:6379/0 \
  api go test -count=1 ./internal/inboxes
# Synthetic saved credentials are never checked against a real provider.
export INBOX_E2E_CONNECTION_ID=10000000-0000-4000-8000-000000000027
docker compose -p "$inbox_test_project" -f deploy/compose.dev.yaml exec -T postgres \
  psql -U roostmail -d roostmail -v ON_ERROR_STOP=1 -c \
  "INSERT INTO provider_connections(id,provider,name,credential,fingerprint) VALUES('$INBOX_E2E_CONNECTION_ID','resend','Inbox test connection','synthetic-not-a-provider-key','synthetic-inbox-test');"
INBOX_E2E=1 APP_URL="http://localhost:$APP_PORT" pnpm --dir frontend exec playwright test e2e/inboxes.spec.ts e2e/setup.spec.ts --output "../.cache/$inbox_test_project-browser"
