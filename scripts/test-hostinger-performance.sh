#!/bin/sh
set -eu
# Opt-in timing experiments use disposable PostgreSQL schemas, unique synthetic
# token budget keys in Redis DB 15 and a latency-injected HTTP transport.
# They never use saved provider credentials or contact Hostinger.
docker compose -f deploy/compose.dev.yaml run --rm --no-deps \
  -e HOSTINGER_PERFORMANCE_TESTS=1 \
  -e 'PROVIDER_TEST_DATABASE_URL=postgres://roostmail:local_development_only@postgres:5432/roostmail?sslmode=disable' \
  -e PROVIDER_TEST_REDIS_URL=redis://redis:6379/15 \
  api go test -count=1 -v -timeout 150s ./internal/providers -run '^TestHostingerPerformance'
