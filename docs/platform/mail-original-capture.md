---
title: Private Original Mail Capture
type: subject
status: implemented
tags: [platform, email, hostinger, storage, reliability]
---

# Private Original Mail Capture

## Purpose and boundary

The second [reliability delivery](mail-reliability-plan.md) saves a complete, bounded RFC822 original before MIME conversion. Capture/checkpoint work and local conversion use independent durable state, so a parser failure or worker replacement does not require the provider to retain already downloaded bytes. [Visible observations](mail-capture.md) continue to account for unavailable content.

Default raw size is **64 MiB**, configured through `MAIL_RAW_MAX_BYTES` in development/production Compose. Startup accepts **25–128 MiB**; this is an installation policy, not a provider limit. HTTP/work deadlines, file quota, object count and free-space reserve remain separate bounds. A larger configured size does not establish a transfer-time guarantee. A configured private file directory is required for new Hostinger capture; existing local reading remains independent. Storage must have room for each active download's bounded reservation; capacity failure stays explicit and never evicts existing originals.

## Streaming storage and retention

[The file adapter](../../backend/internal/mailfiles/stream.go) hashes a source while copying with a 64 KiB buffer. It reserves the configured maximum in an exclusive private temporary file under the existing quota lock, releases that lock during remote reads and atomically publishes the complete fsynced object. Partial, canceled, interrupted and oversized streams publish no database reference. Linux physical reservation is used where supported; sparse reservations still count against the quota and write errors remain explicit.

[Migration 30](../../backend/db/migrations/00030_mail_raw_sources.sql) adds `mail_raw_sources` and a capture-item raw link. Identity is source/folder/UID/full digest. A saved raw reference is committed before a capture item advances; repeated retrieval reuses an existing valid object rather than retaining a new copy each pass. Distinct digests remain distinct retained originals. Missing or known-corrupt objects are replaced only with the expected authoritative bytes. Integrity is checked before local conversion or attachment recovery.

Raw objects share the private file volume, but do not enter browser responses or a new download endpoint. They may contain original headers omitted from reader metadata, including BCC; only backend recovery consumes them. Files use opaque keys/private permissions, and no MIME content or upstream error text enters diagnostics. [Cleanup](../../backend/internal/mail/attachment_downloads.go) now treats raw references as live and retains the existing staging grace. Retention follows the durable raw record, with no silent age/quota eviction. Local Trash remains reversible.

Existing [coordinated production backup](../engineering/production-deployment.md) copies the complete private volume and PostgreSQL together, so it includes these objects/references without a new archive format. Restore both from the same backup. A database-only restore still cannot recreate missing bytes. A synthetic object-copy/integrity check complements the existing full backup drill; this delivery does not assert a new production restore drill.

## Conversion and recovery

Capture queues the existing independent `content` lane and emits a commit-bound worker wake-up. It no longer converts bodies inside the history/receiving claim. The content job reads a verified local original, checks the current source/connection/claim, converts it and atomically links its canonical message. An interrupted conversion resumes from retained bytes. Parser version **2** re-evaluates older failures/content. Generations and lease checks fence stale canonical writes, raw-state updates and failure bookkeeping.

[Stored MIME conversion](../../backend/internal/mail/mime.go) reads a seekable original rather than buffering the whole RFC822 message. Rendered text/HTML remains bounded to 8 MiB combined. A larger body can retain a canonical envelope with unavailable content and its private original. Parts, metadata, attachment count, previews and original-file extraction retain their own bounds. Individual original attachment extraction/storage remains limited to 25 MiB aggregate; unsupported originals get an independent unavailable file state without dropping a readable email. This is not a 64 MiB-per-attachment promise.

Deterministic failures retain safe parser-stage categories and bounded retry metadata. Ordinary re-observation refreshes coverage without parsing the same failed bytes again. A due content retry may verify the current authoritative source, while parser-version recovery can use saved bytes without provider access. Transient raw-storage failures retain explicit state and can recover from a matching remote original. A changed/missing provider source is never accepted as repair for a different saved digest.

Attachment backfill now tries the saved verified raw before the provider; it can repair local files after the remote copy changes or disappears. Its fallback streams and verifies the expected digest under the existing authority/generation/lease checks. Reply reference validation also hashes a bounded source stream instead of applying the legacy 25 MiB buffer ceiling; sending authority and uncertain-outcome behavior remain unchanged.

## Verification

The [raw-store tests](../../backend/internal/mailfiles/stream_test.go) cover a 26 MiB stream allocating less than 2 MiB in the streaming adapter, default attachment-read bounds, digest/size validation, over-cap rejection, interrupted cleanup, quota reservations and a foreground write while another reader is blocked. These allocation results describe the storage adapter, not total MIME-worker peak memory.

[Provider regressions](../../backend/internal/providers/hostinger_raw_test.go) cover independent capture before conversion, a retained original larger than 25 MiB recovered after a simulated restart/provider revocation, private-file cleanup protection, a copied/restored object verified against saved metadata, local attachment repair without provider access, invalid MIME retention and over-cap visibility. A large rendered-body case verifies a canonical unavailable envelope and retained original. Configuration tests cover the default and both accepted range endpoints, rejecting invalid/unbounded values.

The first full provider run exposed two fixture assumptions: backfill now correctly prefers retained bytes, so the changed-provider negative case explicitly removes the local original before testing fallback; the stale-generation case explicitly makes the independent content job due. Their focused confirmation passed. Final package/static results are recorded before this delivery's commit. Tests use the isolated, bounded, network-disabled synthetic environment described in [capture verification](mail-capture.md#verification).

Final complete package checks passed: providers **119.338 s**, mail **72.846 s**, file storage **0.478 s**, Hostinger HTTP **0.005 s** and configuration **0.004 s**. Focused raw/large-body/cache/corruption checks passed again after verifying old objects before deduplication (**8.852 s**). Focused Go vet and whole-Go compilation passed. Both Compose configurations validate; production validation used explicit dummy interpolation values after the first attempt lacked its required version. All **294 relative file links** across ten changed notes resolve, and whitespace checks pass.

Live recovery of the three previously observed oversized sources remains to be measured after rollout. No real provider call or mail mutation was used in these synthetic tests.

## Setup and implementation

Apply additive migration 30 with the other outstanding migrations, then rebuild/restart API and worker. Preserve the existing key/file volumes; no reset or DNS/MX change is involved. Both Compose configurations pass the optional raw-size setting, and `.env.example` documents its default.

- [Streaming HTTP source](../../backend/internal/integrations/hostinger/client.go), [raw capture/conversion](../../backend/internal/providers/hostinger_raw.go), [scans](../../backend/internal/providers/hostinger_scan.go) and [content scheduling](../../backend/internal/providers/hostinger_content.go)
- [MIME conversion](../../backend/internal/mail/mime.go), [original extraction](../../backend/internal/mail/attachment_originals.go), [canonical claim/link checks](../../backend/internal/mail/incoming.go) and [file integrity](../../backend/internal/mailfiles/store.go)
- [Configuration](../../backend/internal/platform/config/config.go), [worker wiring](../../backend/internal/app/worker.go) and [attachment repair](../../backend/internal/providers/attachment_previews.go)

## Related notes

- [Durable mail capture](mail-capture.md)
- [Private attachment storage](attachment-storage.md)
- [History progress and recovery](hostinger-history.md)
- [Reliability plan](mail-reliability-plan.md)

## Development recovery follow-up

After additive migrations 29/30 and the ordinary development API/worker restart on 2026-12-07, a read-only aggregate confirmed three retained originals above 25 MiB in `complete` conversion state, with sizes 27,980,864–29,153,337 bytes. These match the three oversized occurrences recorded in the visibility review. No active current-generation content exceptions remained in the sampled connection. No mail was sent, no provider content was changed and no development reset was used. This confirms recovery of those currently available sources, not uninterrupted past capture or future delivery guarantees. The one failed search projection was still pending its separate remediation at this check.
