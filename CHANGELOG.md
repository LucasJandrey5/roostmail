# Changelog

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
