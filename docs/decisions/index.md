---
title: Decisions Index
type: index
status: active
tags:
  - decisions
---

# Decisions Index

Decision notes record one product or architectural choice, its status, rationale, and consequences. A proposed recommendation is not an accepted decision.

## Accepted

- [Individual draft ownership](draft-ownership.md): private preparation per user/inbox, separately authorized from shared mail state.

- [Private original attachment downloads](attachment-original-downloads.md): image-only previews, independently authorized downloads and persistent private local originals.

- [Compact attachment thumbnails](attachment-cards.md): selected Miniaturas with smaller Gmail-like cards; compact cards and bounded authorized raster previews implemented.

- [Tabbed Connections layout](connections-layout.md): selected Mailboxes, Credentials and Diagnostics tabs with icons and concise copy.

- [Email search requirements](email-search-scope.md): selected inbox first, up to 100,000 emails per installation, typo/accent tolerance, PostgreSQL as the default, and optional Meilisearch in the future; the PostgreSQL first delivery is implemented.
- [Open source license](open-source-license.md): Apache 2.0, applied to RoostMail; GitHub publication remains deferred.
- [Inbox mail storage and collaboration state](inbox-mail-storage-and-state.md): PostgreSQL history from the first mail delivery, shared inbox reading (replacing the original personal model), PostgreSQL history and explicit organization permissions; read/unread controls implemented, shared folder mutations planned.
- [Provider-independent connections](provider-independent-connections.md): accepted clean foundation, automatic mailbox discovery and complete independent lifecycle one provider at a time.
- [Resend credential management](resend-credential-management.md): administrators configure the API key in the panel, with encrypted server-side storage and documented master-key operations.
- [Internationalization approach](internationalization.md): English default, Brazilian Portuguese, `next-intl`, unchanged URLs, and a browser preference.

- [Product name](product-name.md): RoostMail, applied across the project; includes the naming analysis and proposed supporting copy.
- [Product logo](product-logo.md): the approved original perched bird with an envelope-shaped wing and outlined RoostMail lettering.
- [Inbox permissions](inbox-permissions.md): administrators access every inbox; members receive read-only or read-and-send assignments.

- [First administrator setup](first-administrator-setup.md): first-access name/email/password form creates the initial administrator.
- [Session cookies](session-cookies.md): browser authentication uses an `HttpOnly` cookie.
- [Login attempt auditing](login-attempt-auditing.md): persist successful and unsuccessful login attempts in a database table.
- [Administrator-controlled TOTP](administrator-controlled-totp.md): implemented second factor, with optional/required team policy controlled by administrators.
- [Administrator-issued invitations](administrator-issued-invitations.md): administrators invite members; recipients choose their own passwords.
- [Email and password authentication](email-password-authentication.md): implemented initial login credentials, sessions, and administration; TOTP is implemented with an administrator-controlled team policy.
- [Foundation tooling](foundation-tooling.md): selected runtime, clients, and verification tools.
- [Modular monolith](modular-monolith.md): adopted for the foundation scaffold.
- [Technology stack](technology-stack.md): Go, Next.js, PostgreSQL, Redis, and Resend.
- [Single-team installations](single-team-installations.md): one team per installation.

## Still to decide

- [Open questions](open-questions.md): recommendations and the point at which each choice matters.

Return to [Documentation Home](../index.md).

## Superseded

- [Resend-first Inbox provisioning](resend-connections-and-inboxes.md): replaced by independent provider connections.
