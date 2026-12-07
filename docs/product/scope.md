---
title: Product Scope
type: subject
status: accepted
tags:
  - product
---

# Product Scope

## Purpose

Give a team one place to work with several email inboxes while limiting each member to assigned inboxes. Administrators manage users and assignments and have access to all inboxes.

## First version

- One team per installation, with individual user accounts.
- Independent provider connections, initially Resend and Hostinger, with automatically discovered accessible inboxes.
- Administrator-managed access for each user and inbox.
- Conversations, composing, replies, attachments, and basic search within authorized inboxes.
- A Go backend and Next.js frontend, with PostgreSQL and Redis.

The product is named [RoostMail](../decisions/product-name.md). Its [perched-bird logo](../decisions/product-logo.md) is accepted; the tagline remains open. The setup visual reference is established; inbox permissions now distinguish read-only and read-and-send access, with automatic administrator access. Detailed email interaction design remains open.

## Future ideas

Shared documents and Google Calendar integration are outside the first version. They must not introduce dependencies or implementation work into the email milestones.

## Implementation status and locations

The runtime, authentication/invitations/audit/TOTP, local inbox permissions, provider-selected sign-in notices, local reader/shared inbox reading and PostgreSQL search are implemented. [The clean connection foundation](../architecture/provider-connections.md) removes earlier migrations/provisioning and leaves provider mail activation explicitly pending. The owner authorized resetting development data and rebuilding one provider completely before starting the next. [The roadmap](roadmap.md) distinguishes implemented foundation from future discovery/history/receiving/sending.

## Related notes

- [Inbox access](../features/inbox-access.md)
- [Single-team installations](../decisions/single-team-installations.md)
