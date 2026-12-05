---
title: Inbox Mail Storage and Collaboration State
type: decision
status: accepted
tags:
  - decisions
  - inboxes
  - email
---

# Inbox Mail Storage and Collaboration State

## Current reading decision: shared inbox state

On 2026-12-04, after reviewing the [alternatives](../product/shared-inbox-reading-analysis.md), the owner explicitly selected one read/unread state per inbox message for everyone with access, plus read/unread controls individually, for selected conversations and mark-all-read beside Refresh. Read-only members retain read-marker authority without receiving send/favorite/folder authority. [Shared inbox reading](../features/shared-mail-reading.md) records the implemented migration, UI, concurrency and verification. Assignment and work-status proposals were rejected for this scope.

This selection supersedes the personal-reading portions of the original decision below. The original provenance and delivery design are retained as history, not as current requirements. PostgreSQL ownership, provider independence and inbox authorization remain accepted.

## 2026-12-04 amendment

[Provider-independent connections](provider-independent-connections.md) supersedes the Resend-first provisioning/synchronization assumptions below. Local PostgreSQL ownership, personal reading, inbox isolation and shared local placement remain accepted and implemented. Native queues/webhook/import runtime was removed for the clean development baseline; new adapters must use independent connections and history/receiving/sending state. See [the current foundation](../architecture/provider-connections.md) for implemented behavior and [synchronization requirements](../platform/mail-synchronization.md) for pending provider work. The original delivery history below is retained context.

## Decision and provenance

During stage 1 of the [workspace implementation plan](../features/inbox-workspace-plan.md), on 2026-12-03, the owner explicitly selected:

1. Synchronize and store message history in PostgreSQL from the first delivery.
2. Keep read/unread state individual to each user and mark messages read automatically when opened.
3. Allow administrators and members with read-and-send access to organize shared state; read-only members may consult it.

Personal reading is not a shared-state mutation. Every authorized reader, including a read-only member, may update their own read state. Nobody can change another user's read state through the workspace. The third selection governs shared folder/archive actions; there is no shared read flag in the application.

The sections below make implementation choices within those requirements: conversation rows, native Inbox ingestion, locally owned folders, history-preserving disconnection, and a bounded first-delivery scope. These details are stage-1 design choices rather than additional statements attributed to the owner. They are requirements for the following implementation stages and are not implemented yet.

## Source and ownership

| Data | Owner and planned storage |
| --- | --- |
| Users, inbox identities, assignments, credentials | Existing local PostgreSQL records and server-side credential encryption. |
| Email content and remote conversation identity | Resend supplies native Inbox threads/messages; the worker persists inbox-scoped history in PostgreSQL. |
| Personal read state | Local PostgreSQL state scoped by user, inbox, and message. The provider's read flag is not imported as a user's state or updated by local reading. |
| Shared folder/archive state | Local PostgreSQL state scoped to a conversation within an inbox. Initial provider folder metadata seeds a new conversation; subsequent synchronization preserves local organization. |
| Counts and list summaries | Computed from authorized local records. Unread counts depend on the current user. |
| Synchronization progress | Durable local source identity, checkpoints, pending work, errors, and last successful synchronization. |

The browser's list/detail/count requests read the local database through Go. Opening a message or refreshing the screen does not fetch its body from Resend. The worker acquires content independently, using only the source's owning connection. An unavailable provider may delay new mail but does not erase locally stored history.

Read/folder actions in RoostMail are local. They are not mirrored to the Resend dashboard in this delivery. Provider read/folder changes do not overwrite local user/team decisions. A future two-way synchronization feature would need explicit conflict rules.

Persist message text, HTML, available envelope/header metadata, dates, direction, provider identifiers, and attachment metadata. Attachment bytes/downloads remain a separate increment; history storage does not promise those bytes have been copied. Store content as untrusted data, never as executable application markup. Keep message bodies and credentials out of logs, operational errors, and browser persistence.

## Initial history and continuous synchronization

1. Use the existing native Inbox binding to identify the source. Import all history still available through that source's paginated thread/message APIs, including inbound and outbound content and all supported folders. The existing configuration-only import remains unchanged; message backfill is a new workflow for bound inboxes, including previously imported ones.
2. Persist progress after bounded batches and resume after restart. Expose pending, importing, current, delayed, paused, and failed synchronization states separately from message availability. Show stored partial results during import; do not label partial or failed history as a confirmed empty mailbox.
3. Use verified native Inbox events such as `inbox.email.received` and `inbox.email.sent` to schedule content retrieval, plus periodic bounded reconciliation to recover missed events. Authenticate events against the owning server-side webhook secret and validate the Inbox binding. Native event bodies require a separate content fetch. The first implementation does not also ingest domain-level `email.received` events for the same sources.
4. Persist verified-event deduplication and pending processing atomically before acknowledgment. Deduplicate message upserts by stable source/native-message identity, not subject or Internet Message-ID alone. Retries, out-of-order events, overlapping initial import and live events, and credential rotation must not duplicate content or reset read/folder state.
5. Keep source provenance after unlinking or rotating credentials. Reconnecting the same source resumes existing progress; binding a different remote Inbox cannot silently reuse old remote identities or discard old history. Final keys, constraints, and cursor/reconciliation rules belong to stage 2.

Ingestion is system work gated by current source/binding/connection eligibility; it is not a send operation or a job owned by whichever administrator last visited the page. The existing administrator-operation queue does not already implement these semantics. Administrative resynchronization and source changes remain administrator actions; ordinary screen refresh reads local data.

Backfill promises all accessible provider history, not mail the provider has already removed. Locally persisted content survives provider deletion, disconnect, and unlink. There is no automatic local purge or permanent-delete action in the first delivery; a configurable retention policy and coordinated backup/restore remain separate work. Provider trash expiry must not silently delete local history.

## Reading and navigation

The account rail contains local inboxes allowed by the existing authorization policy. Each list row is an inbox-scoped conversation, ordered by latest message activity with a stable pagination tie-breaker. Opening it displays its locally stored messages chronologically. Conversation identity is never inferred from subject alone.

A successful display of a message body triggers a separate authenticated read-state mutation for the displayed message IDs. GET requests remain side-effect free. Do not mark unseen pages, collapsed bodies, prefetch results, failed loads, or messages arriving concurrently as read. A failed read update leaves the body usable and offers retry without falsely clearing the server's unread count.

Users can explicitly mark their own messages/conversation unread. That action takes precedence while the same selection stays open; an effect or poll must not immediately mark it read again. Opening it again follows the automatic-read rule. Thread-level explicit read actions affect only messages present at that action's defined snapshot, not later arrivals.

Unread badges count conversations with at least one unread inbound message for that user, within the selected inbox/folder. Historical inbound messages start unread for each user; provider shared read flags cannot establish that someone locally read them. Outbound history alone does not generate incoming unread badges. Reading by one member never changes another member's unread count.

## Shared organization and permission matrix

The first menu contains Inbox, Sent, Archive, Spam, and Trash. Inbox/Archive/Spam/Trash represent shared local placement. Sent is a view of conversations containing outbound messages, excluding Spam/Trash, and is not a move target. A provider-only outbound thread can seed Archive placement and still appear in Sent. Drafts, custom labels, and composing are separate increments.

Archive and folder moves apply to the conversation for all assigned members. They never mark another user's messages read. A genuinely new inbound reply returns an archived conversation to Inbox; duplicate events and older backfill do not. Spam/Trash remain there until explicitly moved. The schema/ingestion stage must distinguish new activity from replay when applying this rule. Local Trash does not request deletion from Resend or perform a permanent local purge.

| Action | Active administrator | Assigned read-and-send member, active inbox | Assigned read-only member, active inbox |
| --- | --- | --- | --- |
| List/read local history and own counts | Yes, including inactive inboxes | Yes | Yes |
| Automatically mark displayed messages read for self | Yes, including inactive inboxes | Yes | Yes |
| Explicitly change own read/unread state | Yes, including inactive inboxes | Yes | Yes |
| Archive/move/restore shared conversations | Yes, when inbox is active | Yes | No |
| Configure bindings, resynchronize, or manage assignments | Yes | No | No |
| Send/reply | Later feature, retaining existing send checks | Later feature, retaining existing send checks | No |

Expose personal-reading and shared-organization capabilities separately in the future contract. Shared organization has its own semantic policy even if initially derived from active inbox plus administrator/read-and-send assignment. Do not infer it in the browser from provider readiness. Recheck current session, user, inbox membership, and resource scope in Go on every operation. Derive the user ID from the session; do not accept another reader's ID from input. Lists, detail, counts, search, and future attachments use the same inbox boundary.

## Availability rules

Apply local authorization before revealing provider/synchronization status. Unknown and inaccessible resources retain the same 404 behavior for members. The following availability states never grant additional access.

| Condition | History and local actions | Synchronization |
| --- | --- | --- |
| Active, bound, connection available | Authorized history/own read state/shared organization as above | Initial backfill and continuous ingestion. |
| Initial backfill still running | Show completed batches and explicit partial-history state | Resume checkpoints and ingest new events without duplication. |
| Local-only or unlinked inbox | Preserve any existing authorized local history and local actions; if none, explain missing synchronization setup | No provider calls until explicitly bound. |
| Disconnected connection or unreadable credentials | Preserve authorized local history and local actions; administrator receives repair guidance | Pause; do not borrow another connection's credentials. |
| Provider failure/throttling | Preserve history and local actions with delayed/failure status | Bounded retries/backoff; show last successful sync. |
| Domain suspended/deleted or remote Inbox missing | Preserve history and local actions; expose source-needs-attention status | Pause that source until repaired. DNS sending readiness alone does not determine local read access. |
| Inactive local inbox | Administrator can read history and update own read state; members receive no access; shared organization is blocked | Pause ingestion until reactivated. |
| User deactivated or assignment revoked | Reject subsequent requests; clear affected rendered data on denied refresh/session expiry | Ingestion for the team is independent of that user's access. Already rendered data cannot be recalled remotely. |

## Acceptance journey for the first delivery

Use one bound inbox, an administrator, member A with read-and-send, member B with read-only, and a member with no assignment:

1. Backfill more than one thread/message page, interrupt the worker, then resume. Stored history is complete for the available provider pages with no duplicates; progress remains honest while partial.
2. Deliver the same native event twice and overlap it with backfill. Persist one inbox-scoped message and preserve source provenance, folder placement, and both users' read states.
3. A and B open the same unread conversation. Opening by A clears only A's displayed-message unread state. B's badge remains until B opens the messages. Unseen pages and a concurrent new incoming message remain unread.
4. B can mark their own message unread but cannot archive it, including by calling the API directly. A archives it; both see the shared move without changing either personal read state. A new inbound reply reopens Archive; an old replay does not.
5. Disconnect the connection, unlink the source, or simulate provider unavailability. Previously synchronized bodies remain readable under local permissions, and the screen shows that new-mail synchronization is unavailable rather than an empty mailbox.
6. Revoke B's assignment and attempt list, body, count, and read-state access. Each is denied. The unassigned member cannot access any of them with guessed conversation/message IDs.
7. Reconnect/resume and verify missing content is reconciled without duplicating old history or resetting personal/shared state. Verify safe content rendering, deep links, back navigation, themes, locales, and mobile behavior during UI implementation.

## Consequences and verification

Stage 1 is complete as a behavior/architecture decision. Stage 2 now specifies the [mail schema](../architecture/mail-data-model.md), [synchronization protocol](../platform/mail-synchronization.md), and [API contract](../features/mail-api.md), with generated frontend types. Stage 3 now implements migrations, resumable backfill, verified ingestion/reconciliation, local queries, and personal-reading mutations; the complete UI remains a later stage. Shared folder actions follow in stage 6. Sending and attachment-byte storage retain separate scope.

Source inspection confirmed that existing inbox authorization supplies the role/activity boundary and that provider disconnect/unlink currently preserve local inbox configuration. At decision time these message tables/services did not exist. Stage 3 now implements them; [mail runtime verification](../engineering/testing.md#mail-runtime-verification) records the later evidence. Official provider references below were consulted on 2026-12-03; provider capabilities are not verification of a live integration.

This decision changed documentation only. Documentation links and consistency were checked. No application tests, live provider calls, emails, DNS changes, or migrations were executed for this stage. The acceptance journey above is a future verification requirement, not a passing test report.

## Related notes and sources

- [Workspace implementation plan](../features/inbox-workspace-plan.md), [Inbox permissions](inbox-permissions.md), [Data model](../architecture/data-model.md), and [Email lifecycle](../features/email-lifecycle.md).
- [Resend List Threads](https://resend.com/docs/api-reference/inboxes/list-threads) and [List Thread Emails](https://resend.com/docs/api-reference/inboxes/list-thread-emails): available conversation/message pagination and bodies.
- [Resend Update Thread](https://resend.com/docs/api-reference/inboxes/update-thread) and [Retrieve Inbox](https://resend.com/docs/api-reference/inboxes/get-inbox): provider read state affects the thread, and the Inbox counter covers unread Inbox threads. These are not individual RoostMail read states.
- [Resend Inbox events](https://resend.com/docs/webhooks/event-types): native events omit bodies and retain an event identifier on retry; metadata can reflect a later state.
- [Resend Delete Thread](https://resend.com/docs/api-reference/inboxes/delete-thread): provider Trash has a deletion lifecycle; local retention is intentionally independent.
