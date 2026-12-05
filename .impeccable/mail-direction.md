# Mail reference alignment

Mode: Operate. Build path: code. The owner's explicit request is to make the running inbox follow the inbox in `design/visual-identity.html`. This supplied, implemented reference is the authority for the layout; the previous four-column layout is superseded. No raster comp, new visual world, or alternate-direction exercise is needed.

First viewport: a 64px account rail with circular marks, a 200px folder sidebar, and a flexible full-width conversation list below a 64px header. Account names and addresses remain accessible through labels/tooltips and the selected account heading. Desktop conversations use compact horizontal rows: unread mark, sender, subject/preview, metadata, and date. Opening replaces the list with a toolbar and a centered reader bounded to 780px. The existing logo, DM Sans, neutral theme tokens, and English/Brazilian Portuguese catalogs remain authoritative.

Mobile uses a 58px header, stacked message rows, and a menu-triggered account/folder drawer. The drawer contains keyboard focus, supports Escape, restores its trigger, and makes the background inert. List/reader selection stays in the URL; browser back and the return action restore list focus and scroll. Existing loading, empty, denied, error, sync, pagination, and private reading behavior remain intact.

The reference includes demonstration-only search, stars, compose, bulk operations, and downloads. This alignment preserves real product capabilities: those controls do not ship without their backing feature. Automatic individual reading and HTML isolation remain stage 5; explicit organization, counters, and refresh remain stage 6. No sample mail enters the application.

Verification: compare `.impeccable/review/mail-reference/` with `.impeccable/review/mail-identity/` at 1440px and 390px. `frontend/e2e/mail-layout.spec.ts` owns reference structure and drawer behavior; existing mail/reader suites retain functional coverage. `docs/engineering/testing.md` owns executed evidence and limits.

Reader follow-up: display formatted HTML by default with sender styling and permitted images, remove the plain-text toggle, and expand the isolated frame to the message body. Preserve the existing shell and reading geometry. Sender colors remain independent of the application theme. Reply/forward composition and sending were explicitly deferred by the owner.

## PostgreSQL search extension

The approved search delivery extends the existing Operate surface with an accessibly labeled compact search bar in the topbar, floating structured filters, scoped result summaries, and direct matched-message reading. It preserves the monochrome palette, DM Sans, navigation, mobile drawer, and reader geometry. Query state stays in memory and survives opening/returning from a hit. Existing tokens remain authoritative; DESIGN.md does not need a new visual system. Functional, visual, and performance evidence is recorded in [testing](../docs/engineering/testing.md#postgresql-email-search-verification). No raster assets are introduced.

## Compact search refinement

On 2026-12-04 the owner supplied a Hostinger search reference and requested its compact bar/popover arrangement while retaining RoostMail’s fields. The 400px maximum-width bar groups the magnifier, query, active clear action, and filter toggle on one line. A two-column floating panel preserves the existing filters and a lower-right Search action. Existing monochrome tokens, light/dark themes, and Lucide icons remain authoritative. The panel does not displace the list. Desktop/mobile and 320px Portuguese dark captures under ignored `.impeccable/review/mail-search-compact/` were inspected; browser checks cover dismissal, keyboard focus, retained values, native validation, and horizontal fit.


## Sidebar brand and topbar controls

The owner requested this layout on 2026-12-04: move the logo above the sidebar, keep search in the topbar, and use icons for the right-side settings controls. The desktop logo aligns with the account/folder region; search starts above the conversation column. Language, both appearance choices, and the Settings gear use the existing Lucide family with localized accessible names and tooltips. The gear directly opens the existing Inboxes configuration screen, replacing the Workspace selector. Mobile places the logo above the drawer contents and keeps the header compact. The search form remains available while reading, with its state owned by the selected inbox/folder.


## Home and configuration navigation

The owner clarified that Mail is the initial page on 2026-12-04. `/` now opens messages; `/settings` and its section routes host configuration. The logo in desktop Mail, the mobile drawer, and configuration always returns to `/`. The gear opens `/settings`. This changes navigation behavior without changing the approved visual arrangement.
