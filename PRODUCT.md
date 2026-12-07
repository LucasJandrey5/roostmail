# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Confirmed: Go backend, Next.js frontend, PostgreSQL and Redis; initial mail providers are Resend and Hostinger, independently. The application starts from the documented modular monorepo recommendation.

## Users

An administrator manages one team's users, inboxes, and inbox assignments and can access every inbox. Team members work only with assigned inboxes, with read-only or read-and-send access.

## Product Purpose

Centralize a team's email while preserving explicit per-inbox access. The product name is [RoostMail](docs/decisions/product-name.md).

## Operating Context

One team per self-hosted installation. The first runnable screen focuses on workspace setup and real connection status, as confirmed by the project owner. Build the initial interface directly in code.

## Capabilities and Constraints

Email will use independent provider connections, initially Resend and Hostinger, implemented one provider at a time. The clean common foundation preserves accounts, TOTP, inbox access, credential encryption/rotation, provider-selected sign-in notices, local mail reading and search. It supplies provider-neutral source mapping/ingestion and separate connection/history/receiving/sending status. Legacy provisioning and import/synchronization flows were removed; neither provider currently has a complete mail adapter. Saved Resend credentials currently serve notices only. Documents and Google Calendar remain future ideas. The [connection foundation](docs/architecture/provider-connections.md) distinguishes current and future behavior. Interface text remains English-default and Brazilian Portuguese.

## Evidence on Hand

The source of product requirements is [product scope](docs/product/scope.md). At the project owner's request, the setup screen uses the [monochrome visual reference](docs/product/visual-identity.md), including DM Sans and light/dark themes. RoostMail is applied to the interface and prototypes. On 2026-12-02, the owner approved the [original first perched-bird logo](docs/decisions/product-logo.md), including its envelope-shaped wing and outlined RoostMail lettering. The [vector assets](docs/product/logo-assets.md) provide downloads and the shared application identity. The tagline remains proposed. There is no customer data or testimonial to display.

## Product Principles

- Keep mailbox access explicit and enforce it on the server.
- Represent connection and setup state honestly.
- Keep the first installation straightforward to run.
- Maintain English code, documentation, translation keys, and source copy. Localize interface text through the English-default and Brazilian Portuguese [catalogs](docs/architecture/internationalization.md).

Hostinger is the first implemented independent mail provider: token-only automatic setup, history/receiving and plain-text composition/replies. Local synthetic verification is separate from pending real Hostinger account/HTTPS/send/receive validation. Resend currently serves sign-in notices. See [the integration](docs/platform/hostinger-integration.md).
