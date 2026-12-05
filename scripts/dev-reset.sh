#!/bin/sh
set -eu
# Deliberately fixed to this repository's development project and database.
# This is destructive: all local accounts, sessions, settings and mail are lost.
cd "$(dirname "$0")/.."
compose() { docker compose --project-name roostmail -f deploy/compose.dev.yaml "$@"; }
compose stop api worker frontend
compose up -d --wait postgres redis
compose exec -T postgres dropdb --username=roostmail --force --if-exists roostmail
compose exec -T postgres createdb --username=roostmail --owner=roostmail roostmail
# Only this application's namespace; encryption key and other volumes stay intact.
compose exec -T redis sh -c 'redis-cli --scan --pattern "roostmail:*" | while IFS= read -r key; do redis-cli UNLINK "$key" >/dev/null; done'
compose run --rm --no-deps migrate
# A second pass verifies that the migration baseline is reproducible/idempotent.
compose run --rm --no-deps migrate
compose up -d --wait --wait-timeout 180
printf '\nDevelopment database recreated. Open http://localhost:%s to create the first administrator.\n' "${APP_PORT:-3100}"
