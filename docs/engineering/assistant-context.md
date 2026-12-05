---
title: Assistant Context
type: subject
status: implemented
tags:
  - engineering
  - documentation
---

# Assistant Context

## Purpose

Give coding assistants a consistent starting point without duplicating product and implementation details across instruction files.

## Entry points

| File | Role |
| --- | --- |
| `AGENTS.md` | Shared repository instructions and Codex entry point. |
| `CLAUDE.md` | Claude Code entry point; imports `AGENTS.md`. |
| `GEMINI.md` | Gemini CLI entry point; imports `AGENTS.md`. |
| `frontend/AGENTS.md` | Frontend-specific framework guidance, with links back to shared instructions and the documentation home. |
| `docs/index.md` | Documentation home, linked directly from every assistant entry point. |
| `PRODUCT.md` | Confirmed product context, linked to the detailed scope notes. |
| `DESIGN.md` | Provisional interface conventions; reach it through the frontend subject note. |

Each assistant reads the central index, selects the relevant category, and reads the subject notes needed for the task. Reading a linked note is an explicit workflow instruction; a Markdown link alone does not guarantee automatic context loading.

At session start, every assistant loads the bundled [token-efficiency skill](../../.agents/skills/token-efficiency/SKILL.md) and applies it to every task. Before domain work, follow the mandatory [skill usage rules](skill-usage.md) and load the applicable skill instructions from the current session's catalog. The repository link makes the always-on instruction available even when automatic skill discovery differs between tools; other skills remain environment dependencies.

Every task follows the required documentation workflow in [shared instructions](../../AGENTS.md) and [documentation conventions](documentation-conventions.md): consult the relevant notes before work, reconcile changes and findings before completion, and report the documentation checked or updated with verification evidence.

For a ChatGPT conversation or another tool without repository access, attach the shared instructions and relevant notes, or provide them through that tool's supported context mechanism. Do not assume every chat product discovers files on disk.

## Maintenance

Keep general working instructions in `AGENTS.md`, and keep tool-specific loading syntax in its adapter file. Do not duplicate architecture or feature definitions there. When adding another assistant, add a small adapter only if its actual loading convention requires one.

## Implementation status and locations

The three entry files exist at the repository root and point to the documentation home. Their paths and links are checked locally. They have not been exercised in separate Claude Code or Gemini CLI sessions.

## Sources

- [Codex project instructions](https://developers.openai.com/codex/guides/agents-md/)
- [Claude Code memory and imports](https://code.claude.com/docs/en/memory)
- [Gemini CLI context files](https://geminicli.com/docs/cli/gemini-md/)
- [Gemini CLI file imports](https://geminicli.com/docs/reference/memport/)

These sources document each tool's instruction loading; the common navigation workflow is a project convention.
