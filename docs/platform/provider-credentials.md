---
title: Provider Credential Operations
type: subject
status: implemented
tags: [platform, security, configuration]
---

# Provider Credential Operations

## Purpose and setup

Keep provider credentials encrypted on the Go server, independently of the TOTP key. [Configuration](../../backend/internal/platform/config/config.go) accepts a raw 32-byte `PROVIDER_KEY_FILE` or base64 `PROVIDER_ENCRYPTION_KEY`; the environment value takes precedence. No provider API key environment override exists. Missing deployment key disables credential setup; malformed configured material fails startup safely.

[Development Compose](../../deploy/compose.dev.yaml) creates a persistent private `provider.key` in `auth_keys`, mounted read-only into API/worker alongside the independently owned `totp.key`. Starting/restarting must not replace these files. Production must provision matching stable material into both processes. Keep secrets and database backups out of source control, logs and client bundles.

[Connection encryption](../../backend/internal/providers/crypto.go) uses the shared [AES-256-GCM secretbox](../../backend/internal/platform/secretbox/secretbox.go), random nonces, a version prefix and connection-bound purpose `roostmail/connections/v1/<id>` with canonical lowercase UUID identity. Responses expose only a short SHA-256 fingerprint. Key replacement/disconnect uses current-password confirmation, active-administrator checks, generation fencing and active notice/mail-dispatch exclusion. A failed check never selects another connection's key.

## Backup, restore and rotation

Back up PostgreSQL and its matching provider master key with separate protected access and a named recovery owner. A database backup alone cannot decrypt connection keys. Restoring old notice work requires reviewing its age/settings identity; do not replay or reroute notices automatically. Lost key material requires a fresh persistent master key and explicit replacement of each saved API credential. Mail cursor signing also changes; old signed cursors expire. TOTP recovery remains independent.

Stop API/worker, take a consistent database/key backup and prepare a new raw 32-byte file privately. Run:

```sh
go run ./cmd/rotate-provider-key -old-key-file /run/secrets/provider-old.key -new-key-file /run/secrets/provider-new.key
```

[The command](../../backend/cmd/rotate-provider-key/main.go) locks connections and [rewraps all saved credentials atomically](../../backend/internal/providers/rotate.go). Wrong/corrupt old material aborts without partial changes. Only the count or generic failure is printed. After successful commit, deploy the new key to both processes before restart; retain old key versions for their matching backups. Do not print key bytes or pass them on the command line.

The retired import/batch credential tables remain removed. Hostinger callback secrets are stored in `hostinger_mailboxes.webhook_secret` using the same master key and source-bound purpose `roostmail/hostinger/webhook/v1/<source UUID>`. Rotation locks/re-encrypts these secrets in the same transaction as connection tokens; the printed count includes both. It preserves remote callback secrets/identities and aborts atomically on corrupt material. Lost callback secrets are regenerated only on the installation-owned subscription. No production restore, live secret manager or external credential was exercised. See [Hostinger](hostinger-integration.md) for subscription recovery.

## Development reset and verification

`make dev-reset` destroys the development database/account/session/configuration data and application Redis namespace, while retaining encryption-key volumes. This reset does not require old import secrets or data compatibility. See [local development](../engineering/local-development.md) and [connection foundation](../architecture/provider-connections.md).

Synthetic unit/disposable-schema checks verify nonce variation, associated-data isolation, tamper/truncation rejection, credential lifecycle, master-key rotation and exact saved-key notice dispatch. [Testing](../engineering/testing.md#connection-foundation-verification) records current evidence.

[Hostinger verification](../engineering/testing.md#hostinger-integration-verification) adds encrypted callback purpose isolation, lost-secret recovery and master-key rotation without breaking callback authentication.
