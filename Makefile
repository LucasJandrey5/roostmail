COMPOSE = docker compose -f deploy/compose.dev.yaml

.PHONY: dev stop logs migrate test test-integration test-browser test-browser-auth lint build check restart-backend

dev:
	@mkdir -p .cache/go-build .cache/go-mod
	$(COMPOSE) up -d --wait --wait-timeout 180
	@printf '\nRoostMail: http://localhost:3100 (or your APP_PORT)\n'

stop:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f --tail=50

migrate:
	$(COMPOSE) run --rm migrate

test:
	@mkdir -p .cache/go-build .cache/go-mod
	$(COMPOSE) run --rm --no-deps api go test ./...

test-browser:
	pnpm --dir frontend test:e2e

.PHONY: test-inboxes test-i18n test-totp
test-totp:
	sh scripts/test-totp.sh

test-i18n:
	sh scripts/test-i18n.sh

test-inboxes:
	sh scripts/test-inboxes.sh

test-browser-auth:
	sh scripts/test-auth-browser.sh

test-integration:
	$(COMPOSE) run --rm --no-deps -e AUTH_TEST_DATABASE_URL=postgres://roostmail:local_development_only@postgres:5432/roostmail?sslmode=disable -e AUTH_TEST_REDIS_URL=redis://redis:6379/0 api go test -count=1 ./internal/auth

lint:
	pnpm --dir frontend check:translations
	$(COMPOSE) run --rm --no-deps api go vet ./...
	pnpm --dir frontend lint
	pnpm --dir frontend typecheck

build:
	$(COMPOSE) run --rm --no-deps api go build ./...
	pnpm --dir frontend build

check: test lint build

restart-backend:
	$(COMPOSE) restart api worker

.PHONY: test-providers
test-providers:
	sh scripts/test-providers.sh

.PHONY: test-mail
test-mail:
	sh scripts/test-mail.sh

.PHONY: test-notifications
test-notifications:
	sh scripts/test-notifications.sh

.PHONY: test-mail-search test-mail-search-workload
test-mail-search:
	$(COMPOSE) run --rm --no-deps -e 'MAIL_TEST_DATABASE_URL=postgres://roostmail:local_development_only@postgres:5432/roostmail?sslmode=disable' api go test -count=1 ./internal/mail -run 'Test(Search|PostgresSearch)'

test-mail-search-workload:
	$(COMPOSE) run --rm --no-deps -e 'MAIL_TEST_DATABASE_URL=postgres://roostmail:local_development_only@postgres:5432/roostmail?sslmode=disable' -e MAIL_SEARCH_WORKLOAD=100000 api go test -count=1 -v -timeout 5m ./internal/mail -run TestPostgresSearchWorkload

.PHONY: dev-reset
dev-reset:
	sh scripts/dev-reset.sh

.PHONY: test-hostinger
test-hostinger: test-providers

.PHONY: test-hostinger-performance
test-hostinger-performance:
	sh scripts/test-hostinger-performance.sh
