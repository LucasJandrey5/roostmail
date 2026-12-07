---
title: Inbox Access
type: subject
status: implemented
tags:
  - features
  - permissions
---

# Inbox Access

## Purpose

Administrators configure inboxes and grant individual members read-only or read-and-send access. Active administrators automatically access every inbox. These choices are recorded in [inbox permissions](../decisions/inbox-permissions.md).

## Implemented behavior

- Create local inbox configuration inside the details of an available Resend connection, with a name and one primary email address. Hostinger connection details instead provide a short guide to creating mailboxes in Hostinger; automatic discovery creates their local inboxes. The connection is required and cannot be changed through inbox settings. Edit the name/address and deactivate or reactivate the inbox; creation and address updates are transactional.
- List and open inbox summaries. Members see only assigned active inboxes. Administrators see all inboxes, including inactive ones.
- Grant, change, and remove member assignments. Administrators have implicit full access and do not receive membership rows. New assignments require an active member.
- Read access always accompanies membership. `can_send` distinguishes read-only from read-and-send. Sending is disallowed for every role on an inactive inbox.
- Deactivation preserves assignments. Reactivating an account or inbox restores those assignments; deleting an assignment revokes it until explicitly granted again.
- Audit grants, changes, and removals with actor, target user, inbox, time, previous level, and new level. Commit each event with its assignment change. Repeated identical operations do not duplicate events. No automated retention cleanup or audit viewer is implemented.

[Shared inbox favorites](mail-favorites.md) follow the accepted shared-organization policy: all readers may consult them; administrators and read-and-send members may change them only while the inbox is active. `can_change_shared_state` is distinct from provider sending readiness.

[Shared inbox reading](shared-mail-reading.md) is a separate exception: every authorized reader, including read-only members, may change the common read/unread marker. It grants no sending, favorite or folder authority.

This area owns local inbox configuration and permissions. [The message reader](mail-reader.md) and local search remain implemented; [Hostinger](../platform/hostinger-integration.md) now supplies provider mail discovery/history/receiving/sending independently, with synthetic verification and pending live checks. The old connection-level migration dialog and Resend provisioning/import endpoints were removed. The exported `InboxAccess` and `InboxSettings` editors remain used by local inbox settings.

[The common connection foundation](../architecture/provider-connections.md) maps authoritative adapter discoveries to local inboxes without duplicating addresses or changing memberships. Its bound-address database guard still makes the address read-only in settings. No public unlink/rebind action exists in this baseline; a conflicting provider owner is rejected. `can_send` remains an authorization grant, not a claim that a provider send capability is implemented or ready.

## Address rules

Configured addresses are trimmed, ASCII, and case-insensitive throughout the installation. Both local part and domain are stored lowercase. Dot-atom local parts and DNS-style domains with at least two labels are supported; quoted local parts, Unicode addresses, display names, and domain literals are rejected. Dots and plus suffixes remain significant. No provider-specific alias equivalence is inferred.

An address is unique across active and inactive inboxes. Deactivation keeps the address reserved. The current schema has exactly one address row per inbox; additional addresses require a later migration and UI extension. Configuring an address is not domain verification or provider sender authorization. Future receiving and sender-selection paths must apply this documented normalization and verify provider configuration.

## Authorization boundary

Go's authentication middleware resolves the live session, active user, and role, and validates CSRF/origin for mutations. The inbox service checks current user and membership state in PostgreSQL. Administrative transactions recheck the administrator and hold the relevant user/inbox locks through commit. Membership mutations serialize per inbox so concurrent updates produce a consistent audit sequence.

`Service.Authorize` accepts the actor identifier, inbox identifier, and `Read` or `Send` capability. It does not trust cached assignments or caller-provided roles. The mail service repeats current authority checks within query snapshots and holds authority rows for personal-state mutations. Message and attachment metadata IDs are constrained to that local inbox/thread. [Mail runtime tests](../engineering/testing.md#mail-runtime-verification) cover this boundary. [Queued Hostinger sends](../../backend/internal/mail/outgoing.go) recheck current authority at claim and immediately before submission; revoked/read-only/inactive grants reject dispatch.

Responses use `Cache-Control: no-store`. Missing or expired authentication returns 401; member attempts at administrative endpoints return 403. Member reads use the same 404 for unknown and inaccessible inboxes. Validation errors are 400, duplicate addresses 409, and dependency failures safe 503 responses without query details.

## API and data

The [inbox OpenAPI fragment](../../api/inboxes.yaml) is referenced by the [root contract](../../api/openapi.yaml). Regenerate frontend types with `pnpm --dir frontend generate:api` after either changes.

| Method and path | Purpose |
| --- | --- |
| `GET /api/v1/inboxes` | List accessible inboxes and effective send capability. |
| `GET /api/v1/inboxes/{id}` | Read an accessible inbox summary. |
| `GET /api/v1/admin/inboxes` | List all inboxes for administration. |
| `POST /api/v1/admin/inboxes` | Create an inbox and its address atomically under the required `connection_id`. |
| `GET /api/v1/admin/inboxes/{id}` | Read inbox configuration. |
| `PATCH /api/v1/admin/inboxes/{id}` | Change name, address, or active state. |
| `GET /api/v1/admin/inboxes/{id}/members` | List explicit assignments, including inactive members. |
| `PUT /api/v1/admin/inboxes/{id}/members/{user_id}` | Grant or replace an active member's `can_send` flag. |
| `DELETE /api/v1/admin/inboxes/{id}/members/{user_id}` | Remove an assignment idempotently. |

List responses contain `items` and optional `next_cursor`. Keyset pagination defaults to 50 rows and accepts 1–100. The owner's [personal inbox order and colors](inbox-navigation-preferences.md) precede the UUID tie-breaker; the cursor remains an inbox UUID and never grants access. `PUT /api/v1/inboxes/navigation` replaces only the session owner's ordered colors after rechecking every submitted inbox, granting no shared-mail or sending authority.

The [migration](../../backend/db/migrations/00003_inboxes.sql) creates `inboxes`, `inbox_addresses`, `inbox_memberships`, and `inbox_access_events`. Foreign keys reuse the authentication user UUID; unique constraints enforce address and inbox/user uniqueness. Permanent deletion is not exposed.

## Interface and implementation locations

- [Go handlers](../../backend/internal/inboxes/handler.go), [service and policy](../../backend/internal/inboxes/service.go), and [input validation](../../backend/internal/inboxes/types.go).
- [Shared authentication protection](../../backend/internal/auth/feature.go) and [API registration](../../backend/internal/app/api.go).
- [Inbox interface](../../frontend/src/features/inboxes/inbox-workspace.tsx) and [styles](../../frontend/src/features/inboxes/inboxes.module.css), integrated into the [authenticated workspace](../../frontend/src/features/auth/workspace.tsx).

Local inbox creation is available to administrators only inside Resend details at `/settings?connection=<id>`. Hostinger details link from the Mailboxes tab to a dedicated external-creation guide and manual discovery page. The administrator landing page lists connections only. At the owner’s request on 2026-12-07, `/settings` unifies inbox administration and provider connections under the single Inboxes navigation entry. Administrators see saved connections without a duplicate standalone inbox list; members retain their assigned inbox list. Existing Hostinger mailbox identities link to the corresponding local inbox detail, preserving the connection and unrelated query parameters. Back to connection returns to that connection; direct inbox URLs remain supported. Connection load failures offer Retry. Selecting a connection opens `/settings?connection=<id>` with the existing credential and provider-detail controls; Back to inboxes returns to the connection selector and restores the originating link’s focus. Legacy `/settings/connections` URLs redirect with their query parameters intact. Connection navigation preserves unrelated query parameters. The Go authorization and credential operations are unchanged. Both Mail settings entry points and the Inboxes section open the list without inheriting the selected Mail inbox or a previously opened configuration detail. Clicking Inboxes while already viewing a detail also returns to the list. A selected inbox has Overview, Settings, and Access sections for administrators; members see the summary and their effective access. `/settings?inbox=<id>` supports explicitly opening a specific inbox and browser back navigation. Read-only users have no sending controls. Input survives failed saves, errors are focused, and removal uses an inline confirmation. Navigation focuses the destination heading; completed access changes focus their confirmation, and removal confirmation/cancellation preserves keyboard position. Existing typography, themes and responsive navigation are preserved. The overview uses the owner-requested semantic status colors described below.

### Status overview

The Overview tab queries the authorized local `mail-status` endpoint instead of the former static “ready for email connection” placeholder, which incorrectly appeared for connected mailboxes. [InboxOverview](../../frontend/src/features/inboxes/inbox-overview.tsx) and its [scoped stylesheet](../../frontend/src/features/inboxes/overview.module.css) show:

- A prominent actual connection state, with inactive inboxes explicitly identified.
- Independent receiving and sending states. Green checks indicate connected/ready/complete; red error icons indicate failure/unavailability/restriction; amber clock/refresh icons indicate pending/running/delayed/paused work. Unbound/unimplemented stages remain neutral. Text and icon shape accompany color. Valid credentials never imply receiving or sending success; pending Hostinger sending remains unverified.
- Exact local message counts: total, current user's unread inbound messages, received messages and sent copies across every folder, including spam/trash. Unknown counts display a dash. Counts reflect stored history rather than a guaranteed provider total; sent copies do not establish delivery.
- A separately labeled conversation table by folder. Sent is an overlapping view, so folder totals are never summed into a message total.
- History state/coverage, observed Hostinger scan progress and last successful receiving scan; callback fallback remains visible alongside working polling.
- Current access, the administrator's Manage access action and a link to Mail.

Status revalidates every 30 seconds while visible, on window focus/visibility return, and through Refresh. Unmount aborts requests; refresh failure clears the displayed status and counts and offers retry. English and Brazilian Portuguese, light/dark themes and single-column narrow layouts are supported. The scoped semantic palette is an explicit owner-requested exception to the original neutral feedback rule; shared navigation and other surfaces retain their existing palette.

Detail data revalidates on window focus and every 30 seconds while visible; a denied or failed refresh clears the summary. Server revocation is immediate on the next request, while already-rendered browser data cannot be recalled. The access picker reuses the user API's current 500-account limit and displays that limit when reached. Inbox and membership API pagination are independent of this picker limit.

List rows and detail headers show the inbox name, with the address underneath only when it differs from the name (ignoring surrounding name whitespace and case). Hostinger discovery initially uses the address as the inbox name, so those inboxes display one identity line until renamed. Stored names and addresses remain unchanged.

## Private drafting authority

[Private drafts](mail-drafts.md) require a current read-and-send assignment (or administrator authority) and an active inbox for every operation. Another user’s drafts remain inaccessible even to administrators; the authenticated actor supplies owner identity. `can_manage_drafts` is independent of provider readiness, so disconnected boxes can still save local drafts. The backend rechecks grants at save, load, list, discard and submission; the worker retains its final send check. Read-only assignments expose no draft controls.

## Interface language

[Internationalization](../architecture/internationalization.md) covers inbox configuration, assignments, permissions, confirmations, and validation in English and Brazilian Portuguese. Language changes preserve the selected inbox/query, access tab, unsaved input, and structured feedback. Go checks and stored inbox names/addresses are unchanged.

## Verification

The connection selector and mailbox detail links are covered by [focused browser journeys](../../frontend/e2e/unified-inboxes.spec.ts) for the absence of duplicate administrator inbox rows, correct inbox/connection ownership, keyboard navigation, query/focus retention, independent Details disclosures, retry, member restrictions and Portuguese dark 320px layout. Executed results and limits are recorded in [testing](../engineering/testing.md#unified-inbox-and-connection-settings).

The same-day identity display fix passed TypeScript, scoped ESLint and the interface detector. Ad hoc Chromium checks and reviewed captures covered desktop/light and 320px mobile/dark with synthetic inboxes: identical names/addresses appear once in list rows and detail headers, case/whitespace variants suppress the secondary address, distinct names retain it, and neither viewport overflows. Stored data and provider operations were unchanged; live provider behavior was not retested.

On 2026-12-04, the configuration navigation fix passed all ten desktop/mobile [route browser cases](../../frontend/e2e/workspace-routes.spec.ts), including the account-rail entry, returning from a selected detail, switching sections, unrelated query preservation and browser Back. The focused two-case rerun captured the default list in both viewport classes; both captures were reviewed without horizontal overflow. TypeScript, ESLint and the production build passed, and the scoped interface detector reported no findings. These checks use synthetic local API responses and do not exercise live provider mail.

The PostgreSQL and HTTP checks in [inboxes_test.go](../../backend/internal/inboxes/inboxes_test.go) cover cross-inbox isolation, read-versus-send capabilities, administrator access without membership, inactive users/inboxes, reactivation, revocation, duplicate-address rollback, pagination, concurrent identical grants, audit ordering/atomicity, real sessions, CSRF rejection, administrative restrictions, invalid inputs, and session expiry. They use disposable schemas selected by `INBOX_TEST_DATABASE_URL` and an isolated Redis selected by `INBOX_TEST_REDIS_URL`; ordinary Go checks skip integration cases when these variables are absent.

[Browser journeys](../../frontend/e2e/inboxes.spec.ts) are opt-in with `INBOX_E2E=1` and an explicit `APP_URL` pointing at a disposable installation. They create synthetic accounts/inboxes and exercise real administrator/member sessions on desktop and mobile. Do not run these against the normal development or production installation.

On 2026-12-02, `make check`, real PostgreSQL/HTTP integration tests, and all 12 isolated desktop/mobile browser cases passed. Frontend lint and production build passed again after the keyboard-focus corrections; the repeated browser run includes explicit focus assertions. Desktop/mobile light/dark captures were reviewed, and the reviewer scored all named corrections resolved. Results and remaining limits are recorded in [testing](../engineering/testing.md). Email sends, cross-message/attachment access, provider integration, production deployment, and audit retention are outside these checks.

## Related notes

- [Data model](../architecture/data-model.md)
- [Authentication](../platform/authentication.md)
- [Roadmap](../product/roadmap.md)

## Sources

[OWASP Authorization Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html), consulted on 2026-12-02, supports deny-by-default access, checks on every request, and authorization tests. Product permission levels and administrator access are the owner's decisions.

Documentation reconciliation on 2026-12-03 checked the shared editors and the implemented Mail reader. The earlier claim that all message features were absent was stale; the permission behavior above remains unchanged.

## Connection-owned creation

On 2026-12-07 the owner required creation inside connection details and a mandatory Hostinger or Resend connection. [The connection form](../../frontend/src/features/providers/connection-inbox-creation.tsx) passes the selected connection ID without a second provider selector. The backend checks live administrator authority and locks a connected credential-bearing connection through the creation transaction. Missing/malformed IDs and unavailable or unknown connections fail with 400; no inbox/address persists. `PATCH` rejects attempts to change `connection_id`.

On 2026-12-07 the owner subsequently removed the local creation flow from Hostinger connection details. **Add mailbox** in the Mailboxes tab now opens `/settings/hostinger/add-mailbox?connection=<id>`. [The dedicated page](../../frontend/src/features/providers/hostinger-mailbox-setup.tsx) gives three steps to create the mailbox in Hostinger and authorize the Mail API token, plus **Verify and discover mailboxes** to validate and queue an immediate authoritative discovery. It polls until completion and displays accessible mailbox links, empty results, conflicts or retryable errors. Pending submission prevents duplicate clicks; disconnected connections require reconnection. The connection context survives navigation and reload. Resend retains its local creation form. The local administrator inbox-creation API remains unchanged, and no saved inbox or assignment is removed. [Hostinger integration](../platform/hostinger-integration.md#mailbox-creation-in-hostinger) records the queue and verification boundary.

This creates local configuration only. It does not provision a remote mailbox, invent a remote source, authorize a sender or claim delivery readiness. Hostinger discovery may adopt the configured address only through its owning connection, retaining its name and memberships. Another connection gets a conflict. Resend mail integration remains pending; its sign-in notice configuration stays independent. Failed submission preserves input and focuses localized feedback; Cancel and success restore the create trigger. Success provides an explicit Open inbox link.

[Migration 26](../../backend/db/migrations/00026_inbox_connections.sql) backfills existing source owners without deleting inboxes or content. Legacy inboxes without a source remain readable and nullable until authoritative discovery adopts them. New API creations always require a connection. [Verification](../engineering/testing.md#connection-owned-inbox-creation) distinguishes synthetic local checks from live provider delivery.

## Mailbox detail links

The owner clarified on 2026-12-07 that the existing boxes inside connection details need navigation rather than a second list. [Hostinger mailbox identities](../../frontend/src/features/providers/hostinger-connection.tsx) are now native links to `/settings?connection=<connection-id>&inbox=<inbox-id>`, preserving unrelated query parameters. Inbox Overview, Settings and Access remain the existing protected views. Back to connection retains context; the inline Details disclosure remains independent. Administrators see only the connection selector at `/settings`; members keep their assigned inbox list because they cannot administer connections. No mailbox, permission, provider request or database record is deleted or rebound. [Verification](../engineering/testing.md#connection-mailbox-detail-links) covers navigation and remaining limits.
