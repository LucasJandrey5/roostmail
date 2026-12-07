---
title: Personal Inbox Bar
type: subject
status: implemented
tags: [features, inboxes, frontend, preferences]
---

# Personal Inbox Bar

## Behavior

The sidebar circles themselves support drag-and-drop reordering without a separate grip icon. Dropping applies and saves the new personal order immediately. Normal clicks still open the inbox; completed or cancelled drags never activate it or close the mobile drawer. Escape cancels a drag; dropping outside the rail rolls it back. Dragging near a scrollable rail edge scrolls it. Circle gestures use Pointer Events for mouse, pen and touch; surrounding navigation remains scrollable.

Hovering a circle or focusing it with the keyboard reveals its existing address capsule and a 44px Palette button beside the address. On touch, holding a circle for 500ms reveals this control without navigating; a context-menu gesture also opens it. The button opens a native, viewport-bounded color popover. Nine labeled swatches choose Neutral, Blue, Violet, Green, Amber, Rose, Teal, Orange or Slate, with checked state and separate light/dark contrast pairs. Choosing a color immediately updates the circle and saves it. The selected box keeps its outline; unread badges and the reader/search remain unchanged.

Alt+Up/Down/Home/End reorders the focused circle and saves it while preserving focus. A native Position selector in the color popover offers a single-pointer alternative to dragging. No up/down action buttons or dots icon are required. The popover supports Escape and keyboard focus; closing it never selects a different inbox. Interface controls and movement/saving announcements use both catalogs.

Each inline change reads the complete currently accessible list before writing, preserving colors and order on unloaded pages. The in-memory rail keeps its currently visible page count; More accounts reveals the remaining saved snapshot. Concurrent obsolete pagination results cannot replace a saved order. Saves serialize in the mounted rail, abort on unmount and recheck the expected account after CSRF lookup. Failure restores the saved circles/order and provides a localized Retry/Cancel popover; retry reloads the current snapshot. Access failures reload authorization-filtered navigation. Server authority and the existing atomic snapshot resource remain unchanged.

Mail Preferences → **Customize inbox bar** remains an optional batch editor. It also uses the circle as its drag target, without a grip icon. It loads all pages, previews colors/order and retains explicit Save, Cancel and Restore defaults. Space/Enter picks up/drops a circle, arrow/Home/End keys move it and Escape undoes the pending move. This dialog retains native focus containment and focus restoration to Preferences. Its unsaved changes do not affect the sidebar.

Color identifies a box without conveying access, receiving, sending or delivery status. Other application surfaces retain their existing palette. Personalization remains bounded to 1,000 accessible boxes.

## Persistence and authority

[Migration 25](../../backend/db/migrations/00025_inbox_navigation_preferences.sql) adds `inbox_navigation_preferences` keyed by `(user_id, inbox_id)`, with nonnegative position and a constrained color ID. Both foreign keys cascade on deletion. Existing accounts need no reset/backfill.

`PUT /api/v1/inboxes/navigation` accepts exactly `{ "items": [{ "inbox_id": "…", "color": "blue" }] }`. Array order determines position; an empty array deletes the owner's preferences. There is no target-user field. The body is bounded to 128 KiB and 1,000 distinct inboxes. Unsupported colors, duplicate UUIDs (including case aliases), unknown fields and malformed bodies are rejected. More than 1,000 accessible boxes retain normal navigation but cannot open an editable snapshot.

Go requires an active, MFA-ready session and existing exact-Origin/CSRF protection. Every submitted box must be accessible; unknown and inaccessible boxes return the same 404 and roll back the complete save. Per-owner advisory locks serialize replacements. User/inbox share locks preserve authority through commit and serialize with deactivation/assignment changes. Last successful save wins across sessions; there is no cross-device push.

`GET /api/v1/inboxes` includes the owner's optional `color` and applies personal order **before** UUID-cursor pagination. The cursor remains the last inbox UUID; the query resolves its owner-specific position. Saved entries precede unsaved entries; newly accessible boxes remain neutral in UUID order at the end. Authorization hides revoked boxes. Preferences survive temporary revocation and may reappear on regrant unless a later replacement/reset omitted them. Configuration shares this ordered list resource. Order changes during pagination require restarting from page one; the editor does this after saving.

## Implementation

- [List query](../../backend/internal/inboxes/service.go), [save transaction](../../backend/internal/inboxes/navigation.go), [routes](../../backend/internal/inboxes/handler.go), [OpenAPI](../../api/inboxes.yaml).
- [Direct rail and persistence](../../frontend/src/features/mail/inbox-rail.tsx), [shared snapshot helpers](../../frontend/src/features/mail/inbox-navigation.ts).
- [Batch editor](../../frontend/src/features/mail/inbox-navigation-settings.tsx), [editor styles](../../frontend/src/features/mail/inbox-navigation-settings.module.css), [circle colors](../../frontend/src/features/mail/inbox-colors.module.css).
- [Preferences entry](../../frontend/src/features/auth/workspace-preferences.tsx), [circles](../../frontend/src/features/mail/inbox-account.tsx), [rail refresh](../../frontend/src/features/mail/mail-workspace.tsx), [client](../../frontend/src/features/mail/api.ts).
- [Backend checks](../../backend/internal/inboxes/navigation_test.go), [direct-sidebar journeys](../../frontend/e2e/inbox-rail.spec.ts), [batch-editor journeys](../../frontend/e2e/inbox-navigation.spec.ts), [browser configuration](../../frontend/playwright.inbox-navigation.config.ts).

## Verification

Current sidebar checks: [direct customization verification](../engineering/testing.md#direct-inbox-bar-customization). The [original batch-editor evidence](../engineering/testing.md#personal-inbox-bar) remains historical verification.

## Related notes

[Mail navigation](mail-navigation.md), [inbox access](inbox-access.md), [regional preferences](mail-list-dates.md), [data model](../architecture/data-model.md), [HTTP API](../architecture/http-api.md), [frontend](../architecture/frontend.md), [visual identity](../product/visual-identity.md), [local development](../engineering/local-development.md).
