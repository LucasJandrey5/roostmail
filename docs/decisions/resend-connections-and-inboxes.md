---
title: Multiple Resend Connections and Inbox Provisioning
type: decision
status: superseded
tags: [decisions, history, resend]
---

# Multiple Resend Connections and Inbox Provisioning

The earlier decision selected Resend domains/native Inbox provisioning and manual configuration-only import. Its implementation was removed during the explicitly disposable development cleanup on 2026-12-04.

[Provider-independent connections](provider-independent-connections.md) replaces that direction: validate each provider connection, automatically discover its accessible mailboxes, bind without duplication, and implement independent history/receiving/sending. Hostinger must not depend on Resend resources. Encrypted saved connections and installation sign-in notices are preserved in [the common foundation](../architecture/provider-connections.md). This note is retained decision history, not current setup instructions.
