---
title: Skill Usage
type: subject
status: accepted
tags:
  - engineering
  - assistants
  - skills
---

# Skill Usage

## Purpose

Define when assistants must use the installed skills while working on RoostMail. These are accepted project rules. Skill availability depends on the assistant session; a skill stored on disk is not proof that its tools or integration are connected.

## Selection rules

1. Always apply `token-efficiency`, including for questions and documentation-only tasks. Load the repository copy once at session start and keep it active throughout the session.
2. Before domain work, select the rows below that match the actual request or the work needed to fulfill it. Read each selected skill's `SKILL.md` and only the references required for that task. Explicit user invocation also selects a skill, subject to its availability and scope.
3. Do not load the whole catalog for an ordinary task. A provider name appearing in an inventory, example, or stack list does not by itself turn the task into work on that provider. Inspecting a skill to analyze its instructions does not run its workflow.
4. Use the locations exposed by the current session. If a required skill is missing, search configured skill locations, disclose the missing capability, and continue independent work. Do not install unrelated skills, claim a missing workflow ran, or replace the accepted stack because a tool prefers another one.
5. Skill use does not grant permission to send messages, publish, create external records, or perform other actions outside the user's task. Read-only review skills remain read-only. Full audits apply only to their specified audit requests.
6. Update this note when the skill set or its triggers change. Use the documentation workflow for every task and report the relevant notes checked or updated.

## Core engineering skills

The trigger in each row requires the skill. Boundaries keep the selected workflow proportional to the task.

| Skill | Required use | Scope and boundaries |
| --- | --- | --- |
| `token-efficiency` | Every session and every task. | Use the bundled [SKILL.md](../../.agents/skills/token-efficiency/SKILL.md). Preserve required context, verification, and documentation work. |
| `impeccable` | Design, build, change, refine, or review a frontend interface, including layout, UX copy, accessibility, responsive behavior, motion, and visual quality. | Follow its context and relevant playbook. Preserve the existing design for refinements. Use its bounded visual verification workflow. Backend-only work does not select it. |
| `ui-ux-pro-max` | UI structure, visual choices, interaction, components, design systems, and UX or accessibility quality checks. | Use a targeted domain or stack search for a focused task; use design-system search for a new surface or broad visual direction. Preserve accepted project and design decisions. |
| `security-audit` | Security questions, vulnerability investigation, focused security reviews, and work changing trust boundaries such as authentication, inbox authorization, webhook verification, or secret handling. | Use guidance mode for focused work. Run the full workflow only for an explicit codebase audit, pen test, comprehensive security review, or requested audit report. Its source review is read-only; fixes remain a separate implementation step. |
| `audit-tests` | A requested test audit, test-quality review, coverage-gap investigation, traceability review, or full testing sweep. | Diagnostic workflow; ordinary test writing or running checks uses the testing note. Respect its artifact and policy ownership rules. If its harness or `implement-tests` handoff dependency is unavailable, report the gap rather than claiming completion. |
| `resend` | Resend API or SDK work, email sending and receiving, templates, webhooks, domains, delivery events, account resources, or a request about Resend. | Load the relevant reference; preserve idempotency, webhook verification, and secret handling. Match examples to the confirmed Go backend instead of introducing a different stack. |
| `resend-cli` | Before running a `resend` terminal command, scripting the CLI, or sending or previewing React Email through it. | Also use `resend` for the provider behavior. Check CLI availability and follow its noninteractive flags. Loading it does not authorize a real email send. |
| `humanizer` | Rewriting or reviewing prose for natural voice, removing AI writing patterns, or an explicit humanization request. | Preserve supported facts and the writer's intent. It does not replace technical documentation conventions or require rewriting unrelated text. |
| `openai-docs` | Questions or implementation work about OpenAI products, APIs, models, Codex configuration, skills, or troubleshooting. | Follow its current official-source workflow. Ordinary application work that merely mentions Codex does not select it. |
| `skill-creator` | Creating or changing a reusable skill's instructions or supporting resources. | Use for maintaining the bundled `token-efficiency`. An inventory or routing-note edit alone does not require creating another skill. |
| `skill-installer` | Listing installable skills or installing a skill from a supported curated or repository source. | Distinguish installable skills from the skills already available. Inventorying installed skills does not authorize installation. |

## Overlapping workflows

- For frontend work, use `impeccable` to understand the project and choose the workflow, and `ui-ux-pro-max` for the applicable UX and implementation guidance. A small fix uses focused guidance from both; it does not require a new design system or a redesign.
- Resend CLI work uses `resend` for email semantics and `resend-cli` for terminal behavior. Add focused security guidance when the work changes a trust boundary.
- Routine checks follow [testing](testing.md). Select `audit-tests` for an audit request; select `security-audit` for security work. Do not turn every implementation task into either full audit.
- Choose document and design skills by the requested output and destination. Local Markdown notes follow [documentation conventions](documentation-conventions.md). Canva, Google Docs, ChatGPT Pages, and exported document formats have separate workflows below.
- Use one active `visualize` implementation from the session. Two cached versions do not require running the same workflow twice.

## Images, documents, and visual explanations

| Skill | Required use | Scope and boundaries |
| --- | --- | --- |
| `imagegen` | Creating or editing bitmap assets, illustrations, photos, textures, mockups, or transparent cutouts. | Use code or vector editing for existing SVGs, code-native visuals, and established icon systems. Follow the skill's built-in image generation route by default. |
| `visualize` | Explanations, comparisons, simulations, diagrams, or data exploration that materially benefit from an interactive visual in the conversation. | Skip visuals for simple facts and edits. Use standard plotting tools for static scientific or publication figures. |
| `documents:documents` | Creating, editing, redlining, commenting on, or laying out local Word or `.docx` artifacts. | Render and visually verify the artifact. Native connected Google Docs uses `google-drive:google-docs`; repository Markdown uses documentation conventions. |
| `pdf:pdf` | Reading, creating, filling, or editing PDFs where layout or form behavior matters. | Use extraction and rendering as required and visually verify generated layouts. |
| `presentations:Presentations` | Reading, creating, or editing slide decks, PowerPoint, `.pptx`, or Google Slides. | Coordinate native reference-deck work with `google-drive:google-slides`; preserve the requested output format. |
| `spreadsheets:Spreadsheets` | Creating, editing, analyzing, charting, or recalculating spreadsheet files or Google Sheets. | Coordinate native connected ranges with `google-drive:google-sheets`. An active Excel session uses the live-control skill. |
| `spreadsheets:excel-live-control` | Controlling an open Microsoft Excel workbook through a connected session or continuing an established live Excel task. | An Excel app tag or established live task selects this route. Standalone files and Google Sheets use the corresponding file or native skills. |
| `template-creator:template-creator` | Creating or changing a reusable personal artifact-template skill from a reference artifact. | A one-off artifact made from a template uses that artifact's skill. General coding skills use `skill-creator`. |

## Canva

Read `canva:canva-agent-guide` for a design deliverable, then use the specialized workflow matching the request. Apply its destination guidance without moving repository documentation or application work into Canva.

| Skill | Required use | Scope and boundaries |
| --- | --- | --- |
| `canva:canva-agent-guide` | Creating, editing, reviewing, resizing, importing, exporting, or producing a visual design deliverable; selecting a Canva workflow; or Canva tool questions. | Entry point for the Canva family; load only the relevant specialized skills afterward. |
| `canva:canva-autofill` | Filling a brand template or tagged design with supplied copy, data, charts, or media. | Prefer it when a suitable tagged brand template exists. |
| `canva:canva-bulk-create` | Generating a design for each row or item in tabular data using a template. | Coordinate with autofill; preserve row-to-design mapping. |
| `canva:canva-brand-check` | Checking a design against a brand kit. | Read-only brand compliance review. |
| `canva:canva-design-feedback` | Critiquing visual hierarchy, layout, readability, consistency, or messaging in a design. | Read-only feedback. Requested fixes use the edit workflow. |
| `canva:canva-edit-design` | Changing text, media, formatting, positioning, dimensions, or the title of an existing Canva design. | Shared edit engine for other Canva workflows. |
| `canva:canva-implement-feedback` | Applying review comments or reviewer feedback to a design. | Use the edit engine for clear changes and identify decisions that require the user's input. |
| `canva:canva-create-flyer` | Creating a new printable flyer, leaflet, or handout. | Existing flyer edits use `canva-edit-design`; row-based batches use autofill or bulk-create. |
| `canva:canva-instagram-post` | Creating editable Instagram posts, Stories, or carousels. | Use the campaign workflow when coordinated assets require adaptation. |
| `canva:canva-social-media-campaign` | Creating a coordinated social campaign from a brand, website, images, or an existing design. | Follow the campaign's multi-asset workflow rather than treating it as a single post. |
| `canva:canva-product-ad` | Creating a product advertisement around the user's product image or catalog item. | Verify product identity, price, and offer; use autofill for a tagged template. |
| `canva:canva-thumbnail-maker` | Creating YouTube thumbnails or thumbnail ideas from a video or stills. | Use real supplied frames and the skill's research workflow when available. |
| `canva:canva-resize-for-social-media` | Producing platform or dimension variants of existing Canva artwork. | Preserve the source and adapt each requested placement. |
| `canva:canva-cli` | Programmatic Canva REST work with local files or scripts. | Use when direct API or CLI operations are needed, rather than loading it for every design task. |

## Connected files and knowledge

The Atlassian skills below are exposed by the `app-6a83901dde988191b3f3cefdcc19acfa` plugin. Their short names identify the workflow; resolve the fully qualified name from the current session.

| Skill | Required use | Scope and boundaries |
| --- | --- | --- |
| `google-drive:google-drive` | Finding, organizing, sharing, exporting, or inspecting revisions of Google Drive files. | Use the content-specific skill for edits inside Docs, Sheets, or Slides. |
| `google-drive:google-docs` | Creating or editing native Google Docs through connected tools. | Local `.docx` artifacts use `documents:documents`. |
| `google-drive:google-sheets` | Inspecting or editing native Google Sheets ranges, formulas, rows, and charts. | Use precise ranges; coordinate spreadsheet analysis with `spreadsheets:Spreadsheets`. |
| `google-drive:google-slides` | Updating or following an existing native Google Slides deck as a template, reference, or prior-period source. | Use `presentations:Presentations` for a new deck without an existing native reference. |
| `google-drive:google-drive-comments` | Writing, replying to, or resolving comments on Drive files. | Anchor comments with evidence-backed location context; a review alone does not authorize posting. |
| `search-company-knowledge` | Searching or explaining company knowledge in Confluence, Jira, or connected internal sources. | Repository questions start with local documentation; external company knowledge is used when relevant to the request. |
| `capture-tasks-from-meeting-notes` | Extracting action items or creating Jira work from meeting notes. | Create external tasks only when requested; preserve assignees and source context. |
| `generate-status-report` | Producing project status reports from Jira work or publishing requested reports to Confluence. | A local status question does not automatically authorize publication. |
| `jira-sprint-dashboard` | A visual sprint, standup, delivery, WIP, planning, or closeout dashboard from Jira data. | Use the richest supported dashboard format that fits the task. |
| `spec-to-backlog` | Converting a Confluence specification into Jira epics and implementation tickets. | Preserve requirements and source links; creating the backlog must be in scope. |
| `triage-issue` | Checking reported bugs for Jira duplicates, investigating issue history, or preparing related bug records. | A repository bug fix alone does not require creating or commenting on Jira issues. |

## Pages, Sites, plugins, and pets

| Skill | Required use | Scope and boundaries |
| --- | --- | --- |
| `pages:write-page` | Creating or changing requested ChatGPT Page content, or its supported standalone-prose workflow. | Repository Markdown follows the established documentation format and destination. A selected Page alone does not authorize writing. |
| `pages:maintain-space` | Reconciling new evidence into existing Pages or a Space when upkeep is requested. | A direct correction uses `write-page`; ordinary chat drafts do not select upkeep. |
| `pages:organize-space` | Requested changes to Page or Space structure. | A narrow content edit does not require reorganization. |
| `pages:manage-schedules` | Reviewing or managing scheduled work attached to a Space or Page. | Create, change, or remove schedules only within the requested scope. |
| `sites:sites` | Building a new hosted website, changing an existing Sites project, publishing through Sites, or managing Sites hosting. | Keep local RoostMail application changes in this repository and its accepted stack. Sites hosting is used when it is the requested destination. |
| `sites:sites-remix` | Remixing an identified existing Site into a new Site. | Use the supplied source; a normal local frontend edit is not a remix. |
| `plugin-management:plugin-management` | Plugin discovery, dependencies, connections, removal, permissions, or finding access to an external service not covered by available tools. | Prefer existing capabilities and connected plugins; verify availability before claiming access. |
| `work-pets:create-pet` | Creating or repairing an animated ChatGPT Work pet or mascot sprite sheet. | Requires an established ChatGPT Pets context; standalone images use image generation. |
| `work-pets:pets` | Listing, inspecting, selecting, downloading, or deleting ChatGPT Work pets. | Real-world pets and pets in other applications are outside this workflow. |
| `work-pets:update-pet` | Changing an existing ChatGPT Work pet's metadata or sprite sheet. | Preserve the Pets validation and lifecycle workflow. |

## Installed files with restricted invocation

These files were present locally during the inventory but were not exposed in this session's available-skill catalog. Do not assume every assistant session can invoke them.

| Skill | Required use when available | Scope and boundaries |
| --- | --- | --- |
| `i-have-adhd` | Only an explicit `/i-have-adhd` request or an established active mode. | Its metadata disables automatic invocation. The mode persists until the user turns it off; do not infer a diagnosis or activate it from task complexity. |
| `review-agent` | A delegated read-only review of a specified code change. | It does not select itself for every implementation task and cannot authorize spawning an agent. Follow the session's delegation rules. |

## Implementation status and locations

- [AGENTS.md](../../AGENTS.md) requires the always-on skill and this routing workflow. [Assistant context](assistant-context.md) describes the shared loading path.
- [The bundled token-efficiency skill](../../.agents/skills/token-efficiency/SKILL.md) is a project-specific English adaptation of a local skill found in another repository. Its unrelated PHP commands, private project paths, and environment assumptions were removed. It is explicitly linked from the shared instructions and does not depend on another checkout being available.
- The inventory inspected 56 configured personal, system, and session-plugin `SKILL.md` files representing 55 distinct skill names on 2026-12-02. `visualize` had two cached versions. Adding the repository copy of `token-efficiency` brings this note to 56 distinct skills; two have the restricted availability described above.
- Personal/system sources were the configured `~/.codex/skills` and `~/.agents/skills` directories. Plugin sources were the skill directories exposed by this session, including the primary runtime artifact skills. Unselected marketplace checkouts and other projects' skills are not treated as active installations here.
- Only `token-efficiency` is bundled with this repository. The remaining skills and their tools are environment dependencies; check the current catalog rather than hard-coding machine-specific paths or plugin cache versions.
- The RoostMail name application updates the bundled skill's project-name description and this note's product references. Skill selection and operational routing are unchanged; the skill validator passed after the description change.

## Verification

The local inventory and source instructions were inspected to distinguish triggers, workflow overlaps, explicit-only invocation, and missing dependencies. Verification completed on 2026-12-02:

- The skill creator's `scripts/quick_validate.py` passed for `.agents/skills/token-efficiency`.
- Catalog comparison confirmed exactly one routing row for each of the 56 distinct skills in scope.
- All 45 relative Markdown links across the six changed files resolved, and whitespace checks passed.

These checks do not prove automatic discovery in separate Codex, Claude Code, or Gemini CLI sessions, and no external integration workflows were executed for this inventory.

## Related notes

- [Engineering index](index.md)
- [Assistant context](assistant-context.md)
- [Documentation conventions](documentation-conventions.md)
- [Local development](local-development.md)
- [Testing](testing.md)

## Sources

The installed skill descriptions, invocation metadata, and relevant `SKILL.md` workflow instructions are the source for the routing table. The always-on `token-efficiency` requirement is an explicit user decision; this note makes the other skill triggers mandatory within their stated scope.
