# Project instructions

## Start here

Always load and apply the repository's [token-efficiency skill](.agents/skills/token-efficiency/SKILL.md) at the start of each session and keep it active for every task, including questions, reviews, investigations, and documentation-only changes.

Read [the documentation entry point](docs/index.md) before working on the project. Follow its category links to the subjects relevant to the task.

Read [documentation conventions](docs/engineering/documentation-conventions.md) before creating or changing notes. Read [assistant context](docs/engineering/assistant-context.md) for the shared context workflow.

## Required skill workflow

- Before domain work, match the task against the mandatory [skill usage rules](docs/engineering/skill-usage.md) and read each applicable skill's `SKILL.md`. Explicitly requested skills must also be loaded. Apply only the relevant workflow and references; inspecting a skill for an inventory does not invoke its operational workflow.
- `token-efficiency` is mandatory for every task. Other skills are mandatory when their documented trigger matches the task. Use the overlap rules in the skill usage note when several skills apply.
- Use the current session's skill locations and capabilities; the bundled `token-efficiency` is available through the relative path above. If another required skill is unavailable, search the configured skill locations, report the missing capability, and continue work that does not depend on it. Never claim an unavailable skill was used.
- Skill selection does not expand the task, authorize external actions, or turn focused work into a full audit. Follow the user's scope and the applicable repository instructions.
- When skills are added, removed, or materially changed, update the skill usage note in the same task. Keep the detailed routing rules there rather than duplicating them across assistant entry files.

## Required documentation workflow

1. Check the relevant documentation before every task, including implementation, fixes, refactoring, reviews, and investigations. Use the central and category indexes to find the subject notes, and check their requirements and current status against the existing implementation.
2. Update the relevant notes in the same task whenever a change affects project structure, architecture, features, behavior, APIs, data models, permissions, dependencies, configuration, setup, testing, decisions, or any other documented project knowledge. Create a focused subject note and update the relevant indexes when a subject has no documentation yet.
3. Before finishing every task, compare the final changes and findings with the documentation. Reconcile all documentation impacts, verify affected links and actual code locations, and record verification evidence and anything that remains unverified. Follow the discrepancy rule below when documentation and implementation disagree.
4. Do not mark a task complete while required documentation updates are missing. In the final response, identify the documentation checked or updated and summarize verification. If no documentation update was needed, explain why the existing notes remain accurate.

## Required commit workflow

- Create a focused Git commit for every completed feature created or changed. Commit completed fixes, refactors, configuration and documentation tasks as well. When a task covers several independent features, commit each one as it is completed.
- Include the feature's related documentation and verification changes in the same commit. Follow the [task commit rules](docs/engineering/assistant-context.md#task-commits) before finishing; routine commits do not require another permission request.

## Working agreements

- Write code, documentation, comments, translation keys, and source copy in English. Interface text uses the English and Brazilian Portuguese catalogs; English is the default. See [internationalization](docs/architecture/internationalization.md).
- Keep each documentation note focused on one subject. Maintain the central and category indexes when adding or moving notes.
- Keep documentation synchronized with changes by following the required documentation workflow for every task.
- Distinguish accepted decisions, proposals, planned behavior, and implemented behavior. Proposed paths are not existing files.
- The confirmed stack is Go, Next.js, PostgreSQL, Redis, and Resend. The modular scaffold and its selected tooling are recorded in `docs/decisions/`; other proposals remain unresolved.
- Each installation serves one team. Administrators access every inbox; members need explicit read-only or read-and-send assignments.
- The initial product covers email and inboxes. Documents and Google Calendar remain future ideas.
- Enforce inbox permissions in the Go backend for every operation. Never rely on hiding frontend controls for authorization.
- Keep credentials out of source control, client bundles, logs, and documentation examples.
- Run checks appropriate to the change. Report checks that could not run; never describe planned checks as passing.
- When implementation and documentation disagree, inspect the code and report the discrepancy before updating the relevant note. Do not silently convert a proposal into an accepted decision.

## Current state

The foundation includes a Go API, local search/sign-in-notice worker with an independent heartbeat, migration command, Next.js workspace/status, PostgreSQL and Redis. Authentication, first-administrator setup, sessions, invitations, login audit, TOTP, inbox configuration/assignments, encrypted connection credentials/key rotation and administrator-configured provider-selected sign-in notices are implemented. Local mail queries, shared inbox reading, safe reader and PostgreSQL search remain implemented.

The [connection foundation](docs/architecture/provider-connections.md) implements provider-neutral mailbox mapping, canonical ingestion and independent connection/history/receiving/sending state. Legacy Resend provisioning/synchronization and IMAP/Hostinger migration flows were removed. Hostinger now implements independent discovery, callbacks/polling, resumable history and authorized composition/replies through incremental migration 14; synthetic verification and bounded live read-only API samples pass. History now uses 100-entry pages, two bounded downloads, prioritized request capacity and immediate worker wake-up; authorized local SSE updates visible mail while preserving reader/search snapshots. Live Hostinger HTTPS/send/receive validation remains pending. Durable observations, private bounded originals, UID-range receiving and partial search recovery are implemented through additive migration 32; see the [reliability plan](docs/platform/mail-reliability-plan.md). Resend full mail integration remains pending; validate Hostinger live before adding the next provider. Resend credentials currently support sign-in notices only. Start with `make dev`; incompatible old development schemas require the destructive `make dev-reset`. See [local development](docs/engineering/local-development.md), [testing](docs/engineering/testing.md) and the [accepted independent-provider direction](docs/decisions/provider-independent-connections.md).

Version 0.1.0 adds separate [production deployment](docs/engineering/production-deployment.md) and [release management](docs/engineering/releases.md), including compiled images and coordinated backup/restore. Development reset commands must never be used as production upgrades.
