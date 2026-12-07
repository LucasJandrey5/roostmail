---
title: Personal Inbox Bar
type: subject
status: implemented
tags: [features, inboxes, frontend, preferences]
---

# Personal Inbox Bar

## Behavior

Mail preferences contains **Customize inbox bar**. Administrators and members, including read-only members, can choose a circle color for each accessible inbox and reorder boxes by dragging handles. The editor loads every page before allowing edits, so later boxes can move to the beginning. Its native dialog previews circles and order. Save applies the snapshot, Cancel discards it, and Restore defaults previews neutral circles and original UUID order until explicitly saved.

The palette contains Neutral plus Blue, Violet, Green, Amber, Rose, Teal, Orange and Slate. Colored initials retain light/dark contrast pairs; selection retains its external outline. Shared unread badges, full accessible identities and address capsules keep their meaning. Color identifies a box without conveying access or delivery status. Other application surfaces retain their palette.

Pointer Events support mouse, pen and touch on 44px handles. Only handles disable touch scrolling; the list scrolls normally elsewhere and dragging near its edges scrolls it. Selecting one handle and then a destination handle provides a single-pointer alternative without drag gestures or up/down buttons. Space/Enter picks up/drops a row, Up/Down/Home/End moves it, and Escape restores its preceding order. A second Escape closes the editor. Native modal focus containment and restoration to Preferences supplement localized movement announcements. Both catalogs include all controls and colors.

Saving disables editing and dismissal until completion. Save failures retain the draft for retry and leave the rail intact. Initial failures offer reload and disable saving. Observed account/access denial clears editable identities and requires a fresh load. Requests abort on unmount; mutations recheck the expected account after CSRF lookup. Success refreshes only accounts, retaining the selected inbox, URL, reader, search and mail state. Obsolete account-page responses cannot restore the old order.

## Persistence and authority

[Migration 25](../../backend/db/migrations/00025_inbox_navigation_preferences.sql) adds `inbox_navigation_preferences` keyed by `(user_id, inbox_id)`, with nonnegative position and a constrained color ID. Both foreign keys cascade on deletion. Existing accounts need no reset/backfill.

`PUT /api/v1/inboxes/navigation` accepts exactly `{ "items": [{ "inbox_id": "…", "color": "blue" }] }`. Array order determines position; an empty array deletes the owner's preferences. There is no target-user field. The body is bounded to 128 KiB and 1,000 distinct inboxes. Unsupported colors, duplicate UUIDs (including case aliases), unknown fields and malformed bodies are rejected. More than 1,000 accessible boxes retain normal navigation but cannot open an editable snapshot.

Go requires an active, MFA-ready session and existing exact-Origin/CSRF protection. Every submitted box must be accessible; unknown and inaccessible boxes return the same 404 and roll back the complete save. Per-owner advisory locks serialize replacements. User/inbox share locks preserve authority through commit and serialize with deactivation/assignment changes. Last successful save wins across sessions; there is no cross-device push.

`GET /api/v1/inboxes` includes the owner's optional `color` and applies personal order **before** UUID-cursor pagination. The cursor remains the last inbox UUID; the query resolves its owner-specific position. Saved entries precede unsaved entries; newly accessible boxes remain neutral in UUID order at the end. Authorization hides revoked boxes. Preferences survive temporary revocation and may reappear on regrant unless a later replacement/reset omitted them. Configuration shares this ordered list resource. Order changes during pagination require restarting from page one; the editor does this after saving.

## Implementation

- [List query](../../backend/internal/inboxes/service.go), [save transaction](../../backend/internal/inboxes/navigation.go), [routes](../../backend/internal/inboxes/handler.go), [OpenAPI](../../api/inboxes.yaml).
- [Editor](../../frontend/src/features/mail/inbox-navigation-settings.tsx), [editor styles](../../frontend/src/features/mail/inbox-navigation-settings.module.css), [circle colors](../../frontend/src/features/mail/inbox-colors.module.css).
- [Preferences entry](../../frontend/src/features/auth/workspace-preferences.tsx), [circles](../../frontend/src/features/mail/inbox-account.tsx), [rail refresh](../../frontend/src/features/mail/mail-workspace.tsx), [client](../../frontend/src/features/mail/api.ts).
- [Backend checks](../../backend/internal/inboxes/navigation_test.go), [browser journeys](../../frontend/e2e/inbox-navigation.spec.ts), [browser configuration](../../frontend/playwright.inbox-navigation.config.ts).

## Verification

Executed checks and limits: [testing](../engineering/testing.md#personal-inbox-bar).

## Related notes

[Mail navigation](mail-navigation.md), [inbox access](inbox-access.md), [regional preferences](mail-list-dates.md), [data model](../architecture/data-model.md), [HTTP API](../architecture/http-api.md), [frontend](../architecture/frontend.md), [visual identity](../product/visual-identity.md), [local development](../engineering/local-development.md).
