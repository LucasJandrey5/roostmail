---
title: Composer Window
type: subject
status: implemented
tags: [features, mail, composition, interface]
---

# Composer Window

## Purpose and scope

Composition stage 3 replaces the conversation-area form with a single floating composer while retaining [private drafts](mail-drafts.md), the safe reader and the existing visual identity. The owner authorized this next step after stage 2. The implemented behavior below is part of this increment; [stage 4 formatting](composer-formatting.md) now adds rich editing and persistence; [stage 5](composer-attachments.md) now adds uploads. Scheduling is excluded.

## Window and background behavior

On desktop, Compose opens a bottom-right nonmodal window over the current Mail view. The list, reader, search and navigation remain mounted and usable. Opening Compose again focuses/restores the existing window instead of replacing its contents. Opening a different draft or starting a reply first saves the current draft; a failure/conflict keeps the current window available for recovery.

The header shows the subject or Compose/Reply, with Minimize, Expand/Restore size and Save and close controls. The minimized strip shows the title and current save/submission status, with separate Resume and Close actions. Minimizing closes only the visual native dialog: the draft session and fields stay mounted, autosave continues, and restoration retains content and the last editable focus, including the rich body added in stage 4. Escape minimizes the composer; Escape inside a discard/sender confirmation dismisses only that confirmation. Outside clicks do not discard or close composition. [Pending attachments](composer-attachments.md) keep close/replacement/sender changes blocked until completed or removed; minimizing continues uploading.

Expanded desktop composition uses a centered native modal dialog. Mobile (up to 759px) uses the full viewport and omits the redundant expand action. Modal background content is inert, Tab/Shift+Tab wrap inside the composer, and closing/minimizing restores a usable opener or the list heading. The docked desktop window allows background focus. Native confirmation dialogs protect discard and sender changes, initially focusing Cancel.

The header/footer occupy separate fixed flex rows; only the content area scrolls. Inputs use 16px on coarse pointers, with at least 44px action targets, safe-area padding and localized labels. Mobile sizing follows `visualViewport` height/offset when available, with a dynamic-viewport fallback. This accommodates a reduced editing viewport without placing the footer over the message. Physical keyboards/mobile browser chrome remain a separate device-validation limit.

Save and close waits for the existing draft acknowledgment. Failure leaves/restores the window and exposes retry; closing never means discard. Successful provider submission retains the accepted/uncertain distinction. The minimized state exposes access loss, and current sender permission/status is refreshed while visible, independently of the background inbox. Denial clears private input/recovery and disables further drafting/sending.

## Submission feedback

Sending replaces the editing fields with a focused status presentation containing a loading indicator, localized heading, explanation and a summary of From, To, subject and attachment count. The footer disables submission while the request is pending. The existing session retains message content and immutable submission identity; a failed request restores the editable or submission-check recovery view as appropriate.

Queued and dispatching states remain busy while existing polling follows the same outgoing intent. Accepted, observed Sent, delivered, uncertain and rejected results use distinct headings and check/attention icons. Provider acceptance still explicitly states that recipient delivery is unconfirmed. Uncertain outcomes keep the no-automatic-resend instruction; rejected outcomes retain Save as a new draft. Submitted states offer Close in the footer. Reduced motion disables spinner rotation, and light/dark, keyboard focus and narrow-screen wrapping use existing design roles.

## Fields and sender selection

The compact form contains From, To, optional Cc/Bcc, Subject and the [formatted message body](composer-formatting.md). Cc/Bcc buttons reveal their fields and move focus there; saved nonempty fields reopen automatically. Bcc is absent from list summaries and navigation URLs.

From lists loaded active inboxes with send assignments, including the current authorized inbox. A Load more sender inboxes action consumes the existing paginated account list. Provider disconnection does not remove a send-authorized inbox from drafting; actual sending still requires readiness. Backend draft/save/send authorization remains authoritative for stale assignments and manipulated controls.

Changing sender requires explicit confirmation. For a saved/nonempty draft, the source is saved first, then the same content is saved as a new private draft in the selected inbox. The original remains available in its original inbox; this is a copy, not an atomic cross-inbox move. The UI states this before confirmation. A response lost during the copy can be retried with the same destination UUID/mutation/content, avoiding another copy. A denied/failed target save keeps the original and the confirmation error. An unconfirmed destination copy can remain in that inbox if the operation is abandoned after its response was lost. An untouched blank composer can change sender without creating either server row.

Replies retain their original inbox and local reply reference; From is disabled with an explanation. Sending a response from another inbox as a new independent message is not introduced by this stage. Submitted/conflicted drafts cannot change sender.

## Identity, persistence and navigation

`?draft=<uuid>&draft_inbox=<uuid>` identifies the active window independently of the background `inbox`, folder and thread. Old `?inbox=<uuid>&draft=<uuid>` links adopt that inbox as the explicit draft scope. Folder/inbox navigation retains composition; the private Drafts view remains scoped to the selected background inbox. Closing clears only window parameters, preserving that background view. The private Drafts list refreshes at window identity/open/close transitions so acknowledged new content, copies and discards can be resumed without a page reload. Content and recipient input never enter URLs.

A page reload opens the identified draft in normal desktop/full-mobile presentation and loads its saved/local recovery state; minimized/expanded presentation itself is intentionally not persisted. The [stage-2 recovery limits](mail-drafts.md#persistence-concurrency-and-local-recovery) remain: PostgreSQL is authoritative, temporary pending keystrokes use per-tab session storage, and unsaved full-tab closure can lose unacknowledged data.

No new API, database migration, dependency or provider call is needed. From uses the existing authorized inbox/status APIs and private draft PUT; sending reuses atomic saved-revision submission. Navigation after a component is disposed cannot reopen an old window or close a newer draft in response to an obsolete asynchronous action.

## Implementation locations

- [Window and focus lifecycle](../../frontend/src/features/mail/composition/composer-window.tsx).
- [Submission presentation](../../frontend/src/features/mail/composition/submission-status.tsx).
- [Composition controls, source checks and sender copy](../../frontend/src/features/mail/composer.tsx), [styles](../../frontend/src/features/mail/composer.module.css).
- [Workspace host](../../frontend/src/features/mail/mail-workspace.tsx), [navigation](../../frontend/src/features/mail/api.ts), [draft session](../../frontend/src/features/mail/composition/draft-session.ts).
- [Browser scenarios](../../frontend/e2e/mail-composer-window.spec.ts), [combined config](../../frontend/playwright.composer-window.config.ts).

## Verification and limits

See [composition stage 3 verification](../engineering/testing.md#composition-stage-3-window) for executed checks, captures and remaining device/accessibility limitations. The tests use synthetic API responses and no real email sends. The later [card and submission feedback checks](../engineering/testing.md#composer-cards-and-submission-feedback) cover the status presentation, outgoing-state transitions and narrow attachment layout. [Stage 4](composer-formatting.md) now integrates the opt-in proof's editor with production persistence and server rendering; its own verification is recorded separately.

## Related notes

- [Private drafts](mail-drafts.md), [mail navigation](mail-navigation.md), [inbox access](inbox-access.md).
- [Frontend](../architecture/frontend.md), [internationalization](../architecture/internationalization.md), [local development](../engineering/local-development.md).
