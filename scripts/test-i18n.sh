#!/bin/sh
set -eu

# Each run owns its synthetic accounts and volumes. Development data is untouched.
i18n_test_project="roostmail-i18n-$$"
export APP_PORT="${I18N_TEST_PORT:-3131}"
cleanup() {
  docker compose -p "$i18n_test_project" -f deploy/compose.dev.yaml down --volumes --remove-orphans
}
trap cleanup EXIT HUP INT TERM
docker compose -p "$i18n_test_project" -f deploy/compose.dev.yaml up -d --wait --wait-timeout 180
I18N_E2E=1 I18N_CAPTURE_DIR=../.impeccable/review/i18n APP_URL="http://localhost:$APP_PORT" \
  pnpm --dir frontend test:e2e i18n.spec.ts i18n-accounts.spec.ts --output "../.cache/$i18n_test_project-browser"
