---
title: Production Deployment
type: subject
status: implemented
tags: [engineering, deployment, operations]
---

# Production Deployment

## Purpose and scope

Install one team on a Linux Docker host using compiled release images. This is the initial single-server packaging; it is separate from development Compose and never uses `dev-reset`. [Release management](releases.md) owns versioning and distribution. [Local development](local-development.md) retains the editable source workflow.

## Runtime

[Production Compose](../../deploy/compose.production.yaml) runs PostgreSQL, Redis, API, an independent worker and the Next.js standalone frontend. [The backend image](../../backend/Dockerfile) contains static API/worker/migration and operator binaries in a non-root scratch runtime. [The frontend image](../../frontend/Dockerfile) copies standalone output, public assets and static chunks without a runtime package install or source mount. Its API rewrite is built for the internal `http://api:8080` service; setting a different runtime URL does not rebuild it.

Only the frontend publishes a loopback port (3100 by default). Database and Redis have no host ports. API, worker and frontend run as UID/GID 10001 with read-only roots, bounded writable temporary storage, dropped capabilities, restart policies and resource/log limits. Redis uses AOF, a 192 MiB data limit and `noeviction`; capacity failure can reject operations and needs operator attention rather than silently discarding state.

Named volumes retain `postgres_data`, `redis_data`, `auth_keys` and `mail_files`. The isolated initializer creates missing raw 32-byte TOTP/provider keys once and validates existing lengths without replacing them. Preserve keys: a database backup alone cannot decrypt provider credentials or TOTP seeds. API and worker share write access to private attachments.

## Install a release

Requirements: Linux amd64 for the prebuilt 0.2.0 asset, Docker Engine with Compose, a POSIX shell, `flock`, standard Unix archive/checksum utilities, an HTTPS domain and a controlled reverse proxy. Other architectures require rebuilding compatible base images; they are not verified by the 0.2.0 package. Use a private directory accessible only to trusted operators.

Extract the versioned source archive under `/srv/roostmail/releases/0.2.0`. Verify release checksums and load the accompanying image archive with `gzip -dc IMAGE_ARCHIVE | docker load`, or build from that same release using the command below. The image archive is distributed with the GitHub Release; there is no required Docker Hub or GHCR account.

```sh
cd /srv/roostmail/releases/0.2.0
export ROOSTMAIL_ENV_FILE=/srv/roostmail/production.env
APP_ORIGIN=https://mail.example.com scripts/production.sh init
scripts/production.sh build  # Omit when the matching image archive is loaded.
scripts/production.sh up
scripts/production.sh status
```

`init` writes a private environment file with a random hexadecimal database password; it refuses to overwrite an existing file. `APP_ORIGIN` must be the exact HTTPS origin without a path/trailing slash. The backend keeps Secure cookies enabled. `up` stops application writers, starts/waits for data services, initializes persistent keys/files, applies embedded migrations, and waits for the application readiness check. Upgrades intentionally have a short maintenance interval; they are not rolling deployments. Production mutation/backup/restore/stop commands take an exclusive operator lock.

Keep ingress unavailable to the public until the first administrator is created. Use a private HTTPS tunnel or bootstrap through the loopback API with the configured HTTPS Origin and the normal CSRF exchange. Never expose unclaimed first-administrator setup. Do not put initial passwords, account identities or installation credentials in the repository or logs. After setup, confirm that another setup request is closed and remove any temporary bootstrap gate.

## Existing Traefik

[The optional override](../../deploy/compose.traefik.yaml) supports Traefik 3.4+ with the Docker provider, an existing external bridge network and an existing ACME resolver. Add installation-specific values to the private environment file:

```dotenv
APP_HOST=mail.example.com
TRAEFIK_NETWORK=web
TRAEFIK_CERT_RESOLVER=letsencrypt
TRAEFIK_HTTPS_ENTRYPOINT=websecure
TRAEFIK_HTTP_ENTRYPOINT=web
```

Run with `ROOSTMAIL_TRAEFIK=1 scripts/production.sh up` to attach frontend routing after bootstrap. This flag is per invocation; the backup service does not need it because it starts existing containers without recreating their routing. HTTP redirects to HTTPS. API requests, callbacks and local SSE use the same frontend origin. The override disables this application's router access logs/traces so search query strings are not recorded, and requests immediate response flushing for SSE. No global Traefik restart/configuration change is needed.

Do not add response buffering, caching or short SSE timeouts at any additional proxy/CDN. Preserve Authorization for Hostinger callbacks and allow application upload/download bounds. Check actual ingress behavior before claiming live receiving is verified. `TRUSTED_PROXY_CIDRS` is empty by default: caller-supplied forwarding headers do not determine the Go audit/rate-limit IP. Consequently requests are identified by the frontend connection until the operator establishes and validates a stable trusted proxy chain. Never trust a whole shared ingress subnet merely for more detailed audit records.

## Backup and restore

Use [the operator script](../../scripts/production.sh):

```sh
scripts/production.sh backup /srv/roostmail/backups/20261207T180000Z
```

The destination must be new. Writers stop before a PostgreSQL custom-format dump and a coordinated attachment/key archive; private environment and version files plus checksums complete the set. An `INCOMPLETE` marker remains after failure. The exit handler restarts application services. The private archive streams to the invoking operator’s shell, preserving operator ownership and mode 0600 even when Docker runs its archive process as root. Redis is rebuilt as runtime state on restore: existing CSRF/rate-limit/cache state is not part of the backup; accounts, durable sessions/mail/jobs live in PostgreSQL. Treat the entire backup as private, including its keys and environment file.

Restore into a **fresh Compose project with no existing data volumes**, using the original release and private environment configuration. The script refuses existing target volumes, incomplete/checksum-invalid backups and different source release versions. Choose a different loopback port for a drill alongside a running installation; keep Traefik disabled to avoid claiming its domain.

```sh
export ROOSTMAIL_PROJECT=roostmail-restore-check
export APP_PORT=32181
scripts/production.sh restore /srv/roostmail/backups/20261207T180000Z
```

Verify login, stored mail, attachments and decryption before redirecting traffic to a restored installation. Application-image rollback alone does not undo database migrations: restore a complete pre-update set when schema compatibility is unknown. Never run development reset or remove production volumes to update the application.

Optional [systemd service](../../deploy/systemd/roostmail-backup.service) and [timer](../../deploy/systemd/roostmail-backup.timer) run a daily coordinated backup after setting `/srv/roostmail/current` to the installed release. Copy both to `/etc/systemd/system/`, reload systemd and enable `roostmail-backup.timer`. `ROOSTMAIL_BACKUP_ROOT` supplies the timestamped destination root. Each backup briefly stops application writers. Retention and an encrypted off-server destination are operator configuration; the timer does not silently delete recovery points or establish an off-server copy.

## Verification and limits

Release preparation verifies actual Docker builds, fresh startup/migration, readiness including the independent worker, HTML/static assets, setup/login, Secure session/CSRF cookies, Origin rejection, persistent restarts and a new-project backup/restore drill. See [testing](testing.md) for executed evidence and remaining checks. Health status alone does not prove provider delivery.

Hostinger complete live callback/send/receive validation, off-server backup transport, large attachment/proxy throughput and capacity sizing remain separate checks. The installed application can configure its provider after the administrator signs in; deployment does not invent or reuse legacy provider credentials.

## Related notes and sources

- [Publication status](open-source.md), [release management](releases.md), [authentication](../platform/authentication.md), [attachment storage](../platform/attachment-storage.md).
- [Next.js standalone output](https://nextjs.org/docs/app/api-reference/config/next-config-js/output).
- [Docker production Compose](https://docs.docker.com/compose/how-tos/production/).
- [Traefik router observability](https://doc.traefik.io/traefik/reference/routing-configuration/http/routing/observability/).

## Original mail retention

[Streamed original capture](../platform/mail-original-capture.md) adds retained RFC822 objects to the existing private file volume and PostgreSQL references. The coordinated backup/restore commands already include both. `MAIL_RAW_MAX_BYTES` defaults to 64 MiB and accepts 25–128 MiB; file quota/free-space reserve and request deadlines remain independent. Reserve capacity for each active bounded download; no existing object is evicted on exhaustion. Apply additive migrations with writers stopped through the ordinary upgrade workflow. Development reset commands remain prohibited for upgrades.

## Priority receiving upgrade

For the upgrade from 0.1.1, stage the verified 0.2.0 assets and retain the previous release. Pause any active scheduled backup timer and take a fresh 0.1.1 backup with the existing operator command. Verify its checksums and completeness. Stop application writers. Set only `ROOSTMAIL_VERSION=0.2.0` in the private environment, select the 0.2.0 source via the active release symlink and run the existing production wrapper with `up`. Preserve Traefik routing and all data volumes. Confirm schema 33, worker health, retained identities, unchanged keys, public HTTPS and mailbox progress. Resume the timer even if the upgrade fails.

Back up the installation and deploy matching compiled images with migrations through [33](../../backend/db/migrations/00033_hostinger_inbox_checks.sql) using the normal upgrade procedure. A deployment on migration 30 also needs 31 and 32. The first UID interval may be large. Collect queue and throttle counts before the upgrade and compare similar traffic windows after it.

Both `hostinger_connections.priority_checks` and `manual_checks` default to true. For a staged rollout, keep writers stopped after migration and before starting the new images, initially setting both fields false outside the pilot connection through an operator database transaction. The standard uninterrupted `up` procedure enables both everywhere. To suspend new manual checks alone, set `manual_checks` false. Disabling priority checks also removes manual availability and returns callbacks to regular probes. Retained check pages can finish and normal cursor and cooldown data remain intact. Monitor [worker signals](../platform/mail-receiving.md#priority-inbox-checks), queue age, history progress and throttle counts. Never downgrade the schema or use a development reset to turn off a feature.

## Upgrade from 0.1.0 to 0.1.1

Use the explicit source/image/checksum assets from the 0.1.1 release. Extract source into a new `/srv/roostmail/releases/0.1.1` directory, verify checksums and load the new images before changing the active version. Keep the existing environment and all four named volumes.

Pause the scheduled backup timer while selecting the release, and take a fresh coordinated backup through the current operator command. That backup must describe the old source version, schema and files together. After backup completes, set only `ROOSTMAIL_VERSION=0.1.1` in the private environment file, point `/srv/roostmail/current` at the new directory and run the installed `/srv/roostmail/manage up` wrapper. This retains the installation's existing Traefik configuration. Resume the backup timer after verifying the update.

The new migration set adds personal inbox navigation, connection ownership, history/error progress, provider-selected notice senders and durable capture/raw-original references. It does not require a reset, provider credential replacement or a new file volume. Existing connection/source assignments are backfilled; verify that one legacy inbox is not shared by different connections before applying the ownership constraint. Raw retention uses the existing storage quota and the documented bounded download setting.

Verify health, login, settings, inbox permissions and retained mail after rollout. Record a safe count/identity comparison without logging message content or provider credentials. If schema compatibility with the old application is unknown, recovery uses the complete pre-upgrade backup in a fresh project; changing only the image tag is not a database rollback. Keep the 0.1.0 source/images and the pre-upgrade backup available.
