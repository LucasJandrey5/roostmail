---
title: Email Search
type: subject
status: implemented
tags: [features, email, search]
---

# Email Search

## Scope and accepted direction

The owner approved the [PostgreSQL-first design](../decisions/email-search-scope.md) and implementation on 2026-12-03. Search is implemented in the selected authorized inbox, including imported and native messages. PostgreSQL supplies the initial functionality; Meilisearch remains a future optional integration. The expected workload is up to 100,000 emails per installation, not a verified capacity guarantee or quota. Broader authorized-inbox scope remains future work.

## Implemented behavior

- Search subjects, participant names/addresses, available body text, and attachment filenames across all stored messages, then show one representative match per conversation. An older match retains its own subject, sender, date, and excerpt instead of the latest reply's summary.
- Ignore case and accents in natural-language text. A scoped trigram vocabulary proposes spelling candidates; bounded edit verification accepts adjacent-letter swaps. Exact matches precede prefixes and corrected matches. The final unquoted natural-language word supports prefixes from three characters.
- Up to 256 Unicode query characters and eight parsed words. Words of 1–3 characters receive no automatic correction; lengths 4–8 allow one edit, and longer words allow two. At most 32 candidate words are checked and three corrections retained per word. Candidate limits can omit a possible spelling correction; they do not silently drop a required query word.
- Quoted phrases match normalized consecutive words within one field and receive no spelling correction. Full addresses and punctuation-bearing identifiers follow an exact case-folded path; pure numeric words receive no fuzzy/prefix expansion. Stemming, synonyms, semantic search, attachment contents/OCR, and Gmail-style operators are not implemented.
- Structured exact sender and To/CC/BCC recipient address filters, inclusive start/exclusive end timestamps, folder, unread, attachment presence, and relevance/newest ordering. UI date values use the browser's local timezone and include the selected end date.
- All message filters apply to the same matching message. Folder membership is shared conversation state; Sent requires that matching message to be outbound. Unread requires a matching inbound message without the caller's read row. The conversation's unread badge remains a separate summary.
- The explicit Favorites view requires the same matching message to be starred in its inbox, across all stored folders. Search-hit stars target that matching message. See [shared inbox favorites](mail-favorites.md).
- Initial scope is Inbox and Archive; explicit folder selection can include Spam/Trash. Filters work without text. Clearing all input returns to ordinary browsing.
- Pages default to 20 conversations and allow up to 50. Signed cursors bind caller, inbox, query/filters, sort, limit, projection version, content/folder revisions, and relevant shared inbox reading. Stale continuations require reload. Search requests never mark mail read.

## Workspace and reader

[Search controls](../../frontend/src/features/mail/search-controls.tsx) extend the existing monochrome Mail interface with a compact, 400px maximum-width search bar in the topbar, a submit magnifier, an active-search clear icon, and a filter toggle. The accessible input label remains available to assistive technology; the visible placeholder is “Search email”. Following the owner’s Hostinger reference, structured filters open in a floating two-column panel without moving the message list. All existing sender, recipient, date, folder, ordering, unread, and attachment fields remain.

Search submits on Enter, the magnifier, or the panel’s Search button and respects composition input. The panel closes on submit, Escape, outside interaction, or focus leaving the form; Escape returns focus to the filter toggle. Draft values survive dismissal, and invalid address fields reopen for native validation. The panel fits narrow viewports and scrolls when vertical space is limited. Query/filter values stay in component state; they are not saved to browser navigation URLs or persistent storage. Changing the selected inbox/folder resets that state. English and Brazilian Portuguese catalogs cover controls and recovery.

The search form renders into the authenticated topbar through a React portal while remaining owned by the selected inbox/folder. It stays available during message reading; submitting a new search returns to its results.

[The workspace](../../frontend/src/features/mail/mail-workspace.tsx) preserves the query, result rows, list scroll, and result focus while opening and returning from a match. It discards obsolete requests and rejects foreign-inbox response resources. Loading, no-match suggestions, denied access, invalid/stale pages, partial history, and pending/failed indexing and partial content coverage have explicit states. Supported fields remain searchable when a body segment is unsupported; partial coverage never claims complete body search. Pending index work can be checked with reload; automatic live search/autocomplete and periodic result refresh are not implemented.

Selecting a result uses `anchor_message_id` to open that exact message, including matches beyond the first chronological page. In Side by side layout, the first result opens automatically with the same anchor; an empty result set clears the reader. Rows retains explicit click-to-open behavior. [The reader](../../frontend/src/features/mail/message-reader.tsx) opens the metadata range containing that match and retrieves its body separately within the same committed ingestion snapshot; other headers remain accessible through ordinary scrolling. Only displayed bodies participate in the existing shared-reading behavior; skipped messages remain unread. Snippets are untrusted plain text rendered by React, never injected HTML. Highlight ranges and relevance explanations remain future refinements.

## API, indexing, and permissions

[The search contract](../../api/mail-search.yaml) defines `GET /api/v1/inboxes/{id}/mail-search`. Generated frontend types are referenced by the [mail client](../../frontend/src/features/mail/api.ts). There are no engine credentials or direct database calls in the browser. Go checks current session/inbox authority and applies canonical permissions/state before returning results. Members require an active assigned inbox; administrators retain inactive inbox history access. Responses use `no-store`; `total_threads` counts exact distinct matching conversations in the same authorized snapshot, before pagination.

[Migration 00013](../../backend/db/migrations/00013_mail_search.sql) installs PostgreSQL projections, indexes, revision/queue triggers, `unaccent`, and `pg_trgm`. Existing messages enter the same durable queue as later content/attachment changes. The bounded worker extracts visible text, chunks large fields, and publishes fenced revisions atomically. Search may briefly lag ingestion. Old content revisions are suppressed until replaced, and index completion is distinct from completeness of imported history. See [architecture and remaining operational work](../architecture/email-search.md).

The Go handler does not log query values. [Next.js configuration](../../frontend/next.config.ts) excludes this route from development incoming-request logs. Production reverse proxies/observability must also omit or redact its query string; this repository cannot verify an external deployment's logging policy.

Names with MIME-encoded headers are decoded before indexing. [Migration 16](../../backend/db/migrations/00016_mail_address_search.sql) requeues existing encoded address metadata, so a readable name can also be found by its ordinary accented or unaccented spelling after the worker finishes. This changes derived search revisions, not original mail or shared inbox reading state.

The list toolbar uses previous/next pages with the exact matching total; page changes preserve query/filter input and reset checkbox selection. Refresh restarts at the first page. See [toolbar semantics](mail-navigation.md#list-toolbar-and-selection).

## Verification

[Search tests](../../backend/internal/mail/search_test.go) exercise real disposable PostgreSQL schemas for accents, typos, first-letter errors/transpositions, exact identifiers, all-term/same-message matching, revisions, cursor scope, permission revocation, inactive-admin history, reader anchors, and chunk/phrase boundaries. An 8.37 MB synthetic body exercises cross-chunk retrieval. [HTTP fixtures](../../backend/internal/mail/handler_test.go) cover authentication, request bounds, invalid dates/booleans, and duplicate/unknown parameters.

[Browser fixtures](../../frontend/e2e/mail-search.spec.ts) cover desktop/mobile search, filters, safe response scope, query preservation, no reading side effect from searching in Rows, anchored reader navigation, access denial, empty states, Portuguese/dark narrow layouts, compact-panel geometry, keyboard dismissal/focus return, retained drafts, and validation of hidden fields. [Compact-control checks](../engineering/testing.md#compact-email-search-controls) record the latest UI validation. [Testing evidence](../engineering/testing.md#postgresql-email-search-verification) records executed checks, the synthetic 100,000-message retrieval workload, and its limits. These fixtures do not establish production capacity, full recall, or every target deployment's performance.

## Related notes

- [Search architecture](../architecture/email-search.md), [requirements](../decisions/email-search-scope.md), and [remaining questions](../decisions/open-questions.md).
- [Mail API](mail-api.md), [navigation](mail-navigation.md), [reader](mail-reader.md), and [local mail model](../architecture/mail-data-model.md).
