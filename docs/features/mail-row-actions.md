---
title: Message List Row Actions
type: subject
status: implemented
tags: [features, email, frontend, accessibility]
---

# Message List Row Actions

## Behavior

The owner requested Gmail-like actions on the right of each conversation row. At desktop widths (760px and above) on hover-capable pointers, hovering anywhere in a row replaces its trailing message/attachment indicators and date/time with Delete, Archive and a read/unread envelope, in that order. The envelope offers Mark as read when the conversation has unread inbound mail, otherwise Mark as unread. Leaving the row restores the metadata.

Keyboard focus reveals the same group. The group remains visible during its pending request. The metadata is visually hidden with opacity and remains part of the conversation's accessible text. Hover alone never reads, selects, opens or mutates mail. Row height remains stable. Compact rows reserve text space and truncate the subject/preview beside revealed controls, rather than drawing buttons over their letters. Independent native buttons are siblings of the conversation-opening button, with localized names and visible keyboard focus; there are no nested buttons.

Below 760px, the [Classic mobile list](mail-navigation.md#classic-mobile-list) omits inline row actions. Avatar taps, a 500ms hold or Select messages enter a contextual selection toolbar; the reader retains its actions. Desktop touch-capable devices keep checkbox/reader access and keyboard-revealed row controls. Coarse-pointer controls retain 44px targets. Both layouts, search, themes and catalogs share the relevant responsive behavior.

[Regional dates](mail-list-dates.md) update only the timestamp text using the account's region and browser's calendar. The existing metadata/action visibility layers and stable row geometry remain unchanged at preference changes and midnight/year rollover.

## Actions, permissions and recovery

Every action targets only that row's underlying conversation, including search results; search read changes include its nonmatching messages, as in the selected-row toolbar.

Delete uses [shared Trash](mail-trash.md). Inbox rows offer Archive; archived or trashed rows offer Move to Inbox. Spam omits Archive/Move to Inbox and Trash omits Delete, matching the supported placement transitions. Shared organization requires the independent active-inbox `can_change_shared_state` capability. Read-only members receive only their authorized read/unread action; the backend remains authoritative for every request.

The envelope reuses the existing [shared reading](shared-mail-reading.md) handler. It waits for server confirmation before changing the row indicator/action. It preserves current selection and never opens a body. Marking the already-open conversation unread retains the existing automatic-reading pause; a different row's action preserves the open reader snapshot.

Delete/Archive use explicit desired placement through the existing authenticated client, with cancellation, a final URL check after CSRF retrieval and guarded response handling. Pending controls block duplicate submissions. Placement success follows existing first-page/count refresh and affected-reader behavior. Keyboard focus returns to the first remaining row, or to the list heading when empty. A placement failure retains rows and exposes a subject-scoped retry in the list; shared-read failures retain the existing read retry. Authority failures clear private mail. Aborting a response cannot undo an already committed action.

## Implementation and verification

- [RowActions](../../frontend/src/features/mail/row-actions.tsx), [workspace state/integration](../../frontend/src/features/mail/mail-workspace.tsx), [scoped styles](../../frontend/src/features/mail/mail.module.css) and [typed client](../../frontend/src/features/mail/api.ts).
- [Row-action browser fixtures](../../frontend/e2e/mail-row-actions.spec.ts) and [shared-reading regressions](../../frontend/e2e/mail-shared-reading.spec.ts).
- Executed checks and limits: [original row-action verification](../engineering/testing.md#message-list-row-actions) and [Classic mobile verification](../engineering/testing.md#classic-mobile-message-list). Mobile-specific [fixtures](../../frontend/e2e/mail-mobile-list.spec.ts) replace desktop hover assertions on the mobile project.

No API, authorization policy, backend, migration, dependency or provider behavior changes. The existing archive, Trash, reading and search contracts remain accurate.

## Related notes

[Mail navigation](mail-navigation.md), [shared reading](shared-mail-reading.md), [archive](mail-archive.md), [Trash](mail-trash.md), [frontend](../architecture/frontend.md) and [Mail API](mail-api.md).
