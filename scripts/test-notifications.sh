#!/bin/sh
set -eu
# All credentials/provider responses are synthetic. Each database case owns a
# disposable schema; browser requests are intercepted and never send mail.
docker compose -f deploy/compose.dev.yaml run --rm --no-deps \
  -e 'AUTH_TEST_DATABASE_URL=postgres://roostmail:local_development_only@postgres:5432/roostmail?sslmode=disable' \
  -e AUTH_TEST_REDIS_URL=redis://redis:6379/0 \
  -e 'PROVIDER_TEST_DATABASE_URL=postgres://roostmail:local_development_only@postgres:5432/roostmail?sslmode=disable' \
  -e PROVIDER_TEST_REDIS_URL=redis://redis:6379/0 \
  api go test -count=1 ./internal/auth ./internal/providers ./internal/notifications ./internal/integrations/resend
pnpm --dir frontend exec playwright test e2e/notification-sender.spec.ts --output ../.cache/notification-sender-browser
