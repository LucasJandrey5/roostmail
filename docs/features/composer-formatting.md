---
title: Composer Formatting
type: subject
status: implemented
tags: [features, mail, composition, editor]
---

# Composer Formatting

## Scope and interaction

Composition stage 4 integrates the Tiptap editor selected in [stage 1](../engineering/composer-validation.md) into the [composer window](composer-window.md). The authorized increment supports bold, italic, underline, explicit links, bulleted/numbered lists, paragraphs, line breaks and undo/redo. [Stage 5 attachments](composer-attachments.md) now adds uploads and durable membership; scheduling is excluded.

The editor loads on opening composition, using the existing pinned Tiptap 3.35.1 packages. It shares the proof's restricted extensions and neutral visual tokens; the independent library benchmark is not a runtime dependency. Formatting sits below the body. Toolbar controls expose their names and pressed/unavailable states, with one tab stop, arrow/Home/End navigation and Alt+F10 access from the body. Escape returns from the toolbar to the body; Escape in the body minimizes the window. The native link dialog preserves selection, validates the address, supports removal with an empty address, and returns focus to its initiating control. Its Escape/Apply never minimizes or submits the composer.

Only explicit HTTP, HTTPS and mailto links are supported. Credentials in HTTP URLs, control/space characters, relative URLs, scripts, data URLs and mailto header line breaks are refused. Pasted content passes through the restricted editor schema: unsupported structures/styles and external images are not retained; link presentation attributes and ordered-list style are normalized. The backend independently validates every saved document. The editor rejects changes beyond its text/JSON/node/depth bounds and explains how to reduce pasted content or nesting; existing content remains saved/editable. Empty message bodies receive local validation before Send.

The body is a labeled multiline contenteditable control rather than a textarea. Window focus restoration and modal Tab boundaries include it. Mobile keeps 16px body/input text and 44px formatting controls; the existing content scrolling, footer and visual-viewport behavior remain in place. English and Brazilian Portuguese catalogs cover feedback. Formatting shortcuts come from the selected editor; toolbar undo history is in memory, while document content is durable.

## Draft contract and compatibility

[Migration 23](../../backend/db/migrations/00023_draft_rich_body.sql) adds nullable `mail_drafts.body_document` JSONB. It does not rewrite existing drafts or outgoing intents. [OpenAPI 0.16.0](../../api/openapi.yaml) adds optional `body_document` to draft input/output:

```json
{"version":1,"doc":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello","marks":[{"type":"bold"}]}]}]}}
```

Omitted/null documents denote legacy plain text. Opening these drafts safely converts text into editor nodes in memory, preserving blank lines and hard breaks, without creating a save just because the editor mounted. The first body edit saves the versioned document. Once a draft contains rich content, an update that omits it returns conflict instead of silently removing formatting through an old client. Clearing the body through the current editor saves an empty paragraph document.

The body text and rich document update atomically in the browser session. `body` must equal the backend's plain rendering of the document: paragraphs are separated by two newlines; hard breaks by one; list items use `- ` or the ordered start/index and indent continuation lines by two spaces. Marks preserve visible text; link targets live in the HTML, not appended to the text alternative. The API rejects mismatched alternatives rather than trusting client text or HTML.

Private owner/inbox scope, grant checks, revision CAS, immutable mutation UUIDs, temporary per-tab recovery, conflict copies, sender copies, discard and submitted-state locking remain as defined in [drafts](mail-drafts.md). Rich content is included in all those operations. Discard erases both representations. Client recovery normalizes absent documents from older tab records; PostgreSQL remains authoritative. Retrying the same rich mutation compares canonical content, including formatting; changed formatting under the same mutation is a conflict.

## Backend rendering and send boundary

The [Go renderer](../../backend/internal/mail/rich_body.go) accepts only version 1 and a root `doc`; paragraphs contain text/hardBreak, lists contain listItem, and each listItem starts with a paragraph. Text/hardBreak support only bold/italic/underline/link marks, at most one of each. Ordered lists accept bounded positive starts; link attributes are restricted to the address and inert defaults. Unknown nodes, marks, fields, attributes and invalid placement are rejected. HTML text/attributes are escaped; output tags are only `p`, `br`, `strong`, `em`, `u`, `a`, `ul`, `ol`, `li`. No supplied HTML, CSS, script, image, embed or event handler is rendered.

Limits are 48 KiB UTF-8 plain text, 256 KiB input/canonical document, 256 KiB generated HTML, 2,048 nodes and depth 12 (root depth zero). Link addresses are at most 2,048 bytes; ordered starts range from 1 to 999,999. The database additionally bounds JSONB text at 512 KiB to allow PostgreSQL's whitespace representation; it does not replace application validation. Existing recipient/subject/quota/request-envelope limits remain unchanged. Backend validation errors retain the local recovery content and stop automatic retries until correction/manual retry.

Submitting a saved revision validates/renders its stored document, then atomically links the existing immutable outgoing intent to server-generated HTML and plain text. The internal HTML field cannot be populated by JSON on the legacy outgoing route. The Hostinger adapter already accepts optional HTML; no new endpoint, credential, provider draft or additional remote operation is needed. Legacy plain payloads still omit HTML. Existing authorization, worker fencing, acceptance/uncertainty rules and duplicate-submission protection apply equally to formatted mail. An uncertain attempt is never resent automatically.

## Code and verification

- [Editor](../../frontend/src/features/mail/composition/rich-text-editor.tsx), [extensions](../../frontend/src/features/mail/composition/editor-extensions.ts), [plain projection and bounds](../../frontend/src/features/mail/composition/rich-body.ts), [composer](../../frontend/src/features/mail/composer.tsx).
- [Draft service](../../backend/internal/mail/drafts.go), [renderer](../../backend/internal/mail/rich_body.go), [immutable queue](../../backend/internal/mail/outgoing.go), [API schema](../../api/mail-drafts.yaml).
- [Go rendering/storage tests](../../backend/internal/mail/rich_body_test.go), [browser scenarios](../../frontend/e2e/mail-rich-composer.spec.ts), [combined config](../../frontend/playwright.rich-composer.config.ts).

[Stage 4 verification](../engineering/testing.md#composition-stage-4-formatting) records checks and limits. Browser/API tests and disposable services use synthetic data; this increment sends no real mail. Stage 1's single authorized Hostinger acceptance/sent-copy experiment remains partial provider evidence. Recipient rendering, physical keyboards/touch devices, other browser engines and a full assistive-technology assessment remain unverified.
