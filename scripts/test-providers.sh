#!/bin/sh
set -eu
# Integration fixtures use disposable schemas/key prefixes in the running local
# services. Browser cases intercept application APIs and never use real keys.
docker compose -f deploy/compose.dev.yaml run --rm --no-deps \
  -e 'PROVIDER_TEST_DATABASE_URL=postgres://roostmail:local_development_only@postgres:5432/roostmail?sslmode=disable' \
  -e PROVIDER_TEST_REDIS_URL=redis://redis:6379/0 \
  api go test -count=1 ./internal/providers ./internal/integrations/resend ./internal/integrations/hostinger
pnpm --dir frontend exec playwright test e2e/providers.spec.ts e2e/hostinger.spec.ts e2e/connections-layout.spec.ts --output ../.cache/providers-browser
