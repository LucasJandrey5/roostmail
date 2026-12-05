#!/bin/sh
set -eu

# Every invocation owns its own Compose project and data volumes. The running
# development installation is never initialized, reset, or deleted by this suite.
auth_test_project="roostmail-auth-$$"
export APP_PORT="${AUTH_TEST_PORT:-3101}"
auth_test_compose="deploy/compose.dev.yaml"
cleanup() {
  docker compose -p "$auth_test_project" -f "$auth_test_compose" down --volumes --remove-orphans
}
trap cleanup EXIT HUP INT TERM
docker compose -p "$auth_test_project" -f "$auth_test_compose" up -d --wait --wait-timeout 180
AUTH_BROWSER_TESTS=true AUTH_CAPTURE_DIR=../.impeccable/review/auth APP_URL="http://localhost:$APP_PORT" pnpm --dir frontend test:e2e auth.spec.ts setup.spec.ts --output "../.cache/$auth_test_project-browser"
