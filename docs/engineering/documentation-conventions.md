---
title: Documentation Conventions
type: subject
status: accepted
tags:
  - engineering
  - documentation
---

# Documentation Conventions

## Purpose

Keep project knowledge easy to navigate in Obsidian, GitHub, editors, and coding assistants. Each note owns one subject; indexes organize navigation instead of duplicating explanations.

## Structure and linking

- `docs/index.md` is the central entry point. Each category has its own `index.md`.
- Use descriptive lowercase kebab-case filenames and ordinary relative Markdown links with `.md` extensions. Obsidian supports these links, backlinks, and graph navigation.
- Link a note from its category index and add relevant relationships to other subjects. Use category-relative paths so repeated `index.md` names are unambiguous.
- Open `docs/` as the vault. There is no required `.obsidian/` configuration or community plugin. Configure new links as Markdown and relative paths in your local Obsidian preferences if desired.
- Keep editor workspace layouts and personal vault settings untracked.
- Root assistant entry files point to the documentation; they do not copy subject notes.

## Note contents

Use [the subject template](../templates/subject-note.md). Include purpose, expected behavior, implementation approach, current status, concrete code locations, verification, related notes, and sources where relevant. Use the sections that apply; navigation notes and decision records have their own format.

Every note has YAML properties: `title`, `type`, `status`, and `tags`. Types are `index`, `subject`, `decision`, and `template`.

| Status | Meaning |
| --- | --- |
| `active` | A maintained navigation note, reference, or reusable template. |
| `accepted` | A confirmed requirement, convention, or decision; it does not imply running code. |
| `proposed` | A recommendation that has not been accepted. |
| `planned` | A feature requirement awaiting implementation. |
| `implemented` | Behavior exists in code, with actual paths and verification recorded. |
| `superseded` | Retained history; link to its replacement. |

## Keeping notes accurate

Every task starts by consulting the relevant documentation and checking its requirements and status against the existing implementation. This applies to implementation, fixes, refactoring, reviews, and investigations.

Update documentation in the same task whenever changes affect project structure, architecture, features, behavior, APIs, data models, permissions, dependencies, configuration, setup, testing, decisions, or other documented project knowledge. Create a focused subject note and update the relevant indexes when the subject is not documented yet. Mark planned paths explicitly using code formatting; link actual files once they exist. Record what was verified and what remains unverified. Split a note when another subject develops its own rules or implementation.

Before finishing, compare the final changes and findings against the relevant notes, reconcile all documentation impacts, and verify affected links and actual code locations. If implementation and documentation disagree, inspect the code and report the discrepancy before updating the note. A task is not complete while required documentation updates are missing. The final response identifies the notes checked or updated and summarizes verification; when no update is needed, it explains why the existing notes remain accurate.

Record an accepted decision in its subject's decision note, explain the reason and consequences, and update the relevant indexes and open questions. Never interpret a recommendation or an unanswered question as approval.

## Implementation status and locations

Implemented as repository documentation: `docs/index.md`, category indexes, and `docs/templates/subject-note.md`. The mandatory task workflow is required by [shared assistant instructions](../../AGENTS.md) and referenced by [assistant context](assistant-context.md). Local checks confirmed the workflow is present in the shared instructions and documentation and that their relative links resolve. Application implementation remains separate.

## Sources

[Obsidian internal links](https://obsidian.md/help/links) documents Markdown links and wikilinks. The category layout, statuses, and maintenance workflow are this project's conventions.
