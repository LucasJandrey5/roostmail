---
title: Product Name — RoostMail
type: decision
status: accepted
tags:
  - decisions
  - product
  - naming
---

# Product Name — RoostMail

## Decision

The product owner selected **RoostMail** on 2026-12-02, replacing the working name Team Inbox. Use this capitalization in new product documentation and brand copy.

The name is accepted. The explanatory wording and supporting line below are recommendations developed for the requested naming analysis; the [perched-bird logo](product-logo.md) was subsequently accepted, while the tagline remains proposed.

## Meaning

Cambridge defines *roost* as a place where birds rest or sleep, such as a branch. Its pronunciation is `/ruːst/`. *Mail* identifies the product's email focus.

The product interpretation is a shared place where a team's email can land and people return to continue conversations. This is a brand metaphor built on the dictionary meaning.

## Why it fits the product

- **A common destination:** several inboxes belong in one workspace, matching the product's centralization goal.
- **A place for the team:** the image suggests a shared base for working together on correspondence.
- **An installation the team controls:** the metaphor fits the accepted single-team, self-hosted model. Inbox permissions still determine who can access each conversation.
- **A recognizable email name:** the compound has nine letters and two short English words. The capital M makes the two parts visible and gives context to the less familiar word *roost*.

The name's form supports a memorable identity, but recall and pronunciation have not been tested with users. Audiences unfamiliar with *roost* may need a short explanation. Brand copy should connect the resting-place image to organizing and continuing active conversations.

## Suggested explanation

> RoostMail takes its name from a roost: a place where birds gather to rest. It brings a team's email into a shared workspace, giving conversations a familiar place to land and a team a place to work together.

A possible supporting line is **“A home for your team's email.”** This remains proposed copy.

## Implementation status and locations

The name decision is recorded in the [product scope](../product/scope.md), [documentation home](../index.md), [README](../../README.md), and [product context](../../PRODUCT.md). The [visual identity reference](../product/visual-identity.md) records the chosen name and subsequently accepted logo.

At the product owner's request, RoostMail is now applied across the project:

- Interface: [setup wordmark](../../frontend/src/features/setup/setup-workspace.tsx), [authentication forms](../../frontend/src/features/auth/auth-forms.tsx), [signed-in workspace](../../frontend/src/features/auth/workspace.tsx), and [page metadata](../../frontend/src/app/layout.tsx).
- Contract and packages: [OpenAPI title and description](../../api/openapi.yaml), [Go module](../../backend/go.mod) and its imports (`roostmail/backend`), and [frontend package](../../frontend/package.json) (`roostmail-frontend`). The API types were regenerated from the renamed contract.
- Development infrastructure: [Compose](../../deploy/compose.dev.yaml) project `roostmail`, database/user `roostmail`, API/worker binary names, and [Make targets](../../Makefile). The [auth](../../scripts/test-auth-browser.sh) and [inbox](../../scripts/test-inboxes.sh) test installations use the new project and database names.
- Transient state: the [auth handler](../../backend/internal/auth/handler.go) uses Redis prefix `roostmail:auth:`. [Theme initialization](../../frontend/src/lib/theme.ts) uses `roostmail-theme`, adopts the previous key once, and prioritizes a saved new-name preference. The [standalone prototype](../../design/visual-identity.html) similarly adopts its previous preference into `roostmail-visual-theme`.
- References: root and standalone design notes/sidecars, prototype wordmark and accessible label, fictional attachment text, README files, and the bundled [token-efficiency skill](../../.agents/skills/token-efficiency/SKILL.md).

The earlier name remains only as decision history and in browser preference compatibility reads/removal. Existing source checkout paths and generic inbox feature names remain valid; inboxes are a product concept. The subsequent [logo decision](product-logo.md) records the accepted mark; a tagline remains open.

The current development installation uses the new Compose identity. A saved database was restored into a temporary verification database and compared with the running installation: all ten application tables and applied migration versions matched. Runtime heartbeats were excluded. The prior installation had no users or inboxes; its original data volumes were retained. See [local development](../engineering/local-development.md) for the storage transition.

## Naming analysis verification

On 2026-12-02, the Cambridge search result was checked for meaning and pronunciation, and the product notes and application locations above were inspected. Direct dictionary page retrieval was unavailable. Relative links and whitespace were checked for the documentation changes. Application tests were not run because only documentation changed. Audience testing, domain availability, and trademark clearance were outside this analysis.

## Name application verification

The subsequent project-wide application on 2026-12-02 passed:

- `make check`: Go tests/vet/build, frontend ESLint/TypeScript, and the Next.js production build.
- `make test-integration`: authentication checks against PostgreSQL and Redis with the renamed development configuration.
- `make test-browser-auth`: all 14 desktop/mobile authentication and status/theme cases.
- `make test-inboxes`: real PostgreSQL/HTTP inbox authorization checks and all 12 desktop/mobile inbox and status/theme cases. Both disposable test installations and their volumes were removed by their scripts.
- OpenAPI type generation, Compose configuration validation, shell syntax checks for both test scripts, and the bundled skill validator.
- Chromium checks of setup/login, status, and the standalone prototype at 1440px and 390px in light/dark themes. The title and wordmark use RoostMail, with no horizontal page overflow or application JavaScript errors. Authenticated desktop/mobile workspace captures were also reviewed.
- Browser checks of preference adoption, new-name preference priority, and old-key removal in both the application and prototype.

The mechanical detector returned no findings in the renamed application files. It returned six style findings in the standalone prototype: small labels, design-view padding, shadow treatment, and type hierarchy. Their declarations were already present before the naming change; naming work did not change those styles. They remain outside this rename's scope. Other browser engines and assistive technology were not independently checked.

Source diffs, affected Markdown links, JSON metadata, remaining old-name references, and whitespace were checked. The earlier name is limited to decision history and preference compatibility. The local stack runs with the RoostMail Compose identity and healthy services.

## Related notes

- [Single-team installations](single-team-installations.md)
- [Inbox permissions](inbox-permissions.md)
- [Open questions](open-questions.md)

## Sources

- Product owner's explicit selection of RoostMail in this task.
- [Cambridge Dictionary: roost](https://dictionary.cambridge.org/us/dictionary/english/roost), for the word's meaning and pronunciation. The product associations and suggested copy are this analysis's interpretation.
