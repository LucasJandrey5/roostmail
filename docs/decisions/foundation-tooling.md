---
title: Foundation Tooling
type: decision
status: accepted
tags:
  - decisions
---

# Foundation Tooling

## Decision

Use the modular application recommendation for the initial runnable scaffold. The project owner requested starting the application after reviewing the structure and confirmed a setup/status screen built directly in code.

| Responsibility | Initial implementation |
| --- | --- |
| Go runtime | 1.27.4 development image, pinned by digest; module targets Go 1.27. |
| HTTP and logging | Standard `net/http` and `slog`. |
| PostgreSQL access | `pgx/v5` 5.13.0. |
| SQL migrations | Goose 3.30.2 with embedded SQL files. |
| Redis client | `go-redis/v9` 9.24.1. |
| Local database and Redis | PostgreSQL 18.7 and Redis 8.12.0 images, pinned by digest. |
| Frontend runtime | Node 24.22.1 and pnpm 10.13.1. |
| Frontend | Next.js 16.5.0, React 19.3.1, TypeScript, and Tailwind CSS. |
| Internationalization | `next-intl` 4.16.2 with English/Brazilian Portuguese catalogs; `@formatjs/icu-messageformat-parser` 3.5.23 verifies ICU messages. See [the accepted approach](internationalization.md). |
| API types | OpenAPI with `openapi-typescript` generation. |
| Frontend verification | ESLint, TypeScript, production build, and Playwright. |

## Consequences

The core stack runs through Docker Compose with one browser origin and isolated data volumes. Host Go is optional. Host Node/pnpm are needed for the documented host-side frontend verification commands. Dependency versions are recorded in lockfiles, Go manifests, and image digests.

The Next.js scaffold currently emits peer-range warnings for older lint plugins with ESLint 10. The selected installed configuration runs successfully; these warnings remain an upstream compatibility metadata limitation to revisit on tooling updates.

## Deferred choices

`sqlc` is deferred until feature queries exist. shadcn/ui and TanStack Query are deferred until product interactions need them. No durable job library, login method, Resend SDK, credential UI, or production hosting configuration has been selected by this scaffold.

Redis's current distribution offers an AGPLv3 option alongside other license options; see the [official licensing overview](https://redis.io/legal/licenses/). RoostMail uses [Apache 2.0](open-source-license.md); third-party components retain their own licenses.

## Implementation locations

[Go manifest](../../backend/go.mod), [frontend manifest](../../frontend/package.json), [frontend lockfile](../../frontend/pnpm-lock.yaml), and [development services](../../deploy/compose.dev.yaml).
