---
title: Mobile Message List Proposals
type: subject
status: implemented
tags: [product, design, mail, mobile, selection]
---

# Mobile Message List Proposals

## Purpose

The owner rejected the permanent mobile checkbox and left-side favorite column and requested three Gmail-inspired mocks before implementation. The [interactive comparison](../../design/mobile-message-list-proposals.html) explores mobile-specific selection and favorite placement. The owner selected option 1, **Clássico**, on 2026-12-05. It is implemented below 760px; [Mail navigation](../features/mail-navigation.md#classic-mobile-list) describes the current behavior. Compacto and Sem avatar remain design history.

## Shared direction

All proposals remove the permanent checkbox column, desktop selection/pagination toolbar and left-side favorite column from the normal mobile list. Stars move to the right beneath the timestamp, independently of the message-opening button. Selection replaces the normal header with a count and contextual Archive, Delete and read controls. The avatar becomes a check only for selected rows. Stars are hidden during selection to keep the interaction unambiguous. Existing neutral light/dark roles, DM Sans and marked gold stars are preserved.

These are RoostMail proposals inspired by documented Gmail interactions, not pixel-exact reproductions. Gmail's Android help documents tapping the sender image to select, holding a message when sender images are off, and stars to the right of the message/subject. It also describes Default, Comfortable and Compact list density. The exact row dimensions, conditional header and alternative compositions below are design proposals.

## Alternatives

| Name | Normal list | Selection |
| --- | --- | --- |
| Clássico | 40px sender image in a 44px target; separate sender, subject and excerpt; approximately 100px rows; timestamp and star on the right. | Tap avatar or hold the message for 500ms. Closest starting point to the Gmail reference. |
| Compacto | Smaller visible sender image inside the same 44px target; sender plus a combined subject/excerpt line; approximately 76px rows. | Same avatar/hold interaction and contextual header; more messages fit at once. |
| Sem avatar | Three text lines use the full left edge; no sender image or selection mark in normal browsing; approximately 96px rows. | Hold the message or choose Select messages from the overflow menu. Check targets appear only during selection. |

Each alternative also provides an explicit Select messages menu entry, avoiding dependence on a timed gesture. A second overflow action selects all visible mock rows. Escape exits selection, menus or the sample reader. The optional host controls preview two selected messages, adjust row height and switch between the English-default fixture catalog and Brazilian Portuguese. Initial Portuguese matches the owner's working interface.

## Selected implementation

Clássico uses 100px rows, a 40px sender avatar inside a 44px native selection target, three separate text lines, and a timestamp above the independent right-side star. The native checkbox is visually transparent; its selected avatar becomes a check. There is no permanent square checkbox or left favorite column. Read-only favorite indicators and marked gold stars retain their existing meaning. The list mounts one sender-avatar instance per visible row.

Tapping the avatar or holding the message for 500ms starts selection. Movement beyond 10px, pointer cancellation, navigation and unmount cancel the timer; releasing a successful hold does not open the message. The overflow menu also offers Select messages and existing page-scoped filters. In selection mode, message taps toggle selection, stars hide, and a contextual header replaces the search/header area with Back, count and authorized placement/read actions. Escape exits and restores focus. Shared reading presents one action: Mark as read if any selected row is unread, otherwise Mark as unread. A completed reading action restores focus to the current visible read action.

Refresh and confirmed folder-wide mark-all-read are available from the overflow menu. The latter retains its all-pages/shared scope and search/selection restrictions. Multi-page results place pagination below the list; single-page and empty results omit it. Selection itself makes no mail mutation or body request. Existing Go permission checks, shared-state operations, snapshot/pagination behavior and desktop presentation remain unchanged. [Implementation verification](../engineering/testing.md#classic-mobile-message-list) records browser, native-touch and static checks separately from the prototype evidence below.

## Prototype boundary

The comparison uses five synthetic messages. Favorite changes, search, selection, sample reading, archive/delete/read feedback and Undo are local to the mock. Normal message taps open the sample reader; taps during selection toggle selection instead. Pointer movement beyond 10px cancels the hold timer. The header's navigation button demonstrates local feedback only. There are no application API calls, clipboard operations, provider sends or persistent mail mutations. The mocks do not establish permission, shared-state or reader behavior for implementation.

The source fragment can be wrapped with the installed visualization renderer. A temporary loopback-only preview is served on port 3125 while its server runs, separately from the application.

## Prototype verification

On 2026-12-05, all 12 synthetic Chromium scenarios passed: three alternatives at host widths 736px and 320px, each in light/dark themes. Checks covered no permanent checkboxes, right-side independent 44px favorite targets, avatar visibility, local starring, avatar/500ms-hold selection, multi-selection, conditional header/star hiding, archive/Undo, explicit selection/select-all, search filtering, sample-reader opening/return, stable carousel height and viewport containment. No runtime errors occurred. Normal and selected states produced 24 captures under the ignored `.cache/mobile-message-list-preview/` directory; representative classic/compact/no-avatar and selected captures were visually inspected. A bounded confirmation retained the existing unread/gold palette and corrected a generic control-color reset so resting stars remain muted.

The mechanical UI detector returned no findings. Fragment JavaScript syntax, literal fragment markup, file size, changed-note whitespace and all 125 relative file/heading links across the affected notes were checked. No application source, catalog, backend, API, dependency, permission or stored mail changed. Application test suites/production builds, real provider traffic, physical touch devices, other browser engines and full assistive-technology verification were not run for these proposal-only mocks.

## Related notes

- [Product index](index.md)
- [Mail navigation](../features/mail-navigation.md)
- [Shared favorites](../features/mail-favorites.md)
- [Message-list row actions](../features/mail-row-actions.md)
- [Sender-avatar proposals](message-list-avatar-proposals.md)

## Sources

- The owner's mobile feedback defines the requested scope and the requirement to choose before implementation.
- [Gmail settings for Android](https://support.google.com/mail/answer/6562?co=GENIE.Platform%3DAndroid&hl=en): sender-image selection, touch-and-hold alternative and conversation-list density; checked 2026-12-05.
- [Star emails in Gmail for Android](https://support.google.com/mail/answer/5904?co=GENIE.Platform%3DAndroid&hl=en): favorite action to the right of the message/subject; checked 2026-12-05.
