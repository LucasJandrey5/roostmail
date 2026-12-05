---
title: Resend Integration
type: subject
status: planned
tags: [platform, resend, email]
---

# Resend Integration

## Current capability

The retained [Resend REST client](../../backend/internal/integrations/resend/client.go) supports read-only domain listing/detail and [installation-owned sign-in sends](../../backend/internal/integrations/resend/send.go). Calls remain fixed to HTTPS `api.resend.com`, reject redirects, bound bodies/timeouts, share the existing Redis request budget and redact remote errors. Credentials are saved through [the common connection service](../architecture/provider-connections.md).

[Sign-in notices](sign-in-notifications.md) remain implemented. Their on-demand sender-domain catalog is separate from local mailbox identity and cannot activate mail receiving/sending. The previous domain CRUD, native Inbox provisioning/reads and migration integration were removed.

## Next implementation

Resend is one candidate for the first complete integration under [the accepted provider-independent lifecycle](../decisions/provider-independent-connections.md). Implement credential/capability validation, automatic accessible-mailbox discovery, source-scoped history, independent official incoming callbacks/reconciliation and authorized outgoing delivery. Do not infer mail readiness from the preserved credential check or notice-sender readiness.

[Mail synchronization](mail-synchronization.md) records current official event support, signing and latency limitations. Validate remote account scope, Inbox availability, quotas, cursor/identity behavior, restart recovery and outgoing idempotency before exposing a working mail capability. No real account integration was exercised in the foundation task.
