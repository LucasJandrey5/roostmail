---
title: Private Original Attachment Downloads
type: decision
status: accepted
tags: [decisions, attachments, storage]
---

# Private Original Attachment Downloads

## Decision

On 2026-12-04, the owner requested image previews only and accepted the implementation proposal for downloading all original attachment types. Keep supported image thumbnails/modals and offer Download independently. Documents use metadata/file icons with no unavailable-preview warning or document viewer.

Store originals in a private persistent local filesystem behind a small Go interface, with object metadata in PostgreSQL. Save new attachments during ingestion and recover older ones on explicit demand using the existing coalesced Hostinger source-retrieval worker. Stored downloads require current Go inbox read authorization, including for cached/local files.

## Rationale and consequences

This fits the existing single-server deployment and prevents later downloads from depending on provider availability. Original payloads remain outside database/WAL backups; bounded image derivatives continue in PostgreSQL. A separate private volume, capacity controls, coordinated backups and orphan/deletion cleanup become operational requirements. Provider retrieval for every download was rejected because it repeats latency/quota use and cannot survive source deletion. PostgreSQL original blobs were not selected for this increment because they couple large file growth to database operations. S3-compatible storage remains a future adapter.

This decision does not raise the 25 MiB complete-message ingestion limit, introduce attachment sending, CID rendering, or PDF/Office viewers. An old file without a valid retained provider occurrence cannot be reconstructed from metadata.

## Implementation and verification

[Attachment storage/downloads](../platform/attachment-storage.md) owns exact behavior, code locations, deployment and limits. [Verification](../engineering/testing.md#original-attachment-download-verification) separates executed synthetic checks from private-file and operational checks still pending.
