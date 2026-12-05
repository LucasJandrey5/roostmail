# Contributing to RoostMail

Thanks for helping build RoostMail. Bug reports, documentation improvements, translations, tests, and focused code changes are welcome.

The project is in early development and licensed under the [Apache License 2.0](LICENSE). See the [publication status](docs/engineering/open-source.md) for repository availability.

## Find a place to start

Read the [documentation home](docs/index.md), [product scope](docs/product/scope.md), and [roadmap](docs/product/roadmap.md). Subject notes distinguish implemented features from planned work.

Search existing issues and pull requests before starting. For a substantial feature, dependency, or architectural change, open an issue describing the problem and proposed approach first. Small fixes and documentation improvements can go directly to a pull request.

For a bug report, include the commit or version, relevant environment, reproduction steps, expected behavior, and actual behavior. Use synthetic examples and remove credentials, invitation links, mailbox content, and other personal data from logs or screenshots.

## Run locally

Fork the repository on GitHub, clone your fork, and create a branch for your change. You need Docker with Compose and GNU Make:

```sh
make dev
```

Open [localhost:3100](http://localhost:3100) and create a local administrator. A Resend API key is not required for local account and inbox setup. See [local development](docs/engineering/local-development.md) for configuration and service commands.

Frontend checks use Node 24.22.1 or a compatible newer 24.x patch, and pnpm 10.13.1:

```sh
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend exec playwright install chromium
```

## Make a focused change

- Write code, comments, documentation, and translation keys in English.
- Update both `frontend/messages/en.json` and `frontend/messages/pt-BR.json` when changing interface copy. English is the default.
- Enforce inbox permissions in the Go backend for every operation. Administrators access all inboxes; members require explicit assignments.
- Keep credentials, real email content, local configuration, and generated build output out of commits.
- Follow existing patterns and keep the change scoped to the issue being addressed.
- Read [documentation conventions](docs/engineering/documentation-conventions.md), then update the relevant notes when behavior, APIs, configuration, or project structure changes. New subject notes belong in their category index.

Assistants must follow [AGENTS.md](AGENTS.md); frontend changes also follow [frontend/AGENTS.md](frontend/AGENTS.md).

## Verify your change

Run checks that exercise the affected behavior and report their actual results. The main code verification command is:

```sh
make check
```

It runs Go tests, catalog validation, Go vet, ESLint, TypeScript, and Go/Next.js builds. Service-dependent Go cases can skip in this command, so run the relevant integration suite when changing those paths.

| Changed area | Additional checks |
| --- | --- |
| Authentication | `make test-integration` and `make test-browser-auth` |
| Two-step verification | `make test-totp` |
| Inbox permissions | `make test-inboxes` |
| Provider configuration | `make test-providers` |
| Mail synchronization or history import | `make test-mail` |
| Translations | `make test-i18n` |
| Operational status or theme behavior | `make test-browser` |

Read [testing](docs/engineering/testing.md) for prerequisites, test isolation, and coverage limits. Browser checks need host dependencies and Chromium; some integration commands need the running development services. Use synthetic provider fixtures rather than live credentials.

For documentation-only changes, verify links, referenced paths, and commands against their implementation. Application builds are unnecessary unless the change affects the application.

## Commit completed work

Create a focused commit for each completed feature created or changed, including its tests and required documentation. Commit completed fixes, refactors, configuration and documentation tasks too. When a task includes several independent features, commit each one as it is completed. Check the staged diff and use a clear English commit message. The [assistant task-commit rules](docs/engineering/assistant-context.md#task-commits) also cover scope, verification and completion reporting.

## Open a pull request

Describe the problem, the resulting behavior, and how you verified it. Link the issue if there is one. Include screenshots for visible interface changes, relevant documentation updates, and any checks you could not run.

Keep review discussions respectful and specific. Explain tradeoffs, respond to feedback, and avoid unrelated formatting or refactoring in the same pull request.

## Contribution licensing

Unless explicitly stated otherwise, contributions intentionally submitted for inclusion in RoostMail are provided under the Apache License 2.0, as described in section 5 of [LICENSE](LICENSE). Preserve applicable third-party copyright, license, and attribution notices when contributing code or assets.
