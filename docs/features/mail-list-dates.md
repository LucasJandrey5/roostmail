---
title: Message List Dates and Regional Format
type: subject
status: implemented
tags: [features, email, frontend, localization]
---

# Message List Dates and Regional Format

## Behavior

Conversation rows format `last_activity_at` using the browser's local calendar and the signed-in user's regional preference. Today shows only time; other days of the current year show day/month; other years include the year. Future timestamps follow the same calendar rule. Storage, API timestamps and the HTML `datetime` attribute remain UTC instants. The reader, account/audit dates, sorting and search date filters retain their existing behavior.

| Preference | Today | Current year | Other years |
| --- | --- | --- | --- |
| Brazil (`pt-BR`) | `14:30` | `05/12` | `05/12/2025` |
| United States (`en-US`) | `2:30 PM` | `12/05` | `12/05/2025` |

Mail preferences includes a labeled native Regional format selector with examples. Labels follow the interface language; the region stays independent. New and existing accounts default to United States. Region chooses date order and 12/24-hour presentation; it never chooses a time zone.

Selecting a format immediately updates mounted rows while saving to the account. The control prevents duplicate saves. Failure restores the previous format and shows localized feedback. A failed initial load shows a retry and disables editing; rows use the United States fallback until loading succeeds. No preference enters a shared browser cookie or local storage. Reloading or signing in on another browser reads the account's saved value. Other open sessions read changes on their next workspace mount; this feature does not add cross-device push.

One calendar timer per mounted result list schedules the next local midnight, including 23/25-hour daylight-saving days. A one-minute recheck detects clock/time-zone changes. Visibility restoration and window focus immediately recompute the calendar after suspended/background tabs. Year changes use the same midnight path. Neither rollover nor preference changes reloads mail, opens bodies, changes selection, or replaces reader/search snapshots.

Existing row metadata and hover/focus/pending action layers remain intact. Dates retain tabular numerals, nowrap, responsive placement, unread styling and stable row height in Rows and Side by side layouts.

## Persistence and authority

[Migration 22](../../backend/db/migrations/00022_regional_format.sql) adds `users.regional_format`, defaulting to `en-US` with a database check limiting values to `en-US` and `pt-BR`. It is incremental without data resets or timestamp rewrites.

`GET /api/v1/auth/preferences` reads the current user's preference. `PUT` accepts exactly `{ "regional_format": "pt-BR" }` or its United States equivalent and returns the persisted object. Go requires an active, MFA-ready session; PUT uses the existing exact-Origin/CSRF protection. Requests cannot select a user ID. Administrators and members can only edit themselves through this route. Responses are uncached. The client guards the actor again after CSRF lookup and cancels requests when its user-keyed authenticated workspace unmounts.

## Implementation

- [Backend resource](../../backend/internal/auth/preferences.go), [routes](../../backend/internal/auth/handler.go), [OpenAPI resource](../../api/user-preferences.yaml) and [generated contract](../../frontend/src/lib/api/schema.d.ts).
- [Preference provider and selector](../../frontend/src/features/auth/regional-preference.tsx), [authenticated owner boundary](../../frontend/src/features/auth/auth-gate.tsx) and [preferences panel](../../frontend/src/features/auth/workspace-preferences.tsx).
- [Formatter and midnight calculation](../../frontend/src/features/mail/message-date.ts), [calendar hook](../../frontend/src/features/mail/use-message-date.ts) and [list integration](../../frontend/src/features/mail/mail-workspace.tsx).
- [Formatter tests](../../frontend/tests/message-date.test.mjs), [browser checks](../../frontend/e2e/mail-dates.spec.ts) and [account integration](../../backend/internal/auth/preferences_integration_test.go).

## Verification

Executed checks and remaining limits are recorded in [testing](../engineering/testing.md#message-list-regional-dates).

## Related notes

[Internationalization](../architecture/internationalization.md), [row actions](mail-row-actions.md), [Mail navigation](mail-navigation.md), [HTTP API](../architecture/http-api.md), [data model](../architecture/data-model.md) and [local development](../engineering/local-development.md).
