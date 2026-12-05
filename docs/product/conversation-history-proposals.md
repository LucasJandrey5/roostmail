---
title: Conversation History Proposals
type: subject
status: implemented
tags: [product, design, email]
---

# Conversation History Proposals

## Purpose

On 2026-12-04, the owner rejected the reader's explicit “Load earlier messages” control and requested three mock approaches before choosing a replacement. The owner subsequently selected option 1, **Cronologia compacta**, for implementation. The [current reader](../features/mail-reader.md) now implements that direction; the other two alternatives remain proposals.

The [interactive comparison](../../design/conversation-history-variants.html) contains exactly three reader variants. It preserves the existing neutral light/dark identity, DM Sans, chronological order, individually expandable messages, recoverable quotations and a first-unread boundary. All variants use the same fictional eight-message delivery conversation. The sixth message is the initial unread entry; the eighth is the latest. English is the default, with a local Brazilian Portuguese language selector in the reader chrome.

## Alternatives

| Variant | Interaction | Benefit | Tradeoff |
| --- | --- | --- | --- |
| Cronologia compacta | All message headers belong to one continuous chronological list. Older read messages start collapsed; the first unread and latest messages start open. Expanding a header reveals its body. | Keeps the full conversation discoverable through ordinary scrolling, without an earlier-page action. This is the recommended starting point for the current email reader. | Needs lightweight metadata browsing and bounded lazy body retrieval rather than eagerly downloading every body. Very long header lists need bounded rendering and automatic metadata continuation. |
| Rolagem contínua | Opens near the unread entry. Approaching the upper edge automatically adds earlier messages while keeping the existing reading position stable. The oldest loaded boundary eventually says “Beginning of conversation.” | Removes the explicit control while retaining incremental history and the existing signed-cursor model. | Older history is less apparent until scrolling; prepend anchoring, loading, failure recovery and keyboard access need careful implementation. Automatic loading must never imply automatic reading. |
| Índice de mensagens | A compact sender/date/preview index sits beside one selected full message. Choosing an entry opens that message. On mobile, a native message picker replaces the lateral index. | Fast access to a particular exchange and a quieter body area for long conversations. | Adds a second navigation surface and reduces the width available to formatted mail on desktop. Needs the same lightweight metadata layer as the first option. |

These are different interaction structures, not theme variations. Quotations remain explicitly recoverable in each approach; the earlier-page loading button is absent from all three normal paths. Local Reply controls only identify the chosen target and never send mail.

## Preserved implementation constraints

Keep Go inbox authorization, the ingestion snapshot, signed continuation scope, personal reading and the existing sanitized iframe boundary. A collapsed header, index preview, prefetched body or quoted copy must not mark another message read. Search/favorite anchors must reveal the matching message and quoted content when necessary.

For compact chronology and the index, define a bounded metadata-only contract before implementing body-on-expansion/selection. The retained legacy message-page contract includes bodies; the selected implementation adds the separate metadata endpoint described below. Do not hide all-body downloads behind an automatic operation or promise an unbounded “load everything” strategy.

Continuous history can reuse the current earlier/later cursors, but it still needs a stable scroll anchor after prepending, cancellation on selection/access changes, accessible loading feedback, a bounded page window and a clear recovery action on failure. The prototype demonstrates normal automatic history arrival and position retention, not real network behavior or production performance.

## Selected implementation

The application uses a metadata-only 50-header range contract and separate snapshot-bound single-body retrieval in [compact.go](../../backend/internal/mail/compact.go). [MessageReader](../../frontend/src/features/mail/message-reader.tsx) reserves/measures ranges, automatically mounts nearby headers, retains focused ranges and fetches bodies only for expanded entries. The first unread/explicit anchor and latest entry start open; quotation recovery, personal reading, search/favorite anchors and Go authorization remain. No earlier/more message-loading button is present. There is no new provider integration, dependency or schema migration. [Reader behavior](../features/mail-reader.md#pagination-and-recovery) and [verification](../engineering/testing.md#compact-conversation-chronology) document the running implementation and its limits.

## Status and verification

Option 1 is selected and implemented in the application. The original comparison remains an inline visualization fragment with a host-managed variant carousel. Controls act on fictional in-memory data. Embedded DM Sans retains its SIL Open Font License. No application/provider calls, credentials, private messages or outgoing mail are used. Optional host design controls can toggle message previews.

The initial Chromium pass rendered all three variants at 736px and 320px in both themes: 12 renders, zero JavaScript exceptions and no horizontal overflow. It checked keyboard expansion, automatic earlier-page arrival, retained scroll position after prepend, desktop index selection, the mobile picker and local reply feedback. Desktop/light and mobile/dark captures were inspected. One bounded adjustment scoped header summaries to avoid affecting quotation summaries, retained host carousel styles, and improved initial compact-reader positioning. The final confirmation passed the same 12-render matrix and all interaction checks, with no overflow or JavaScript exceptions. One initial confirmation assertion raced the simulated loading delay; the repeated pass completed successfully. Timer cleanup also prevents a pending detached history view from changing a newly selected language view.

The focused UX search did not supply a verified guideline for bidirectional history anchoring; the proposal uses the current product constraints and general keyboard, motion and overflow guidance. These isolated mocks do not verify backend APIs, actual ingestion, delivery, real network failures, other browser engines or assistive technology.

Review evidence is under `/tmp/roostmail-history-mock-review/`. A temporary standalone wrapper was used only for rendering; the editable fragment remains in `design/`.

## Local preview

At the owner's request, a temporary preview was started on [localhost port 3138](http://127.0.0.1:3138/) using the visualization renderer with `--serve --port 3138`. It binds only to `127.0.0.1` and serves the rendered mock at `/` and `/index.html`, without exposing repository files. The process is intentionally left running for review. This is a session preview, not an application route or deployment; restart the renderer after editing the fragment. Stop its foreground process with Ctrl+C.

HTTP availability and switching among all three variants were checked against the served URL. This does not change the running Mail application.

## Related notes

- [Conversation reading review](../features/mail-conversation-reading-review.md)
- [Mail reader](../features/mail-reader.md)
- [Mail API](../features/mail-api.md)
- [Visual identity](visual-identity.md)
- [Product index](index.md)
