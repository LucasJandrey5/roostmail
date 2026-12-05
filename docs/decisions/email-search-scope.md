---
title: Email Search Requirements
type: decision
status: accepted
tags: [decisions, email, search]
---

# Email Search Requirements

## Decision and provenance

On 2026-12-03, the owner answered the search-analysis questions and selected:

1. Prioritize the currently selected inbox in the first search delivery, with the possibility of expanding the scope later.
2. Expect up to 100,000 emails per installation.

The owner then clarified that the first delivery must also find emails despite small typing errors and ignore accents. Typo tolerance and accent-insensitive matching are requirements, rather than optional later enhancements. Exact edit thresholds, short-word behavior, ranking, and identifier exceptions were not selected in that clarification.

The volume describes the whole installation, not an allowance for each inbox. It is a workload assumption for implementation and measurement, not verified capacity, a latency guarantee, or an enforced message quota. A search across multiple authorized inboxes remains a future extension.

The owner subsequently directed the project to keep PostgreSQL as the only search engine for now and optimize it as far as practical. A future integration must let installations opt into Meilisearch without making it mandatory. PostgreSQL remains the default and must satisfy the initial typo/accent requirements on its own. This replaces the earlier proposed preference for Meilisearch; it does not remove Redis or other accepted application dependencies.

## Approval and consequences

The owner approved the detailed proposal and authorized implementation on 2026-12-03. The initial PostgreSQL delivery now implements full-text indexes, accent normalization, bounded trigram word correction, asynchronous indexing, same-message filters, ranking/grouping, signed pagination, and anchored reader navigation. [Feature behavior](../features/email-search.md) and [architecture](../architecture/email-search.md) record the shipped details and remaining work.

Inbox and Archive are the initial search scope, with explicit folder filters. The approved initial matching policy uses no automatic edits for 1–3-character words, one edit for 4–8, and up to two for longer words, with exact identifier/phrase paths. These bounded candidate rules do not guarantee every possible spelling correction. Search text stays out of browser navigation URLs and persistent storage.

Use the expected installation volume for representative measurement, including large individual inboxes and history distributed across inboxes. The initial latency objectives remain validation targets, not production guarantees. Online normalization-generation cutover, administrative rebuild controls, broader inbox scope, and the optional Meilisearch integration remain future work. PostgreSQL continues to be the default when that integration is introduced.

## Implementation and verification

Migration 00013, the Go search/index worker, search API, generated frontend contract, localized search controls, and reader anchors implement the first delivery. The [verification record](../engineering/testing.md#postgresql-email-search-verification) distinguishes functional checks and synthetic retrieval measurements from unverified production workloads. The earlier analysis was documentation-only; that statement no longer describes the current implementation.

## Related notes

- [Decisions index](index.md) and [remaining questions](open-questions.md).
- [Inbox permissions](inbox-permissions.md) and [local mail model](../architecture/mail-data-model.md).
