---
title: Shared Inbox Reading and Team Work Analysis
type: subject
status: superseded
tags: [product, email, collaboration, research]
---

# Shared Inbox Reading and Team Work Analysis

## Owner selection

After this analysis, on 2026-12-04 the owner rejected the added responsibility/workflow model and selected simple shared inbox reading with read/unread controls. [Shared inbox reading](../features/shared-mail-reading.md) is the current implemented behavior. The comparison below is historical research; its recommendations were not accepted.

## Purpose and status

On 2026-12-04, the owner paused implementation of individual, selection and all-read controls to reconsider reading semantics for several users working in the same inbox. This note compared personal reading, inbox-wide reading and shared work management. Its original recommendation was not accepted as a replacement for the [existing decision](../decisions/inbox-mail-storage-and-state.md).

No application code, API or migration was changed during the analysis itself. The later selected implementation is documented separately. External product documentation establishes examples of behavior, not comparative outcome measurements or proof of suitability for this team.

## Implementation at the time of research

- [The accepted decision](../decisions/inbox-mail-storage-and-state.md) requires personal reading and separately authorized shared organization. At research time, the owner was reconsidering that choice. The later explicit selection is recorded above.
- [Mail storage](../architecture/mail-data-model.md) has personal message reads and per-user/thread optimistic versions, with shared conversation folders and message favorites.
- [Go queries](../../backend/internal/mail/queries.go) read and write the authenticated user's state. [Status and summaries](../../backend/internal/mail/service.go) compute personal unread counts. Outbound messages are treated as read.
- [The display queue](../../frontend/src/features/mail/use-displayed-read.ts) marks available displayed inbound bodies read. [Reader behavior](../features/mail-reader.md) excludes collapsed, unfetched and off-screen bodies; a successful GET alone is insufficient.
- Administrators and read-and-send members of active inboxes have shared-organization authority; read-only members may update personal reading. That distinction is independent of provider sending readiness. See [inbox access](../features/inbox-access.md).
- Shared responsibility, work status, presence and editing-collision warnings are not implemented. Reading currently changes neither another user's state nor provider flags.

## Questions the interface must distinguish

| Question | Appropriate state |
| --- | --- |
| Have I seen this message? | Personal reading. |
| Has someone on the team seen this message? | Team visibility information, optionally derived from genuine display observations. |
| Has someone explicitly reviewed this incoming item? | Shared review/triage acknowledgment. |
| Who will handle this conversation? | Shared assignee. |
| Does this conversation still need work? | Shared work status. |

Opening or manually clearing an unread marker establishes neither responsibility nor resolution. An assignee establishes responsibility, but is not a technical lock against other senders. “Seen” is a UI observation or manual marker, not proof of comprehension.

## Alternatives

| Model | Advantages | Limitations | Suitable usage |
| --- | --- | --- | --- |
| Personal read/unread only | Preserves each person's place; observers cannot clear teammates' unread markers; existing implementation can be retained. | Different counters; no shared queue or ownership; duplicate work remains possible. | Everyone independently follows the same correspondence. |
| One shared read/unread state per message in an inbox | Common counters and familiar mailbox behavior; first viewer can clear the team's novelty indicator. | An incidental preview or bulk operation can hide work; no ownership or completion signal; one user can reset the team's marker. | Small teams that explicitly use “someone saw it” as their only coordination signal. |
| Personal reading plus shared assignee/work status | Separates personal context from team workload; supports handover, waiting and resolution; can grow incrementally. | More product and implementation work; labels and counters must clearly identify their meaning. | Several operators jointly handling inbound conversations. |
| Personal reading plus explicit shared review acknowledgment | Common triage queue with actor/time, without a complete work-management surface. | A reviewed conversation may still need action; responsibility remains unresolved. | A bounded first delivery when common triage is needed before assignment/status. |

“Everyone has read” is a poor default team rule: administrators can access every inbox and memberships change. Adding a colleague should not recreate the team's backlog, and removing one should not silently resolve it. “At least one person has seen it” is easier to define but still does not identify who will act.

## Recommendation for RoostMail

Use **personal reading as a secondary navigation aid and shared responsibility/work status as the team's operational model**. This is a product inference from the multi-user inbox requirement and the reference patterns below, not an already accepted requirement.

Keep the first work model small:

- Work status: `open`, `waiting`, `done`.
- Assignee: none or one currently eligible operator with inbox access.
- Open/unassigned appears as the team's unassigned queue; open/assigned appears as work with a responsible operator. There is no need to store a redundant fourth status for “assigned.”
- Waiting means a reply or other dependency is outstanding. Done means an operator explicitly considers work complete.
- New inbound customer activity reactivates waiting/done work under a defined live-arrival rule. A replay or old history import must not reopen work merely because it was ingested later.
- Sending a reply does not imply completion. “Send and complete” can be an explicit combined action when appropriate.

Example: Ana opens an email and leaves for a meeting. Her personal marker changes, but the conversation remains open/unassigned for Bruno. Ana takes responsibility; Bruno now sees Ana as assignee. Ana replies and marks it waiting. A new customer response reopens the work. An operator later completes it. A shared read bit alone cannot represent these transitions.

This does not require introducing SLA, routing, automatic assignment, tickets, custom workflows or a help-desk redesign. Start with shared responsibility and open/done if waiting is not yet needed. Keep current folders separate from work status: Archive is organization, and Sent is an overlapping mail view, not a resolution state.

If the near-term goal is strictly a common “already reviewed” queue, use explicit shared review acknowledgment as the smaller first step. Label it as review for the team and retain personal reads. Do not automatically promote every observer's body view to a shared acknowledgment. This is a narrower compromise; it does not solve assignment or completion.

Do not initially add an inbox-level switch between multiple reading models. Configurable semantics would complicate counts, permissions, API contracts and mode-change migration before the team has established its workflow.

## Consequences for the requested controls

The original row, selection and adjacent-to-Refresh placements remain viable, but the affected state must be explicit:

| Action | Recommended meaning |
| --- | --- |
| Mark read/unread | Personal navigation state; accessible names/help must identify that scope. |
| Mark selected read | Changes only the user's marker for inbound messages in those conversations at the operation's cutoff. |
| Mark all read beside Refresh | Clears only personal reading within an explicitly named scope; does not acknowledge, assign or complete team work. |
| Shared review action, if delivered | Explicit acknowledgment for the team; supports individual and selection operations with actor/time. |
| Take responsibility / Complete / Reopen | Changes shared operational state under shared-organization authority. |

If the requested “mark all seen” is intended to clear the team's queue, it must be presented as a shared review action rather than silently updating every person's reads. Bulk review is not evidence that each message was displayed. No mark-all-read control should complete work as a side effect.

Choose one scope for “all”: current folder, current search results, or entire inbox, and name it in the interface. Avoid a visually unqualified button that clears unrelated folders. Page selection and all matching conversations are distinct operations. Search matches a message but displays a conversation, so define whether an action targets matched messages or every current inbound message in matched conversations.

## Proposed technical rules

These are design requirements for a future implementation, not implemented routes, tables or checks:

1. Retain personal read records. Model shared workflow separately per local inbox/conversation. Keep provider read flags separate; two-way synchronization needs its own conflict policy.
2. Enforce shared changes in Go with current inbox access and shared-organization authority. Read-only viewers may retain personal reading without implicitly modifying team work. Reading an inactive inbox must not enable shared operational actions.
3. Persist actor, server time, previous/new shared state and an operation identifier atomically. Manual or bulk markers must not be reported as genuine display receipts. Current personal-read storage cannot be assumed to provide immutable view history.
4. Use optimistic shared versions for assignment/status/acknowledgment. If two users take an unassigned conversation, one succeeds and the other receives the current state. Assignment and presence do not by themselves prevent simultaneous replies; sending intent/collision policy remains separate work.
5. Freeze bulk targets and the relevant committed ingestion cutoff on the server. Later messages remain new/unread. The existing snapshot mechanism is a useful pattern; simply iterating current browser pages is insufficient.
6. A large asynchronous operation must keep a stable target/cutoff across retries, report progress/failure and recheck authority. A retry must not expand into new arrivals. Set-based synchronous writes may suffice for smaller bounded workloads; measure before introducing jobs.
7. An explicit mark-unread intent must survive while that conversation remains open; automatic display effects must not immediately reverse it. Shared reopen/review actions need the same precedence protection if automatic behavior is later added.
8. Shared changes must refresh authorized clients' rows, counters and assignment/status displays. Extend [live update semantics](../features/mail-live-updates.md) without discarding the current safe reader snapshot or publishing private bodies.
9. Team counters should name their unit and meaning, such as open conversations or unassigned conversations. Personal unread messages/conversations remain separate; never silently replace one with the other. Pending workload excludes spam/trash by default unless a deliberately defined view includes them.
10. Undo must be an explicit conditional inverse operation tied to versions, not a replay that overwrites a colleague's later action. History import, reassignment, revoked assignees and initial rollout require defined policies.

## Migration and bounded delivery

Existing personal reads do not prove shared review, responsibility or completion. Do not infer “done” from “read by any user,” a sent reply, Archive, or provider flags. Define an initial team-work baseline and make legacy-history classification visible; avoid surprising operators with every historical message as new operational backlog. Keep personal data while the new model is evaluated.

Suggested sequence:

1. Agree on whether the immediate product goal is common awareness, explicit triage or handling work. The recommendation assumes operators jointly handle mail; if everyone only consults announcements, personal reading alone remains appropriate.
2. For shared work, add take/assign and complete/reopen with a clearly labeled shared queue; retain personal read/unread and the requested bulk controls with explicit scope. Waiting can follow without adopting a full support platform.
3. Add optional “seen by” information only if it addresses a real coordination need. Distinguish actual body display from manually marked/bulk-cleared state; define visibility and retention before exposing staff activity.
4. Add presence or reply-collision warnings only if simultaneous composition is an observed problem. Neither read model alone prevents duplicate replies.

If shared review is selected instead, deliver its minimal acknowledgment/actor/time model first and leave assignment/status explicitly unimplemented. Do not imply that both alternatives have been approved.

## Verification and limits

On 2026-12-04, source inspection checked the actual personal-read queries, status capability calculation, display queue, inbox authorization documentation and existing accepted decision. Official Missive, Front, Google and Help Scout pages below were consulted. The Microsoft source is a dated Q&A response including a Microsoft employee's reported test, not a current normative product specification.

Only documentation was changed. Local relative file links and whitespace were checked. No application tests, live provider operations, team-user interviews or comparative usability measurements were run for this research. Any future implementation must test cross-user/inbox isolation, read-only behavior, revocation, competing assignments, new arrivals during bulk writes, import/replay, undo conflicts, same-open unread precedence, authorized live counts and partial failure/retry.

## Open product choices

- Confirm operational workflow versus common awareness as the immediate goal.
- Choose the meaning and scope of the adjacent-to-Refresh action.
- Select the initial shared-work/history baseline and eligibility of assignees.
- Decide whether view receipts are needed at all; do not infer this from a request for read/unread controls.

## Related notes

- [Product index](index.md)
- [Inbox mail storage and collaboration state](../decisions/inbox-mail-storage-and-state.md)
- [Mail reader](../features/mail-reader.md)
- [Mail navigation](../features/mail-navigation.md)
- [Inbox access](../features/inbox-access.md)
- [Local mail data model](../architecture/mail-data-model.md)

## Sources

Official product documentation consulted on 2026-12-04:

- [Missive conversations FAQ](https://missiveapp.com/docs/core-features/conversations/faq): explicitly personal unread state; team triage uses assignment/closing. This is the closest direct explanation of the tradeoff.
- [Missive collaboration](https://missiveapp.com/docs/core-features/conversations/collaboration): individual reading indicators and internal read receipts.
- [Front participant menu](https://help.front.com/en/articles/2258): participant-specific read status and last-read visibility.
- [Front shared inbox tabs](https://help.front.com/en/articles/2159): shared unassigned/assigned/open organization; optional ticketing waiting/resolved views.
- [Front support workflows](https://help.front.com/en/articles/2206): assignment and collision detection support coordination separately from reading.
- [Google Groups Collaborative Inbox](https://support.google.com/a/users/answer/10375787?hl=en): take/assign conversations and mark completion, duplicate or no-action-needed; these are Google Groups features, not claims about ordinary Gmail unread semantics.
- [Gmail delegation](https://support.google.com/mail/answer/138350?hl=en): delegation grants access to read, send and delete mail; this page does not establish a per-person unread model.
- [Help Scout conversation statuses](https://docs.helpscout.com/article/11-understand-conversation-icons-and-colors): active/pending/closed, assignee and reactivation on customer reply.
- [Microsoft shared mailbox Q&A](https://learn.microsoft.com/en-us/answers/questions/138144/question-regarding-the-read-or-unread-mark-in-outl): historical 2020 evidence of shared read state, illustrating a different mailbox model; not used to assert all current Microsoft configurations behave identically.

The proposed state names, delivery order, bulk semantics and permission policy are RoostMail recommendations. They are not requirements imposed by these vendors.
