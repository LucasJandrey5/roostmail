---
title: Conversation Reading Review
type: subject
status: implemented
tags: [features, email, frontend, ux]
---

# Conversation Reading Review

## Purpose and scope

Investigate the owner's report that emails and replies repeat the same content and make conversations confusing. This began as a focused source-based review on 2026-12-04. The owner then authorized implementation of the reading changes. The implementation preserves ingestion identity and does not establish that private messages were duplicated in storage.

The [implemented reader](mail-reader.md) remains authoritative for current behavior. Its description agrees with the inspected code; the initial missing quotation/message disclosures were an interaction limitation rather than a documentation discrepancy. The findings below describe that reviewed baseline.

## Findings

| Finding | Evidence | Interpretation |
| --- | --- | --- |
| Every loaded message is fully expanded. | [MessageReader](../../frontend/src/features/mail/message-reader.tsx), `ConversationMessages` message mapping and `MessageContent`. | Repeated quoted history occupies the same space as new content. Older messages load first on ordinary opening. |
| Quoted history is displayed intact. | [prepareHTML](../../frontend/src/features/mail/safe-body.ts) preserves `blockquote`, classes and sanitized body content; plain text is also rendered intact. | A reply containing the previous email repeats it inside the reply, even though the original already has its own conversation entry. Nested replies amplify this effect. This is the leading explanation, not a diagnosis of an inspected private sample. |
| HTML and plain text are alternatives in the reader. | `MessageContent` chooses the rich body or its text fallback; [reader fixtures](../../frontend/e2e/mail-reader.spec.ts) assert that the plain alternative is absent when HTML is displayed. | Simultaneously displaying both alternatives does not explain the ordinary reader behavior. |
| Pagination guards against repeated local IDs. | [Local client](../../frontend/src/features/mail/api.ts) validates page identities; `ConversationMessages.more` rejects overlap with loaded messages. | These guards do not prove that distinct stored records cannot represent duplicate source content. |
| Provider identity intentionally retains some identical copies. | [Hostinger identity rules](../platform/hostinger-integration.md#durable-work-identity-and-progress). | Copies, changed raw content, and ambiguous moves must be investigated separately. Do not merge messages by body, subject or Message-ID merely to reduce visual repetition. |

Illustrative content sequence: message A contains a question; B contains an answer plus a quote of A; C contains a confirmation plus a quote of B and A. Rendering all three complete bodies displays A three times and B twice without requiring a duplicated local ID.

Two secondary source observations remain unverified as causes of this report. [MIME parsing](../../backend/internal/mail/mime.go) appends inline parts of the same text/HTML type, so unusual nested multipart alternatives need a dedicated fixture before claiming correct alternative selection. Thread construction uses the first `References` ID or the message's own ID, without an `In-Reply-To` fallback; incomplete references can split related replies. Neither observation justifies silently changing stored thread placement.

## Accepted interaction and implementation

1. Keep one chronological entry per local message. Show the conversation subject once, with sender, time, a short preview, unread state and attachment indication in compact collapsed entries.
2. On ordinary opening, begin at and expand the first unread message. Expand the latest message too when it has been loaded at the end of the snapshot; collapse older read messages. A conversation with no unread messages opens at its latest message. Preserve expansion choices for the open session, including after automatic reading succeeds, so content does not collapse during reading.
3. In expanded messages, keep newly written content visible and fold confidently identified quoted history behind a localized “Show quoted content” control. Preserve the complete sanitized content and allow the user to restore it. Forwarded content, standalone quotations, ambiguous boundaries and inline answers must remain readable; do not hide every `blockquote` or cut everything after an “On … wrote” line.
4. Keep sender/time visible. Put full recipient/address metadata behind details and show Reply with the expanded message. A primary reply action must identify the message it will answer and respect current sending capability.
5. The initially implemented “Load earlier messages” control was rejected after review. The owner selected [compact chronology](../product/conversation-history-proposals.md), now implemented with automatic bounded metadata browsing and individual body retrieval. If the latest message is outbound, keep the preceding inbound context easy to expand. Preserve keyboard focus, visible expansion state, responsive layout, and both English/Brazilian Portuguese catalogs.

## Implementation boundaries and sequence

[MessageReader](../../frontend/src/features/mail/message-reader.tsx) implements reversible quote folding and stable message expansion state, with [quotation detection](../../frontend/src/features/mail/quoted-content.ts) operating on synthetic-tested HTML/plain-text structures. Preserve original stored bodies, message IDs, attachment ownership, inbox authorization and the [existing HTML isolation](mail-reader.md#untrusted-content-boundary). Quote detection must operate on sanitized content without putting sender markup into the application DOM. No dependency was added.

The implemented `start=unread_or_latest` selector in [local queries](../../backend/internal/mail/queries.go) chooses the first shared unread inbound message or the latest message inside the authorized snapshot. It cannot be combined with an explicit anchor or cursor; omitted selectors retain oldest-first behavior. [The local client](../../frontend/src/features/mail/api.ts) requests it on ordinary opening. No schema migration, provider operation, or full-history body download is required.

Preserve [display-driven mail reading](mail-reader.md#personal-automatic-reading): collapsed headers/previews and fetched/off-screen bodies do not mark messages read. A quoted copy never marks the original message read. Search must expand and focus its exact anchored message and reveal quoted content when needed; if the match location is unknown, reveal that message's full sanitized body. Expansion must not silently fetch or mark skipped messages read.

Investigate ingestion deduplication only if a bounded authorized diagnostic establishes repeated source occurrences or distinct IDs for the reported content. Do not conflate quoted-body presentation with provider reconciliation.

## Acceptance and verification

Implementation acceptance checks:

- A three-message chain has three entries and shows each new contribution without expanded nested history; full quotes remain recoverable.
- HTML and plain-text quotes, nested quotes, forwarded messages, inline answers, quote-only replies, attachments, and uncertain detection preserve meaningful content.
- Automatic reading leaves collapsed/off-screen messages unread and never collapses an actively read message after a successful save.
- Search anchors remain visible even when matching quoted content; latest/unread positioning works beyond ten messages with metadata ranges, lazy bodies, stable snapshots and recovery.
- Keyboard operation and desktop/mobile layouts work in both themes and locales; the existing sanitizer/isolation cases remain valid.

Initial review evidence, before implementation: source and documentation inspection; two independent focused assessments; Impeccable detector on `message-reader.tsx` returned exit 0 and `[]` (zero findings). The detector result does not validate quote extraction or ingestion identity. Documentation links and whitespace were checked. No application code changed. An attempted existing Go MIME test could not execute because `go` is unavailable in the host shell; no application tests completed. Browser discovery exposed no apps or browsers; no live conversation, screenshots, private bodies, provider traffic or read-state writes were used. At that stage, synthetic reproduction and implementation verification were still pending; the implementation evidence below supersedes that limitation.

## Related notes and sources

- [Mail reader](mail-reader.md)
- [Mail API](mail-api.md)
- [Local mail data model](../architecture/mail-data-model.md)
- [Testing](../engineering/testing.md)
- [RFC 5322 identification fields](https://www.rfc-editor.org/rfc/rfc5322.html#section-3.6.4): Message-ID, References and In-Reply-To describe message relationships, separately from quoted body content.
- [RFC 3676 quotation](https://www.rfc-editor.org/rfc/rfc3676.html#section-4.5): quote-depth handling for format=flowed text; it is not a universal reply-boundary detector.

## Implementation verification

The [reader note](mail-reader.md#message-and-quotation-disclosures) records exact folding rules and limits. The quotation detector preserves unmarked standalone quotations and inline answers after quoted blocks. New text inserted inside a recognized quoted container cannot always be distinguished structurally; the complete sanitized body remains recoverable. Search and favorite anchors reveal quotations in full. The reading controls use confirmed saved IDs for unread indicators without changing expansion choices.

[Backend selector cases](../../backend/internal/mail/message_start_test.go) cover personal first-unread selection beyond ten messages, latest outbound fallback, earlier/later snapshots excluding a late historical insert, invalid selector combinations and unauthorized access. [Reader fixtures](../../frontend/e2e/mail-reader.spec.ts) cover nested reply histories, reversible text/HTML quote controls, collapsed unread preservation, stable expansion after reading, forwarded/standalone/inline/quote-only content and 320px Portuguese dark reading. [Search fixtures](../../frontend/e2e/mail-search.spec.ts) open a match inside quoted HTML and explicitly expand earlier messages.

Final executed commands and remaining verification limits are recorded in [testing](../engineering/testing.md#conversation-reading-verification).

## Selected compact chronology

The later owner selection supersedes the explicit history-loading control in the first implementation. The current [reader](mail-reader.md#pagination-and-recovery) and [API](mail-api.md#pagination-content-and-conflicts) separate headers from bodies and retain the original quote/read boundaries. Historical checks below describe the earlier revision; [current verification](../engineering/testing.md#compact-conversation-chronology) covers the replacement.
