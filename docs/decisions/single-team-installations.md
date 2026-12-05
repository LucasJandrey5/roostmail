---
title: Single-Team Installations
type: decision
status: accepted
tags:
  - decisions
  - deployment
---

# Single-Team Installations

## Decision

Each installation serves one team in the first version. Multiple users and multiple inboxes belong to that team. There is no organization creation, switching, subscription billing, or cross-organization administration.

## Context

The project owner explicitly chose one team per installation over multiple isolated organizations for the first version.

## Consequences

Inbox membership is the main content-access boundary. Being part of the installation does not grant access to every inbox. [Inbox permissions](inbox-permissions.md) grants active administrators access to every inbox; members still require explicit assignments.

The first schema does not need organization identifiers on every record. If multiple organizations become a real requirement later, that change will need an explicit isolation design and migration; it is not a hidden capability of the initial model.

## Implementation status and locations

User schema now exists in the authentication migration. Inbox schema and authorization are implemented in [inbox access](../features/inbox-access.md), with no organization table or switching flow. The runtime heartbeat table remains separate from those access rules.

## Related notes

- [Inbox access](../features/inbox-access.md)
- [Data model](../architecture/data-model.md)
