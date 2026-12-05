---
title: Individual Draft Ownership
type: decision
status: accepted
tags: [decisions, mail, collaboration, drafts]
---

# Individual Draft Ownership

## Decision

Drafts belong to one user in one inbox. Other inbox members and other administrators cannot list, read, change or submit that user's draft. Every operation also requires current send authority on an active inbox. Losing access prevents draft access; restoring the grant restores access to retained server drafts.

This implements the individual-draft approach in the approved composition sequence: after stage 1, the owner authorized the next persistence stage on 2026-12-05. It does not change administrators' access to delivered inbox mail or the team's shared reading, folders and favorites.

## Rationale and consequences

Unfinished content, recipient choices and Bcc may be private preparation. Individual ownership avoids simultaneous shared editing and unclear responsibility for submission. Version checks still protect the same user's tabs and devices. PostgreSQL supplies cross-device persistence; a per-tab temporary buffer covers interrupted saving without becoming a second enduring draft database.

Shared drafts, transfer of ownership, deactivated-user draft recovery by administrators, retention/deletion policy and collaborative editing require separate explicit decisions. This increment does not add administrator impersonation or draft sharing.

## Implementation and verification

[Private mail drafts](../features/mail-drafts.md) owns the model, API, behavior, limits and [verification](../engineering/testing.md#composition-stage-2-drafts). The Go backend derives ownership from the authenticated actor, never a client owner field.
