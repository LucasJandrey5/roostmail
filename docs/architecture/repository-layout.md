---
title: Repository Layout
type: subject
status: implemented
tags:
  - architecture
---

# Repository Layout

## Purpose

Keep the Go backend, Next.js frontend, API contract, local infrastructure, and atomic documentation in one repository. Create feature packages when they contain real implementation.

## Current structure

```text
.
├── AGENTS.md, CLAUDE.md, GEMINI.md
├── README.md, CONTRIBUTING.md, PRODUCT.md
├── LICENSE                          # Apache License 2.0
├── VERSION, CHANGELOG.md             # Versioned application releases
├── .github/                         # Issue and pull request templates
├── Makefile
├── .env.example
├── docs/                            # Documentation vault
├── api/{openapi,inboxes,providers,mail}.yaml # Root contract and feature fragments
├── backend/
│   ├── cmd/{api,worker,migrate,recover-account,reset-totp,rotate-provider-key}/     # Process entry points
│   ├── internal/
│   │   ├── app/                     # API, search/notice worker, heartbeat wiring
│   │   ├── auth/                    # Accounts, sessions, invitations, audit
│   │   ├── inboxes/                 # Inbox configuration, memberships, and policy
│   │   ├── mail/                    # Local history, reading, neutral ingestion, search
│   │   ├── providers/               # Common credentials, mailbox mapping, notice sender
│   │   ├── integrations/resend/      # Bounded notification/domain-check HTTP adapter
│   │   └── platform/
│   │       ├── config/
│   │       ├── connections/
│   │       ├── health/
│   │       ├── secretbox/            # Purpose-bound server secret encryption
│   │       └── validation/           # Stable field errors and legacy diagnostics
│   ├── db/
│   │   ├── migrations.go            # Embedded SQL files
│   │   └── migrations/             # Goose migrations
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── src/
│   │   ├── app/                     # Page, layout, styles, and icon
│   │   ├── components/              # Shared brand and language controls
│   │   ├── i18n/                    # Locale, catalogs, preference, and feedback
│   │   ├── features/{setup,auth,inboxes,providers,mail}/ # Application feature flows
│   │   └── lib/api/                 # Client and generated API types
│   ├── messages/{en,pt-BR}.json     # Localized interface catalogs
│   ├── scripts/                     # Catalog verification
│   ├── e2e/                         # Browser journeys and readiness wait
│   ├── playwright.config.ts
│   ├── next.config.ts
│   ├── package.json
│   └── pnpm-lock.yaml
├── scripts/                        # Disposable browser test installations
└── deploy/                         # Development/production Compose, optional ingress, backup units
```

## Boundaries

One Go module lives in `backend/`; one JavaScript package lives in `frontend/`. The API contract connects their types. The worker shares the backend module and migrations. Platform support handles infrastructure, while future features will own their business rules.

Application dependencies and generated build state are ignored. Personal Obsidian workspace state is ignored independently from Markdown notes. [Production images and operator commands](../engineering/production-deployment.md) use `backend/Dockerfile`, `frontend/Dockerfile`, their scoped `.dockerignore` files and `scripts/production.sh`; they do not mount source or development dependencies. Docker frontend volumes keep container output separate from host builds.

## Provider boundaries and future extensions

[Connection foundation](provider-connections.md) owns common encrypted connections and local mailbox identity. The remaining `integrations/resend` adapter serves sign-in notices only; the old native/migration adapters were removed. Local mail/query/search and canonical ingestion inputs live under `internal/mail`. `integrations/hostinger` now owns Mail API transport; provider-owned `hostinger_*.go` files own durable discovery/callback/history/receiving/dispatch, while `mail/outgoing.go` owns intents and authority. [Hostinger](../platform/hostinger-integration.md) records exact implemented paths and pending live validation.

[api/providers.yaml](../../api/providers.yaml) defines neutral `/admin/connections` routes and the notice catalog; [api/mail.yaml](../../api/mail.yaml) defines local reading/status; [api/mail-search.yaml](../../api/mail-search.yaml) defines search. Dead migration/lookup/import contract fragments were removed. [dev-reset.sh](../../scripts/dev-reset.sh) recreates the disposable development baseline.

## Implementation and verification

The tree above describes actual files. [Local development](../engineering/local-development.md) documents commands that run them, and [testing](../engineering/testing.md) records checks.

## Sources

The layout follows [Go module organization](https://go.dev/doc/modules/layout) and [Next.js project structure](https://nextjs.org/docs/app/getting-started/project-structure), with project-specific feature boundaries.
