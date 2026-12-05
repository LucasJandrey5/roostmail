#!/bin/sh
set -eu
totp_run="roostmail-totp-$$"
totp_project="$totp_run-desktop"
export APP_PORT="${TOTP_TEST_PORT:-3102}"
totp_compose="deploy/compose.dev.yaml"
cleanup() { docker compose -p "$totp_project" -f "$totp_compose" down --volumes --remove-orphans; }
trap cleanup EXIT HUP INT TERM
# Each viewport owns its installation, policy, secrets, and rate-limit counters.
for totp_device in desktop mobile; do
  totp_project="$totp_run-$totp_device"
  docker compose -p "$totp_project" -f "$totp_compose" up -d --wait --wait-timeout 180
  TOTP_E2E=true TOTP_CAPTURE_DIR=../.impeccable/review/totp APP_URL="http://localhost:$APP_PORT" pnpm --dir frontend test:e2e totp.spec.ts --project "$totp_device" --workers 1 --output "../.cache/$totp_project-browser"
  cleanup
done
