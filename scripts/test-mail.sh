#!/bin/sh
set -eu
# All data lives in disposable schemas and isolated authentication key prefixes.
# Provider traffic is synthetic; this command never contacts a real account.
docker compose -f deploy/compose.dev.yaml run --rm --no-deps \
  -e 'MAIL_TEST_DATABASE_URL=postgres://roostmail:local_development_only@postgres:5432/roostmail?sslmode=disable' \
  -e MAIL_TEST_REDIS_URL=redis://redis:6379/0 \
  api go test -count=1 ./internal/mail ./internal/mailavatars ./internal/integrations/resend
