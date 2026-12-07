---
title: PostgreSQL Search and Optional Meilisearch
type: subject
status: implemented
tags: [architecture, email, search, postgresql]
---

# PostgreSQL Search and Optional Meilisearch

## Accepted direction and implementation boundary

The owner approved PostgreSQL as the complete initial search engine, with optional Meilisearch later, and authorized implementation on 2026-12-03. Selected-inbox priority, typo/accent tolerance, and an expected workload of up to 100,000 messages per installation are accepted. [The feature note](../features/email-search.md) owns the user-facing contract. Performance objectives are targets to measure, not capacity guarantees.

The PostgreSQL delivery is implemented. Meilisearch, multi-inbox search, online normalization-generation cutover, administrative rebuild controls, highlights, and production capacity certification remain future work. Existing-history indexing and retry/replay are implemented through the durable queue; no external search service is required. Redis retains its existing application responsibilities and does not cache search results.

## Runtime boundary

```mermaid
flowchart LR
    UI[Mail workspace] --> Go[Go mail service and authorization]
    Go --> PG[PostgreSQL search]
    PG --> Go
    Mail[Canonical mail changes] --> Queue[PostgreSQL pending revisions]
    Queue --> Worker[Bounded indexing worker]
    Worker --> PG
    Go -. Future optional adapter .-> Meili[Meilisearch]
```

[SearchInput/SearchPage and Service.Search](../../backend/internal/mail/search.go) are the small application-owned request/result boundary. There is no general plugin framework or unused Meilisearch client. Parsing, current permissions, filter meaning, conversation grouping, result shape, and reader navigation remain application responsibilities. Engine-specific query parameters do not enter the frontend contract.

## Projection and indexes

Address display names are MIME-decoded before lexical extraction, using the same normalization as local reading. [Migration 16](../../backend/db/migrations/00016_mail_address_search.sql) increments message search revisions for encoded From/To/CC/BCC/Reply-To metadata and relies on the existing fenced queue to replace old projections. It preserves original metadata, bodies and shared reads, and does not reindex unaffected rows. Search may temporarily omit affected stale revisions while that local replay drains.

[Migration 00013](../../backend/db/migrations/00013_mail_search.sql) adds:

| Storage | Responsibility |
| --- | --- |
| `mail_search_documents` | Message/inbox/thread identity, indexed revision, parsed exact sender and To/CC/BCC address arrays, timestamp. Composite foreign keys preserve scope. |
| `mail_search_chunks` | Per-field text, bounded overlapping lexical vectors, literal tokens, field priority and ordinal. GIN indexes support full-text and literal candidates; B-tree scope/identity indexes support lookups. |
| `mail_search_terms` | Inbox-local normalized vocabulary and message frequencies, with a trigram GIN index. |
| `mail_search_membership` | Deduplicated message/word associations and best field/ordinal. An ordered inbox/term/field/date index also supports frequent single-word first pages. |
| `mail_search_pending` | Coalesced dirty message revision, retry deadline, lease token and failure state. |
| `mail_search_reads` | Legacy personal-reading revision, retained for rollback only; current unread-search cursors use the inbox-wide `mail_inbox_state.read_revision` added by migration 20. |
| Existing mail tables | Message content revision and inbox search revision; existing folder/list revision remains in use. |

`unaccent` and `pg_trgm` are installed in `public`; explicit function/operator/operator-class qualification supports isolated test schemas. Migration rollback retains these possibly shared extensions. Deployment roles must be allowed to install them or operators must preinstall them. No immutable wrapper is used for dictionary-dependent normalization.

Term membership is additional storage proportional to distinct message words. This index was added to address measured corpus-wide single-word latency; storage/write amplification still needs representative mailbox measurements. One table per inbox, partitioning, Redis result caching, and blanket memory increases are not used.

## Extraction, normalization, and long content

[The indexer](../../backend/internal/mail/search_index.go) prefers usable plain text and otherwise extracts visible HTML text using `golang.org/x/net/html` v0.63.0 without fetching resources. Scripts/styles/templates are ignored. Originals stay in canonical mail; search stores display excerpts separately. Quoted replies and signatures remain searchable.

Both documents and queries use a shared word-boundary path, Unicode NFC normalization, `unaccent`, lowercase, and the explicit PostgreSQL `simple` configuration. UI locale does not choose a stemming language. Names, individual participant entries, individual filenames, subject, and body preserve separate phrase boundaries. Parsed address filters are case-folded literal comparisons; numeric/code/address matching does not consume typo allowance.

Chunks contain at most 256 words and approximately 8 KiB of source text, overlapping seven words to preserve phrases of up to eight words. Words above 1,024 bytes split independent phrase segments: supported fields and remaining body segments stay searchable, while the document reports partial coverage and a safe reason. Unsupported words are omitted from the derived projection; canonical content remains unchanged. Phrases never bridge omitted words. Token/byte bounds keep generated vectors below PostgreSQL vector/position limits, including its 256-position-per-lexeme limit. Unmatched punctuation is not a searchable word. The canonical body limit remains 8 MiB combined text/HTML.

All required query groups can be satisfied across chunks of the same message. Phrases must match contiguous normalized words within one field; overlap preserves boundaries and grouping removes duplicate hits. Available excerpts are bounded plain text from a matching chunk. They currently use its first 480 characters; centering/highlights are future refinements.

## Query planning and ranking

The service authorizes the current inbox in a short repeatable-read transaction. Limits are 256 query characters, eight parsed words, and 50 conversations per page. Exact structured filters apply before final grouping. Empty text requires a filter; the UI returns to browsing when all input is cleared.

Natural-language words use exact alternatives plus an optional final-word prefix. Trigram vocabulary retrieval checks at most 32 candidates per eligible word. Go verifies bounded optimal-string-alignment distance, including adjacent swaps, and retains up to three corrections. Lengths 1–3 receive no correction, 4–8 allow one edit, and 9+ allow two. Similarity is not treated as edit distance. Candidate truncation/thresholds can miss an allowed edit-radius word; recall must be tested rather than promised. Corrections run even when exact results exist.

Alternatives are parameterized individually as `UNION ALL` branches, allowing PostgreSQL to estimate specific lexeme selectivity. Each term group remains required. Exact matches in a chunk suppress redundant higher-cost prefix/correction candidates there. Quoted phrases and punctuation-bearing literals use separate exact paths. All SQL values remain parameters; generated SQL contains only controlled operators and integer positions/costs.

Within each message/group, choose the lowest edit category and strongest field. Complete exact matches precede prefix matches, then corrected matches; fewer edits, subject/participants, filenames, body, matching-message date, and deterministic IDs resolve ordering. The best matching message represents its conversation. Newest sorting uses matching-message time. Grouping occurs before the final page limit. An exact `total_threads` aggregate counts distinct conversations using complete message-group coverage and the same canonical filters, without representative-hit ranking sorts, before the cursor and page limit, inside the same authorized transaction.

The [frequent-word optimization](../../backend/internal/mail/search_fast.go) reads ordered exact postings for first-page, one-word relevance queries with at least 1,000 vocabulary documents. It scans at most 512 eligible message rows, stops only after proving `limit + 1` distinct ordered conversations, and falls back to the complete query if it cannot. It does not return a falsely exhausted/truncated page. Its signed continuation uses the same complete-query ordering. This avoids ranking the entire corpus for common first-page exact terms; exact counting still evaluates the complete matching/filtering CTE before the optimized retrieval. Multiword, continuation, date-sorted, and correction-only paths still use complete retrieval.

Search transactions disable JIT and use custom prepared plans locally because selectivity varies sharply between rare and corpus-wide terms. They also use serial query plans (`max_parallel_workers_per_gather=0`): exact counting under concurrent requests otherwise exhausted the development PostgreSQL container’s shared-memory segment through parallel hash joins. This is transaction-local and leaves global database settings unchanged. A 2.5-second statement deadline and 3-second operation context bound expensive requests; failures remain explicit retryable unavailable responses. These settings are scoped to search, not global planner switches. No database transaction stays open between browser requests.

## Durable updates, backfill, and recovery

Message/attachment triggers enqueue revisions in the same transaction as canonical writes. Unchanged replays do not enqueue replacement bodies. Migration 00013 enqueues all existing messages. Indexing is asynchronous, so browsing can briefly lead search; coverage counts and failures are exposed separately from mail-history completeness.

The worker claims one pending message with `SKIP LOCKED`, a token, and a one-minute lease. Extraction runs outside ingestion locks with a 30-second operation budget. Publishing takes locks in inbox-before-message order, verifies the current message/pending revision and token, and atomically replaces document/chunks/term membership. Stale workers cannot overwrite newer content. Processing uses one message per operation, bounded by the canonical body limit, and batches up to 64 chunks per insert.

The independent worker loop drains available work without a one-second delay per message. Idle/error polls wait one second. Transient failure retains the queue row with `search_index_failed` and retries after 30 seconds; expired leases recover after worker interruption. Successfully published partial projections retain a failed queue row with `search_content_partial` or `mail_content_unavailable`, retry after one day and requeue immediately on relevant canonical changes. Migration 32 replays prior failures and unavailable-body metadata. Current partial counts include only matching canonical revisions; they are separate from history and pending counts. A failed later provider fetch preserves the existing available canonical body and its search behavior. Projection deletion updates vocabulary counts; deletes cascade through projection membership/chunks. No mailbox/provider request is made by indexing or searching.

Current rebuild capability is revision-safe replay through the existing queue. An operator can re-enqueue unchanged canonical revisions in a controlled maintenance operation, retaining the last valid projection until atomic replacement. There is no public rebuild endpoint or live normalization-setting change. A future normalization generation requires a staged rebuild, concurrent-change catch-up, validation, atomic generation cutover, and bounded old-generation retention before that setting can be exposed.

## Authorization, pagination, and reader

Canonical Go/SQL authority applies to hits and all intermediate inbox-scoped vocabulary retrieval. Administrators can read inactive inbox history; members need an active assigned inbox. Canonical sender/recipient, dates, attachments, folders, and the caller's reading state are evaluated before returning grouped results. There is no eventually consistent permission index.

[Signed cursors](../../backend/internal/mail/cursors.go) bind user, inbox, normalized request digest plus projection version, sort, limit, search revision, list/folder revision, relevant reading revision, and the last ranking tuple. Content revision changes include older bodies/filenames. Shared reading by any authorized reader invalidates unread-filter search continuations through the inbox read revision. Ordinary browsing and search without that filter remain valid. Continuations reauthorize and reject changed scope/state. Frequent ingestion can cause restarts; expiring result sessions remain a possible later improvement.

[Message queries](../../backend/internal/mail/queries.go) accept `anchor_message_id` only without a cursor, validate inbox/thread/message ownership, and return bounded chronological pages with earlier/later signed cursors. Both directions retain the committed ingestion watermark and existing body-response byte budget. The reader never loads or marks skipped intermediate messages merely to reach a match.

## Future optional Meilisearch

Preserve PostgreSQL search as the default and complete baseline. The approved design anticipates installation-level administrator opt-in, server-side endpoint/credential handling, a separate durable external consumer checkpoint, idempotent versioned upserts, indexing-task completion, deletion propagation, and coverage validation before cutover. No optional-engine deployment/configuration/client exists today.

Keep the PostgreSQL projection current when Meilisearch is enabled so disabling it does not require a rebuild; this adds disk/write cost. A backend change must restart pagination and be disclosed; never reuse ranked cursors across engines. Exact scores need not match, but accents, bounded typos, same-message filters, all-term coverage, phrase boundaries, long-message coverage, and authorization must pass common behavioral fixtures. Future external pagination needs explicit live-page or bounded-session semantics. Current mail browsing must remain available during an external search outage.

## Verification and remaining measurements

[The search fixtures](../../backend/internal/mail/search_test.go), existing HTTP/mail suites, and browser tests exercise this implementation with synthetic content and disposable schemas. [Testing](../engineering/testing.md#postgresql-email-search-verification) records actual results, including the 100,000-message diagnostic workload and the large-body check. Meilisearch and production deployments were not exercised.

The initial objectives remain p95 ≤500 ms for exact/accent searches and ≤800 ms for fuzzy searches on declared hardware under concurrent ingestion. The synthetic retrieval fixture measures the Go service, not HTTP/browser latency, and constructs short-body projections directly. It does not validate backfill throughput, real body-size distributions, a large multilingual vocabulary, relevance/recall across real queries, cold-cache behavior, distributed inboxes, concurrent ingestion, disk amplification, or sustained production capacity. Broad multiword/continuation requests still need targeted measurement and tuning. Runtime budgets must remain honest rather than silently dropping candidates to meet a latency target.

## Sources and related notes

- [PostgreSQL full-text indexes](https://www.postgresql.org/docs/18/textsearch-indexes.html), [query controls](https://www.postgresql.org/docs/18/textsearch-controls.html), [trigram spelling vocabulary](https://www.postgresql.org/docs/18/pgtrgm.html), [unaccent](https://www.postgresql.org/docs/18/unaccent.html), and [vector limits](https://www.postgresql.org/docs/18/textsearch-limitations.html).
- [Future Meilisearch query contract](https://www.meilisearch.com/docs/reference/api/search/search-with-post).
- [Feature behavior](../features/email-search.md), [accepted requirements](../decisions/email-search-scope.md), [PostgreSQL](../platform/postgresql.md), [mail model](mail-data-model.md), and [architecture index](index.md).

## Connection foundation preservation

The 2026-12-04 [connection cleanup](provider-connections.md) preserves the PostgreSQL projection/query/indexing behavior and independent worker loop. New canonical inputs are provider neutral; provider synchronization is pending. Structural OpenAPI validation exposed an existing unquoted comma in the excerpt description, which YAML had parsed as an extra `never HTML.` schema property. Quoting that description and regenerating types corrects the declaration without changing search behavior. [Foundation verification](../engineering/testing.md#connection-foundation-verification) records the current checks.

## Partial projection recovery — 2026-12-07

[Migration 32](../../backend/db/migrations/00032_partial_search.sql) adds document coverage/safe reasons and queue reasons. Content availability changes participate in search revision fencing even when body bytes do not change. The indexer publishes independently supported subject, participants, filenames and body segments atomically under the existing token/revision fence. Unavailable canonical content indexes its envelope with partial coverage. Unsupported segments do not suppress other fields or join false phrases across missing words. Search responses expose `partial_messages`; the existing Mail notice explains that available fields are included and the remainder will be retried.

A privacy-preserving diagnosis of the known local failed item found a 2,256-byte body word, exceeding the 1,024-byte index bound; its subject/sender were within bounds. No private text, addresses or message identifiers were copied into this note. [Search tests](../../backend/internal/mail/search_test.go) cover partial metadata/body matching, phrase gaps, availability-only recovery and revoked access. Final execution evidence is recorded in [testing](../engineering/testing.md).

The additive development rollout replayed the known failed item successfully. Read-only aggregates confirmed a current `partial/search_content_partial` document with nonempty subject and participant chunks, and zero failed pending rows without a current document. Its unsupported 2,256-byte word remains outside search coverage; the original canonical text is retained.
