---
title: Composition Stage 1 Validation
type: subject
status: implemented
tags: [engineering, mail, composition, verification]
---

# Composition Stage 1 Validation

This note records stage 1 as delivered. [Stage 2 private drafts](../features/mail-drafts.md) subsequently adds the production persistence/send-recovery boundary; statements below about absent production drafts describe the stage-1 snapshot. The validation route remains isolated and memory-only.

## Purpose and scope

The owner authorized stage 1 of the composition proposal on 2026-12-05: validate a minimal rich-text editor with the current React/Next.js stack, measure candidate bundles and check Hostinger's actual send contract. This increment provides an isolated proof and transport support, not the replacement Mail composer. Draft ownership, persistence, uploads, window management and their proposed limits remain later decisions/deliveries. Scheduling is excluded.

The existing authorized [plain-text composition](../features/mail-navigation.md#hostinger-mail-operations) remains unchanged. No draft schema, production compose control, new mail API, browser mail storage or automatic resend was introduced.

## Editor proof

[RichTextEditor](../../frontend/src/features/mail/composition/rich-text-editor.tsx) uses Tiptap 3.35.1 with only document, paragraph, text, bold, italic, underline, link, bullet/ordered lists, list item, history and hard break. Its [extension factory](../../frontend/src/features/mail/composition/editor-extensions.ts) also supplies the benchmark. It emits JSON, HTML and plain text. `immediatelyRender: false` avoids server hydration divergence, and a Client Component dynamically imports the editor only after opening it.

The toolbar supports arrow/Home/End navigation, pressed states, Alt+F10 entry and Escape back to the body. A labeled native link dialog validates explicit http/https/mailto URLs, supports removal with an empty value and restores focus. The schema drops unsupported pasted structure. This browser schema is not authorization or future server-side sanitization. Go must validate the eventual stored document and produce permitted outbound HTML before rich composition reaches the normal sending API.

The proof reuses neutral theme roles, DM Sans and Lucide, with 16px editing text, wrapping controls and 44px coarse-pointer targets. English and Brazilian Portuguese strings live in the normal catalogs. [The harness](../../frontend/src/features/mail/composition/editor-validation.tsx) keeps an explicit document snapshot only in memory; restoring remounts the editor from JSON. Reload intentionally clears this proof. That is not draft persistence.

The server [route](../../frontend/src/app/validation/composer/page.tsx) `/validation/composer` returns 404 unless the server process explicitly sets `COMPOSER_VALIDATION=1`. It has no navigation entry, no mail/account data, no API request and no send control. Use only synthetic content; it is a validation surface, not a private drafting workspace.

## Reproduction

Install the normal frontend dependencies using the pinned toolchain in [local development](local-development.md). Then, in separate terminals:

```sh
pnpm --dir frontend build
COMPOSER_VALIDATION=1 pnpm --dir frontend start --port 3136 --hostname 127.0.0.1
APP_URL=http://127.0.0.1:3136 pnpm --dir frontend test:composer
```

Open `http://localhost:3136/validation/composer`. Stop only this validation process afterward. No Compose recreation, database migration or reset is required. A normal frontend process does not enable the route.

The independent [benchmark package](../../frontend/benchmarks/composer/package.json) keeps Lexical, Quill and esbuild out of application dependencies. The frontend TypeScript config excludes this optional package, so a normal application check does not require its install. Its own lockfile pins measurement dependencies:

```sh
pnpm --dir frontend/benchmarks/composer install --ignore-workspace --frozen-lockfile
pnpm --dir frontend/benchmarks/composer exec node measure.mjs
python3 scripts/check-hostinger-compose-contract.py
```

The final command checks only the public OpenAPI schema, uses no credential and never sends mail. It fails on missing expected recipient/body/attachment fields, base64 contract or 204 acceptance. Output reports discovered draft/upload paths and declared attachment-array numeric bounds instead of inventing them.

## Bundle measurements

Measured with Node 24.22.1 and esbuild 0.28.2. Each React adapter includes editing, lists, links, history and JSON/HTML/plain-text export. React/ReactDOM are external equally; output is minified ES2022 ESM. The common product toolbar is excluded. Quill uses its core build, explicitly registered formats and core CSS. These are adapter measurements, not total route transfers or accessibility/behavioral equivalence tests of the three libraries.

| Candidate | Version | Minified JS + required CSS | gzip bytes | Brotli bytes |
| --- | --- | --- | --- | --- |
| Tiptap | 3.35.1 | 401,388 | 128,914 (125.9 KiB) | 110,314 |
| Lexical | 0.54.0 | 429,476 | 141,924 (138.6 KiB) | 118,572 |
| Quill | 2.0.3 | 165,484 | 48,036 (46.9 KiB) | 41,846 |

Quill is substantially smaller in this fixture. Tiptap remains the selected stage-1 proof because its official React/Next.js integration and command/schema model fit the proposed custom composer. This is a tradeoff, not a claim that Tiptap is the smallest option. No paid extensions or hosted editor service is used.

The actual production Next.js proof requested two additional JavaScript chunks only after opening: 400,334 uncompressed bytes, 128,400 gzip bytes (125.4 KiB), or 108,675 Brotli bytes. Those compressed sizes are recomputed from the response bodies; they are not measured network transfer timing. Route/framework code and initial styles are excluded. Desktop and mobile results agreed. Production toolbar styling is shared with the validation route; the normal Mail route does not import this editor.

## Hostinger contract and live experiment

The public OpenAPI 1.4.0 check passed on 2026-12-05. It confirms To/Cc/Bcc, text, HTML, base64 attachments and 204 acceptance, with no draft/upload paths or attachment-array numeric bounds in that document. [Transport types](../../backend/internal/integrations/hostinger/client.go) now represent HTML and attachments; Go JSON encodes binary attachment content as base64. Optional rich fields remain absent for existing plain sends. The normal outgoing API still accepts only its previous plain-text composition/reply fields.

The owner explicitly selected one existing sender and one controlled Gmail recipient for one synthetic email. A disposable operator probe used the saved encrypted connection entirely server-side, checked the exact mailbox against `/me`, and wrote/fsynced an exclusive local dispatch marker before its sole send call. Credentials never entered commands, logs, browser storage or the report. This tests the adapter directly; it does not establish integration of the future editor, draft permissions or uploads with the normal queue. Repeated observations were read-only checks of the uniquely tagged synthetic message, never another send.

Observed evidence:

- One send attempt received 204 acceptance. The first immediate sent-folder search returned no copy; a later bounded read-only search found exactly one uniquely tagged copy.
- The sent RFC822 copy retained all six HTML formats and the plain-text alternative, with both named attachments.
- The 68-byte PNG attachment retained its exact SHA-256. The UTF-8 `text/plain` attachment changed from 64 bytes with LF to 65 bytes with CRLF. Replacing CRLF with LF recovers the exact submitted bytes. Independent downloads through the official attachment API confirmed the same exact-PNG/normalized-text result, ruling out normalization by the local source parser. The initial strict hash assertion failed; this is not recorded as a full attachment-integrity pass.
- Cc/Bcc serialization is covered synthetically. They were not included in the real message because only one recipient was authorized. Gmail receipt, rendering and downloaded-file behavior require recipient-side confirmation; acceptance and the sent copy do not prove delivery.
- A later CRC inspection found that the inline 68-byte PNG used by the disposable live probe was invalid. The live hash therefore proves preservation of those binary bytes only, not that an image opens. A new [valid 1x1 PNG fixture](../../backend/internal/integrations/hostinger/testdata/composer-validation.png) replaces the ad hoc payload in the retained transport test; the test fully decodes it before sending through the synthetic transport. No second real email was sent. A future authorized experiment must use that validated fixture to check image opening.

The text-attachment normalization is a concrete follow-up before promising byte-for-byte sending of arbitrary text files. Test an appropriate binary-preserving content-type/encoding strategy in another explicitly authorized experiment; do not silently modify attachments or infer that every file type is preserved. Small fixtures do not validate provider size/count limits. The current 25 MiB local RFC822 ceiling, published provider limits and any proposed outgoing cap remain separate [integration concerns](../platform/hostinger-integration.md).

## Verification

- The Next.js production build, frontend lint, TypeScript/route generation and English/pt-BR catalog checks passed (720 messages per locale).
- The final [browser suite](../../frontend/e2e/composer-validation.spec.ts), through its [dedicated config](../../frontend/playwright.composer.config.ts), passed all eight desktop/mobile Chromium cases in 8.3 seconds against the production server. It covers lazy loading, no hydration/runtime errors, six formats, JSON restoration, undo/redo, keyboard/focus, invalid links, restricted paste, no API requests, Portuguese/dark 320px layout, touch sizes and the memory-only reload boundary. The initial six-case suite also passed before adding actual chunk measurement.
- A separate normal production process returned 404 for the validation route without the opt-in variable.
- The initial scoped ESLint check rejected a toolbar descriptor containing a ref-capturing callback; actions were moved into event handlers, and subsequent focused/full lint passed. An initial TypeScript run included the optional benchmark before it was installed; excluding that independent package fixed the normal application boundary.
- [Hostinger transport tests](../../backend/internal/integrations/hostinger/client_test.go) passed, including recipient/HTML/binary/empty-file serialization, unchanged plain payloads and all retained ambiguous-outcome no-retry cases. Scoped Go vet and the complete Go build also passed. Execution used the pinned Go container, no network, read-only source/modules, empty allowlisted environment and bounded scratch/resources. This focused run did not execute PostgreSQL/Redis-backed permission integration tests; their normal submission/worker implementation was not changed.
- The scoped interface detector returned no findings. Desktop/mobile dark Portuguese and light English captures were inspected in two bounded rounds. Local evidence is ignored under `.cache/composer-stage1/`; the exclusive operator dispatch state is ignored under `backend/.cache/composer-stage1-live/`. Neither location is a source dependency or credential store.

Other engines, physical devices and complete assistive-technology behavior remain unverified. [Stage 2](../features/mail-drafts.md) now adds private draft policy, persistence, concurrency and durable send recovery. [Stage 4](../features/composer-formatting.md) now implements production rich-document validation. The upload lifecycle remains stage 5; this proof alone is not a complete composer.

## Related notes and sources

- [Engineering index](index.md), [frontend](../architecture/frontend.md), [testing](testing.md#composition-stage-1-validation), [Hostinger](../platform/hostinger-integration.md), [private files](../platform/attachment-storage.md)
- [Tiptap Next.js](https://tiptap.dev/docs/editor/getting-started/install/nextjs), [accessibility](https://tiptap.dev/docs/guides/accessibility), [JSON/HTML persistence](https://tiptap.dev/docs/guides/output-json-html)
- [Lexical](https://lexical.dev/docs/intro), [Quill core installation](https://quilljs.com/docs/installation), [official Hostinger schema](https://api.mail.hostinger.com/openapi/openapi.json)

## Subsequent production integration

[Stage 4 formatting](../features/composer-formatting.md) now reuses the validated editor in the normal composer, with private document persistence and independent Go validation/rendering. The measurements and single authorized provider experiment above remain stage-1 evidence; they are not a fresh live delivery claim for stage 4.
