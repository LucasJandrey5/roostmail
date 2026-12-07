---
title: Private Mail Drafts
type: subject
status: implemented
tags: [features, mail, composition, drafts]
---

# Private Mail Drafts

## Purpose and scope

Composition stage 2 adds durable drafts to the existing plain-text composer. The owner authorized this next step after [stage 1 validation](../engineering/composer-validation.md). [Draft ownership](../decisions/draft-ownership.md) is individual per user and inbox, including for administrators. Shared reading, folders and favorites remain separate collaboration state.

This delivery covers incomplete recipients, Cc/Bcc, subject, body, replies, automatic saving, resuming, explicit discard, concurrency and durable send recovery. The initial stage-2 pane used the current inbox as sender. [Stage 3](composer-window.md) now supplies floating/minimized/expanded composition, mobile presentation and confirmed sender selection; [stage 4 formatting](composer-formatting.md) now persists validated rich documents and generates outgoing HTML/plain text; [stage 5 attachments](composer-attachments.md) now persists ordered private file membership. Scheduling is excluded.

## User flow

A send-authorized user opens Compose or Reply from the selected inbox. A client UUID identifies the draft; URLs contain only that identifier and inbox/view selection, never message content. Reply prefill retains the authorized local message reference. Recipients may be incomplete while editing; send applies the existing strict address/content validation.

Edits save after one second of inactivity. Status distinguishes saving, saved, failure, conflict and an interrupted submission. Save and close waits for server acknowledgment; a failed save keeps the composer open. Mail folder/inbox navigation now keeps the stage-3 window mounted; leaving the Mail workspace starts a best-effort save and preserves the tab's pending recovery buffer. The inbox's Drafts entry lists only the current user's drafts, with explicit loading, empty, error/retry and pagination states. Opening a saved draft after reload or from another authenticated device loads PostgreSQL content.

Discard requires confirmation, initially focuses Cancel and supports Escape. Successful discard clears private fields but retains an identity tombstone so an old request cannot recreate the message. An empty unsaved composer creates no server row. Submitted drafts are immutable. Successful provider acceptance removes them from the Drafts list; unresolved/rejected submissions remain available to inspect. A rejected submission can be copied to a new draft; this explicit action does not send it.

The existing neutral tokens, type, buttons and scrolling pane are retained in both themes. English/Brazilian Portuguese catalogs cover the new states. [Stage 3](composer-window.md) replaces the initial pane with a floating desktop window and full-viewport mobile modal while retaining these persistence rules.

## Persistence, concurrency and local recovery

PostgreSQL is authoritative. Each draft has an owner, inbox, positive decimal revision and last mutation UUID. A new draft uses expected revision `0`; every later save supplies its saved revision. The server locks the draft and checks current inbox authority. A retry of the same last mutation with identical content returns the already committed revision. A stale revision or changed content under the same mutation returns 409. The browser serializes saves, retaining an interrupted operation separately from newer keystrokes.

On conflict, editing does not overwrite the server. The user can load the saved version or explicitly save local content under a new UUID. Two tabs therefore cannot silently replace one another's changes. Reload retries an interrupted save with the same immutable operation.

A temporary `sessionStorage` buffer records unsaved keystrokes and pending operation/send identity synchronously. It is scoped to user/inbox/draft and isolated per tab; records older than 24 hours are removed when read. It is erased after acknowledgment, discard, successful logout, observed session denial or relevant access denial; another account's records are removed on workspace entry. In-flight responses cannot repopulate a buffer after a purge. Mutations verify the fresh authenticated user still matches the composing user before sending private input.

This replaces the earlier proposed IndexedDB buffer with a smaller recovery mechanism suited to this stage: server drafts already provide long-lived and cross-device persistence. Browser storage is not encrypted and must not hold credentials. If storage is blocked, server saving continues and unsaved changes trigger an unload warning. An unacknowledged edit can be lost if the entire tab is closed before saving, or if the tab's recovery storage is unavailable/expired. Closing the composer explicitly waits for saving; normal saved drafts survive both composer closure and page reload. This is not an offline email client.

Transient save failures retry with bounded exponential delays up to 30 seconds; manual retry remains available. Validation/size failures wait for correction or explicit retry. Initial loading failures expose retry without displaying an editable blank replacement. Version conflicts and permission denial stop automatic saving. A denied operation removes private input and the relevant recovery buffer; the backend remains authoritative even before status refresh hides controls.

## Backend and API

[Migration 21](../../backend/db/migrations/00021_mail_drafts.sql) adds `mail_drafts`, with UUID/foreign keys, revision, raw input, optional same-inbox reply reference, state, mutation UUID, outgoing link and timestamps. [Migration 23](../../backend/db/migrations/00023_draft_rich_body.sql) adds the optional rich document described in [formatting](composer-formatting.md). Bounds are 10,000 UTF-8 bytes per recipient input, 998 subject bytes and 48 KiB body bytes. NUL is rejected. A maximum of 100 active drafts per user/inbox bounds creation; existing-operation retries still work at the cap. Tombstones and submitted rows currently have no automatic retention purge.

[The contract](../../api/mail-drafts.yaml), introduced in OpenAPI 0.14.0, provides:

| Method | Route | Behavior |
| --- | --- | --- |
| GET | `/api/v1/inboxes/{id}/drafts` | 50 summaries, descending update time/ID, optional scoped UUID cursor. |
| GET | `/api/v1/inboxes/{id}/drafts/{draft_id}` | Private saved content and linked send outcome. |
| PUT | Same draft route | Versioned create/save with mutation UUID. |
| DELETE | Same draft route | Versioned active-draft discard. |
| POST | Draft route plus `/send` | Atomically submit one saved revision; returns 202. |

List summaries omit body/Cc/Bcc and bound To preview to 240 characters. Draft pagination reflects current updates rather than a frozen reader snapshot; refresh may reorder rows. The PUT JSON envelope allows 512 KiB for escaped combined input; per-field byte limits still apply. Mutations require session/MFA, CSRF and Origin checks. Every operation requires an active inbox and current read-and-send authority; owner scope also applies to administrators. Read-only users cannot inspect another user's draft, including by guessing its UUID. Responses are uncached.

`can_manage_drafts` reflects active inbox/send permission independently of provider readiness. Disconnected providers do not block local drafts. Actual sending still requires a ready supported source and final worker authorization.

## Send reliability and provider boundary

Sending flushes the latest edit first. A single database transaction locks the exact saved revision, creates/reuses the existing immutable outgoing intent with the draft UUID as request key, and links the submitted draft to it. A lost HTTP response can be checked with the original revision; reload retrieves the linked outgoing outcome. The browser does not invent another request UUID or automatically resend an ambiguous provider attempt.

The existing worker distinguishes queued, dispatching, accepted, sent, delivered, rejected and uncertain. Queued/dispatching outcomes are polled. Hostinger acceptance is not recipient delivery. An uncertain remote outcome remains locked and has no resend action. Existing source generation, worker fencing and final grant checks are retained. No new provider API or provider-side draft persistence is needed; no real email was sent during stage 2 verification.

## Implementation locations

- [Draft service](../../backend/internal/mail/drafts.go), [HTTP handlers](../../backend/internal/mail/drafts_handler.go), [outgoing transaction helper](../../backend/internal/mail/outgoing.go).
- [Composer](../../frontend/src/features/mail/composer.tsx), [draft session](../../frontend/src/features/mail/composition/draft-session.ts), [API validation](../../frontend/src/features/mail/composition/draft-api.ts), [private list](../../frontend/src/features/mail/composition/draft-list.tsx).
- [Temporary recovery](../../frontend/src/lib/draft-recovery.ts), [authenticated mutation guard](../../frontend/src/lib/api/auth.ts), [workspace navigation](../../frontend/src/features/mail/mail-workspace.tsx).
- [Go service tests](../../backend/internal/mail/drafts_test.go), [HTTP authority tests](../../backend/internal/mail/handler_test.go), [browser scenarios](../../frontend/e2e/mail-drafts.spec.ts), [dedicated browser config](../../frontend/playwright.drafts.config.ts).

## Verification and remaining limits

[Stage 2 verification](../engineering/testing.md#composition-stage-2-drafts) records actual checks, local migration and remaining device/provider limitations. This stage uses synthetic browser responses and disposable PostgreSQL/Redis; it does not claim a new live Hostinger delivery check. Shared editing, retention cleanup and complete-tab offline recovery remain outside this increment.

## Related notes

- [Mail navigation](mail-navigation.md), [Mail API](mail-api.md), [inbox access](inbox-access.md).
- [Mail data model](../architecture/mail-data-model.md), [frontend](../architecture/frontend.md), [Hostinger](../platform/hostinger-integration.md).
