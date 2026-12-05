---
title: Internationalization
type: subject
status: implemented
tags:
  - architecture
  - frontend
  - localization
---

# Internationalization

## Purpose and accepted direction

The owner requested English as the default and Brazilian Portuguese support on 2026-12-02, then approved the implementation proposal. On 2026-12-05 the owner clarified that these are the initial translations and more languages should be possible as needed. The [accepted decision](../decisions/internationalization.md) records `next-intl`, unchanged URLs, and a browser preference. Go remains responsible for account and inbox authorization.

## Behavior

| Concern | Implemented behavior |
| --- | --- |
| Locales | Canonical `en` and `pt-BR`. Missing or unsupported preferences resolve to English. Browser language does not automatically select Portuguese. |
| Preference | Host-only `roostmail-locale` cookie, `Path=/`, `SameSite=Lax`, one-year lifetime, `Secure` when the browser's checked Action Origin uses HTTPS. |
| Scope | Per browser, available before login and retained after logout. No database column or migration. |
| Selector | Labeled native select with `English` and `Português (Brasil)` in account, workspace, and status headers. The signed-in workspace shows a language icon while preserving the native select, accessible label, and tooltip. Keyboard access, busy state, focus restoration, and localized save failure feedback are provided. |
| Switching | A validated Next.js Server Action saves the preference and updates the existing rendering tree. Inputs, selected views/inboxes, query parameters, feedback, and scrubbed invitation/recovery tokens survive. |
| Persistence failure | The client checks cookie acceptance. A failed Action keeps the existing language and shows recovery feedback. A declined cookie triggers a refresh after the Action transition completes, restoring the persisted/default language without discarding form state. |
| Routes | Existing application and API paths remain unchanged; no locale prefixes, redirects, or localized path names. |

The selector is disabled until hydration and while saving. Waiting for the Action transition before refreshing a declined cookie avoids replacing an in-flight client tree. Invitation/recovery credentials remain in component state after the fragment is removed; unrelated query parameters are retained.

## Authentication email notices

[New sign-in notices](../platform/sign-in-notifications.md) use embedded English/Brazilian Portuguese JSON catalogs in the Go notification package. The authentication handler validates the same browser cookie, defaulting to English, and preserves a pending sign-in's selected locale through MFA in session metadata. This is an event snapshot rather than an account language preference. Catalog parity, fallback, localized content, and safe advisory browser summaries have dedicated backend unit checks.

Mail groups the existing language selector and selected animated theme Slider inside its localized preferences gear, alongside layout and Open settings. The Slider reuses the appearance, light/dark theme and accessibility messages in both catalogs. Other screens retain their existing controls. Locale saving, cookie checks and failure feedback remain owned by the same language component.

## Frontend architecture

[package.json](../../frontend/package.json) pins `next-intl` 4.16.2 alongside Next.js 16.5.0 and React 19.3.1. [next.config.ts](../../frontend/next.config.ts) composes its plugin with the existing API rewrite and CSS tooling.

| Responsibility | Location |
| --- | --- |
| Supported locales and cookie name | [config.ts](../../frontend/src/i18n/config.ts) |
| Cookie validation and request configuration | [request.ts](../../frontend/src/i18n/request.ts) |
| Static catalog loading and English fallback | [messages.ts](../../frontend/src/i18n/messages.ts) |
| Preference Server Action | [actions.ts](../../frontend/src/i18n/actions.ts) |
| Typed translation keys/locales | [types.d.ts](../../frontend/src/i18n/types.d.ts) |
| English and Brazilian Portuguese catalogs | [en.json](../../frontend/messages/en.json), [pt-BR.json](../../frontend/messages/pt-BR.json) |
| Accessible language control | [language-switcher.tsx](../../frontend/src/components/language-switcher.tsx) |
| Structured error localization | [api-errors.ts](../../frontend/src/i18n/api-errors.ts) |
| HTML language, metadata, and client provider | [layout.tsx](../../frontend/src/app/layout.tsx) |
| Catalog verification | [check-translations.mjs](../../frontend/scripts/check-translations.mjs) |

Catalogs use English semantic keys grouped into `Common`, `Language`, `Metadata`, `Auth`, `Team`, `Audit`, `Account`, `Inboxes`, `Status`, `Errors`, `Validation`, `Pages`, `MFA`, and `Notifications`. Complete ICU messages handle interpolation, pluralization, formatted numeric limits, and the status page's inline link. Source keys and English copy remain stable across translations.

Request-scoped locale selection drives HTML `lang`, metadata, and `NextIntlClientProvider`. Only the effective selected catalog is sent to Client Components. The English catalog supplies TypeScript key types. Brazilian Portuguese is merged by key with English fallback; missing/empty overrides produce diagnostics containing only locale and key. Catalog parity, nonempty values, ICU syntax, and argument compatibility are checked independently of TypeScript.

Reading cookies makes application routes dynamically rendered under the current configuration. Private data continues to load from protected, uncached Go endpoints; the server-rendered locale does not embed account/inbox data or introduce shared private caching.

### Adding a language

English and Brazilian Portuguese are the currently registered locales. To add another, supply its catalog and update locale registration in `config.ts`, catalog loading/fallback in `messages.ts`, the native label in `language-switcher.tsx`, and the locale list in `check-translations.mjs`. The current loader and selector branch explicitly between the two existing locales, so a new JSON file alone does not enable another language. Add coverage for selection, persistence and formatting, and extend the Go sign-in-notice catalogs/validation if notices should use that locale.

## API errors and validation

The [OpenAPI contract](../../api/openapi.yaml) retains required `code`, `message`, and `fields`, adding optional `field_errors` with `code` and bounded integer `params`. This extends the declared Error schema rather than relying on undeclared properties. [Generated API types](../../frontend/src/lib/api/schema.d.ts) include the extension.

[Validation types](../../backend/internal/platform/validation/errors.go), [account handlers](../../backend/internal/auth/handler.go), and [inbox handlers](../../backend/internal/inboxes/handler.go)/[input validation](../../backend/internal/inboxes/types.go) return stable metadata while preserving safe English diagnostic strings for existing API consumers. Submitted values are not echoed in validation metadata. No backend translation catalog is introduced.

The [account client](../../frontend/src/lib/api/auth.ts) retains structured errors, validates numeric metadata, and gives transport, timeout, and malformed-response failures stable codes. The [health client](../../frontend/src/lib/api/health.ts) supplies status-specific error codes. UI adapters translate at render time, so existing errors and confirmations change with the selected language. Unknown codes and invalid parameters use localized safe fallbacks; arbitrary server messages are not displayed. Credential errors remain generic in both languages.

Account, team invitation, inbox, and TOTP forms disable browser-generated validation bubbles in favor of localized feedback. Go remains authoritative for validation. Required semantics remain on inputs, with persistent labels, format information where needed, and focused error summaries. TOTP code fields carry the enrollment format in their label without a repeated usage hint. TOTP forms check missing passwords/codes locally before sending a proof request; the inbox member picker handles an empty selection locally. This does not claim that native browser chrome follows the application language.

## Coverage and formatting

Existing setup/login, invitation acceptance, recovery/password change, workspace navigation, team/invitation management, audit, inbox configuration/access, themes, and status are translated, including accessibility text and metadata. [Not-found](../../frontend/src/app/not-found.tsx) and [page error](../../frontend/src/app/error.tsx) surfaces also use the current locale. The root layout's own catastrophic failure remains subject to Next.js's framework fallback.

Current account/audit and status timestamps are rendered on the client using the explicit application locale and the browser's time zone. Language does not select a geographic time zone. UTC API/storage timestamps remain unchanged. A future server-rendered timestamp must share an explicit zone with its client.

[Message-list dates](../features/mail-list-dates.md) use a separate account-owned regional format (`en-US` or `pt-BR`), independent of the language cookie. They choose time, day/month or full date from the browser's calendar and update at local midnight/year rollover. Reader and other timestamp surfaces retain language-based formatting. Only this regional preference is account-owned; the existing language preference remains per browser.

The existing monochrome tokens and approved brand artwork are preserved. Headers wrap their controls on narrow screens; mobile authenticated navigation uses two columns at 600px and below so longer translations fit. User-entered names, inbox names/addresses, email content, logs, API identifiers, documentation, and standalone HTML design prototypes are not translated. Email delivery/templates remain unimplemented; automatic language detection, additional locales, and cross-device preferences are separate future work.

## Verification

The 2026-12-05 wording review checked locale registration, catalog loading, selector labels and the translation checker against the files listed above. The README and decision now distinguish internationalization from the current set of translations. Checks passed for 66 relative links/assets across the three changed documents, whitespace, and preservation of README code blocks and link/asset targets. This was a documentation change; application tests were not rerun and no additional locale or browser behavior was tested.

Implementation verification is recorded on 2026-12-02. Production compilation established compatibility of the pinned library with the existing Next.js/Turbopack/CSS configuration. Focused browser checks passed for state/token preservation, language/focus changes, rejected-cookie recovery, unknown errors/invalid parameters, locale isolation, and dates in a browser time zone different from the UI language. Account integration checks passed against real PostgreSQL/Redis.

Final verification passed: `make check` (Go tests/vet, 272-message catalog checks, ESLint, TypeScript, Go build, and Next.js production build), `make test-integration`, `make test-browser-auth` (14 cases), `make test-inboxes` (PostgreSQL/HTTP checks and 12 browser cases), and `make test-i18n` (24 cases). All disposable installations and volumes were removed by their scripts.

Desktop/mobile screenshots were inspected in both languages/themes, with confirmation captures after the mobile navigation correction. Automated checks found no page overflow at the tested desktop/mobile sizes, including the 320px audit check, and no uncaught exceptions in the setup/status render matrix. The mechanical UI detector returned no findings. All 283 relative Markdown links across 18 affected documents resolved, and explicit whitespace/section checks plus `git diff --check` passed. See [testing](../engineering/testing.md) for commands, isolated installations, screenshot evidence, and remaining limits.

## Related notes

- [Architecture index](index.md)
- [Frontend structure](frontend.md)
- [HTTP API](http-api.md)
- [Authentication](../platform/authentication.md)
- [Inbox access](../features/inbox-access.md)
- [Testing](../engineering/testing.md)

## Draft composition

The `Drafts` catalogs cover private listing, autosave/conflict/recovery feedback, explicit discard and save/close controls in English and Brazilian Portuguese. Existing `Compose` send outcomes remain paired. Raw message content is user data and is not translated. See [private drafts](../features/mail-drafts.md) and [verification](../engineering/testing.md#composition-stage-2-drafts).

## Sources

- [next-intl App Router setup](https://next-intl.dev/docs/getting-started/app-router): request configuration, provider, and cookie-selected language without localized URLs.
- [next-intl request configuration](https://next-intl.dev/docs/usage/configuration): per-request messages and error handling.
- [next-intl TypeScript augmentation](https://next-intl.dev/docs/workflows/typescript): typed locales and keys.
- [next-intl translations](https://next-intl.dev/docs/usage/translations): namespaces, ICU interpolation, rich text, and plurals.
- Installed Next.js references: `frontend/node_modules/next/dist/docs/app/guides/internationalization.md` and `frontend/node_modules/next/dist/docs/app/api-reference/functions/cookies.md`.

## Provider extension

The connection foundation removes retired migration/Hostinger lookup/history namespaces and their unreachable error messages. `Connections` covers Hostinger token setup and retained notice-credential actions; `MailPipeline` covers the four independent states. Notice configuration, inbox access, auth/TOTP, reader/search and both catalog key sets remain paired. Credentials clear after success and failure and never enter browser storage. See [foundation verification](../engineering/testing.md#connection-foundation-verification).

## Mail navigation extension

The [mail navigation surface](../features/mail-navigation.md) adds the `Mail` namespace and safe mail error-code messages in both catalogs. Folder labels, independent pipeline states, pagination/recovery controls and conversation notices are localized; sender/subject/address data stays unchanged. Browser checks cover both themes/locales and switching language without losing inbox or unrelated query state.

## Message reader extension

The `Mail.readerContent` catalog covers body loading, missing/invalid/oversized content, isolated HTML rendering states, address details, attachment metadata, pagination, and read-error/conflict recovery. Message dates use the selected locale; changing language preserves the current conversation. Email content remains in its original language. Reader verification is recorded in [testing](../engineering/testing.md#mail-reader-verification).

## Compact mail navigation

The Mail reference adaptation adds localized drawer names, open/close controls, and loaded-conversation counts. Account names and addresses remain accessible on the icon rail. The shared language selector accepts an optional compact presentation used only by Mail; locale persistence and account/admin controls retain their existing behavior.

The formatted Mail reader no longer exposes a display-mode toggle or blocked-image notice. Their three catalog keys were removed together from English and Brazilian Portuguese; safe rendering errors, frame titles, and loading states remain localized. Email author content is not translated.

## Hostinger mail extension

`Hostinger` supplies discovery conflicts, real scan counts, receiving mode/interval/freshness, callback fallback and unverified sending copy. `Compose` supplies plain-text composition/reply fields, private BCC, request-recovery and accepted/uncertain outcome messages. Both catalogs and safe errors remain paired; provider bodies are never used as interface error copy. [Verification](../engineering/testing.md#hostinger-integration-verification) covers catalog parity/ICU and Portuguese dark composition at 320px.


## Composer window controls

The `ComposerWindow` catalogs add native dialog names, minimize/expand/restore, sender selection/copy confirmation, reply sender constraints and minimized access-loss feedback in English and Brazilian Portuguese. Cc/Bcc reveal buttons retain the existing `Compose` labels. [Stage 3](../features/composer-window.md) preserves message content as user data and keeps window presentation in memory.

[Composition stage 4](../features/composer-formatting.md) reuses `ComposeEditor` in production and adds localized body-required/editor-limit feedback. The rich body has the existing `Compose.body` accessible name; link dialogs and toolbar labels use the two catalogs. Sender-authored content is never translated.
