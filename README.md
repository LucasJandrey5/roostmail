<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="frontend/public/brand/roostmail-horizontal-white.svg">
    <img src="frontend/public/brand/roostmail-horizontal-black.svg" alt="RoostMail" width="420">
  </picture>
</p>

<p align="center">
  <strong>An email workspace for teams.</strong><br>
  Shared inboxes, individual accounts, and explicit access to every conversation.
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/index.md">Documentation</a> ·
  <a href="docs/product/roadmap.md">Roadmap</a> ·
  <a href="CONTRIBUTING.md">Contributing</a>
</p>

---

RoostMail brings your team's email addresses into one workspace. Each installation serves one team, with individual accounts and centrally managed inbox access. Read/unread state is shared by everyone with access to an inbox.

The project is in early development. Accounts, inbox administration, local mail reading and search are implemented, along with shared favorites, Archive and Trash. Hostinger is the first independent mail integration, with history, receiving, sending, private drafts, rich-text composition/replies and attachments implemented. Live delivery validation is still pending. Resend currently supports sign-in notices; its full mail integration comes later. Versioned production Docker packaging is available; see [server installation](docs/engineering/production-deployment.md) and [release management](docs/engineering/releases.md).

## Why RoostMail?

- Keep several email addresses in a shared workspace, with a separate account for each team member.
- Give members read-only or read-and-send access to specific inboxes. Administrators can access every inbox, and the Go API enforces these permissions.
- Read and search locally stored mail in PostgreSQL. Everyone with inbox access sees the same read/unread state.
- Run the application and store its data on your own infrastructure. Connected providers continue to handle their email service.
- Use the interface in English or Brazilian Portuguese, with light and dark themes. Translation catalogs support internationalization, so more languages can be added as needed.

## What works today

| Area | Available now |
| --- | --- |
| Accounts | First-administrator setup, email/password login, member invitations, login audit, and optional sign-in email notices. |
| Two-step verification | TOTP, recovery codes, and an optional or required team policy. |
| Inbox administration | Inbox configuration, per-member access, and server-enforced permissions. |
| Connections | Separate provider credentials, mailbox mapping and status. Resend credentials currently support sign-in notices only. |
| Local mail | PostgreSQL storage and search scoped to authorized inboxes, with shared read/unread state. Hostinger history, receiving, sending, rich-text drafts and attachments have synthetic verification; live delivery validation remains pending. |
| Workspace navigation | Inbox/folder navigation, paged summaries and separate connection/history/receiving/sending states. |
| Message reader | Chronological message pages, isolated HTML and attachment metadata. Displaying a message body marks it as read for everyone with inbox access. |
| Development baseline | Legacy provisioning/import/sync workflows removed; `make dev-reset` recreates disposable development storage. |

The next step is to validate Hostinger delivery with a real Mail API token, public HTTPS callbacks and controlled sending/receiving before adding another provider. See [the connection foundation](docs/architecture/provider-connections.md) and [roadmap](docs/product/roadmap.md).

## Server installation

Use the [versioned release assets](https://github.com/LucasJandrey5/roostmail/releases) and [production installation guide](docs/engineering/production-deployment.md) to run a server with HTTPS, persistent data and coordinated backups. The first release is early development; complete live Hostinger delivery validation remains pending. The commands below start the local development environment.

## Quick start

You need Docker with Compose and GNU Make. From a local checkout of this repository:

```sh
make dev
```

Open [localhost:3100](http://localhost:3100) and create the first administrator with your name, email, and password. Startup downloads dependencies, applies migrations, and waits for the services to be ready.

You can create accounts and configure inboxes without a provider key. To connect Hostinger, save a Mail API token. RoostMail discovers mailboxes and starts history, receiving and sending independently of Resend. Public HTTPS enables automatic callbacks; otherwise RoostMail polls for new mail. See [Hostinger setup and live validation](docs/platform/hostinger-integration.md). Resend credentials saved in Connections currently support sign-in notices only.

Startup schedules mailbox integration only when a Hostinger connection is saved. Each connection manages its own callbacks and leaves DNS/MX unchanged.

Old development schemas require `make dev-reset`. This erases development accounts, configuration and imported mail while retaining encryption-key volumes.

```sh
make logs               # Follow service logs
make stop               # Stop services and retain local data
make restart-backend    # Rebuild API and worker after Go changes
```

The defaults work without an environment file. Use [.env.example](.env.example) when you need a different port or local user IDs. See [local development](docs/engineering/local-development.md) for configuration, migrations, and recovery commands.

## Built with

| Layer | Technology |
| --- | --- |
| API and worker | Go, with a modular backend and durable provider operations |
| Web application | Next.js, React, TypeScript, and Tailwind CSS |
| Data and runtime state | PostgreSQL and Redis |
| Initial mail providers | Hostinger independent mail adapter; Resend sign-in notices |
| Local environment | Docker Compose and GNU Make |

```text
backend/    Go API, worker, migrations, and domain modules
frontend/   Next.js application, translations, and browser tests
api/        OpenAPI contracts
deploy/     Development and production Compose, ingress and backup units
docs/       Product, architecture, feature, and engineering notes
scripts/    Development checks and brand asset generation
```

See the [system overview](docs/architecture/system-overview.md) and [repository layout](docs/architecture/repository-layout.md) for implementation boundaries.

## Contributing

Contributions can include bug reports, documentation, translations, tests, or focused pull requests. Start with [CONTRIBUTING.md](CONTRIBUTING.md), then check the [roadmap](docs/product/roadmap.md) before taking on a larger feature.

For host-side frontend checks, use Node 24.22.1 or a compatible newer 24.x patch and pnpm 10.13.1:

```sh
pnpm --dir frontend install --frozen-lockfile
make check
```

`make check` runs Go tests, translation checks, static checks, and production builds. Browser and service integration checks are separate; [testing](docs/engineering/testing.md) explains which commands to run for each change.

Write code and documentation in English, and keep documentation up to date when behavior changes. Interface text lives in translation catalogs, with English as the default and Brazilian Portuguese also available. More languages can be added through the internationalization setup.

## Documentation

- [Documentation home](docs/index.md): start here, or open `docs/` as an Obsidian vault.
- [Product scope](docs/product/scope.md): the first version and its boundaries.
- [Inbox permissions](docs/features/inbox-access.md): roles and access rules.
- [Mail synchronization](docs/platform/mail-synchronization.md): local history and provider integration.
- [Brand assets](docs/product/logo-assets.md): the official logo and vector downloads.

Coding assistants should also read [AGENTS.md](AGENTS.md).

## License

Copyright 2026 RoostMail contributors.

RoostMail is licensed under the [Apache License 2.0](LICENSE). Third-party components retain their own licenses. See the [license decision](docs/decisions/open-source-license.md) and [publication status](docs/engineering/open-source.md).
