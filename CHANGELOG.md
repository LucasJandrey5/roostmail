# Changelog

## 0.2.0 — 2026-12-22

- Explicit Refresh checks recent Hostinger Inbox mail on desktop and mobile. Readers see progress, provider delays and the last completed check. Refresh in search stays local.
- Hostinger checks share pending work, prioritize new mail, preserve regular polling and let healthy connections continue during rate limits. History and conversion use a consistent database lock order.
- Resumable UID ranges catch up on older arrivals while keeping recent probes independent. Search recovers supported fields from partially indexable messages.
- OpenAPI 0.21.0 adds an authorized mail refresh endpoint and status. The operator backup command retains the ownership correction from 0.1.1.

Back up 0.1.1 before upgrading. Preserve the private environment and all four volumes. Deploy matching images and source with writers stopped during migrations 31–33. Initial catch-up can increase work on large mailboxes. No new settings are required. Provider availability, callback delivery and rate limits still affect delivery time. Synthetic timings are documented in the testing guide.

## 0.1.1 — 2026-12-07

- Unified inbox and provider settings, clearer connection actions and Hostinger mailbox setup/discovery.
- Personal inbox colors and ordering, direct sidebar drag-and-drop, semantic status colors, corrected Inbox unread totals and browser-theme favicon contrast.
- Resumable Hostinger history progress, clearer recovery states and provider-selected system sign-in senders.
- Durable observations for messages whose content is pending or unavailable, with authorized independent pagination.
- Bounded streaming original retention (64 MiB by default), independent local conversion and attachment repair from verified saved originals.
- Legacy pending listing pages are captured durably before source retrieval.
- Private backup archives retain the invoking operator’s ownership, including non-root Docker operators.

This release contains the 24 completed commits through `4ebfdc8`, release metadata and a backup ownership correction. Subsequent resumable receiving/search changes and migrations 31–32 remain for a later release.

Upgrade from 0.1.0 with a coordinated database/file/key backup and stopped application writers; preserve existing volumes. This remains an early release: message enumeration, large/slow proxy traffic and full live provider delivery require the documented checks.

## 0.1.0 — 2026-12-07

First early self-hosted release.

- Individual accounts, first-administrator setup, invitations, login audit and TOTP.
- Shared inboxes with Go-enforced read-only and read-and-send permissions.
- Independent Hostinger mailbox discovery, history, receiving and outgoing operations.
- Local mail reading/search, shared read state, favorites, Archive and Trash.
- Private drafts, rich-text composition, replies, uploads and original attachment downloads.
- English and Brazilian Portuguese, responsive layouts and light/dark themes.
- Compiled Docker images, persistent production Compose services, optional existing-Traefik integration, coordinated backups and fresh-project restoration.

This release remains early development. Full live Hostinger delivery/callback validation is pending. Resend supports sign-in notices only. Version 0.1.0 supports new installations and restoration of its own backups; it does not upgrade databases from the unrelated legacy Inboxes application. Production updates must retain database, attachment and encryption-key volumes.
