---
title: Resend Credential Management
type: decision
status: accepted
tags:
  - decisions
  - resend
  - credentials
---

# Resend Credential Management

## Decision

Administrators configure the Resend API key through the application panel, with encrypted storage on the server. The project owner selected this option on 2026-12-03 in response to the connection-configuration question.

## Rationale and consequences

An administrator can configure and replace the provider credential without editing the deployment's API-key environment variable. The backend owns credential validation and provider calls; the stored key is not returned to the browser after saving.

The encryption key must remain separate from the encrypted provider credential and source control. Deployment, backup, recovery, and rotation must account for both the encrypted data and its encryption key. Credentials must not appear in logs, audit payloads, client storage, or generated API responses.

The [common connection foundation](../architecture/provider-connections.md) preserves authenticated encryption, a deployment-managed master key, validation before replacement and explicit disconnect. The implementation uses the shared AES-256-GCM secretbox with connection-bound purpose. The old operation/provisioning schemas were removed by [provider-independent connections](provider-independent-connections.md). Current saved Resend credentials support installation sign-in notices; full provider mail capability remains separate. Each connection has its own encrypted credential and no cross-connection key fallback.

## Implementation status and verification

Implemented after owner approval on 2026-12-03. [The providers module](../../backend/internal/providers/service.go) validates and stores independent credentials using connection-bound AES-256-GCM. [Configuration](../../backend/internal/platform/config/config.go) accepts a separate optional persistent provider key. [Provider credential operations](../platform/provider-credentials.md) documents backup, restore, and the atomic master-key rotation command. The implementation uses a typed HTTP adapter rather than adding an SDK dependency. Synthetic-secret and PostgreSQL tests cover encryption, rotation, redaction, disconnect isolation, and failed replacement preserving the old key; see [testing](../engineering/testing.md). Live credentials/accounts remain unverified.

## Related notes

- [Resend integration](../platform/resend.md)
- [Resend connection and domain management](../platform/resend-domains.md)
- [Open questions](open-questions.md)
