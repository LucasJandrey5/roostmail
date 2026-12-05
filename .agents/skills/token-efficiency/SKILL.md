---
name: token-efficiency
description: Keep context and tool output focused in RoostMail. Apply at the start of every session and throughout every task, including questions, implementation, reviews, investigations, and documentation-only changes.
---

# Token Efficiency

Keep this skill active for every task in this repository. Load it once at session start; reuse the instructions already in context.

- Start with the [documentation home](../../../docs/index.md), then the relevant category and subject notes. Use their actual code locations before searching broadly. Broaden the search when the notes do not cover the task or disagree with the implementation.
- Use `rg --files` for file discovery and scoped `rg -n` searches to locate symbols. Check file size before loading a large file, then read the relevant ranges with enough surrounding context. Read a whole file when it is short or the task requires understanding it in full.
- Batch independent searches and reads in parallel. Keep dependent operations, edits, approvals, and adaptive follow-ups sequential.
- Limit noisy output at its source. Select relevant log ranges, test targets, metadata fields, and diff paths. Preserve command exit status and enough failure detail to diagnose problems; filtering output must not conceal failures.
- After editing, inspect the relevant diff and run focused validation. Avoid rereading an entire file solely to confirm an edit applied. Use a saved baseline or a diff against an empty file for untracked files when needed. Reread when new evidence, concurrent edits, or lost context makes it necessary.
- Run checks appropriate to the change and all required gates. Broaden testing when failures, new changes, or unresolved risks justify it. Token savings never justify skipping documentation updates, authorization checks, necessary context, or verification.
- Follow the repository and session rules for delegation. Do not use exploratory agent fan-out merely to reduce context.
- Keep progress updates and final responses concise while preserving the outcome, relevant evidence, limitations, and required documentation report. Provide full output when the user requests it or it is needed for correctness.

This repository uses Go, Next.js, PostgreSQL, Redis, and Resend. Resolve commands through the current development and testing notes; do not import runtime commands or paths from another project.
