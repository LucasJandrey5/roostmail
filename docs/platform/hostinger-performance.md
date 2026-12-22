---
title: Hostinger Latency and History Performance
type: subject
status: active
tags: [platform, hostinger, performance, verification]
---

# Hostinger Latency and History Performance

## Purpose and conclusion

Analyze the owner's 2026-12-04 request for near-instant Hostinger receiving and faster history, using the current implementation, official contract and bounded experiments. **Near-real-time receiving is feasible; instantaneous end-to-end delivery is not guaranteed by the inspected provider contract.** Several avoidable delays are local to RoostMail.

The initial investigation added reproducible tests and analysis. The owner subsequently authorized the optimizations described below. No public tunnel, DNS/MX change or test email was created. Historical measurements are retained with their original assumptions; they are not a live delivery guarantee.

## Initial installation observations (before optimization)

Read-only local PostgreSQL inspection found one saved Hostinger connection with seven bound mailboxes. All seven used `polling`, with `hostinger_https_required`; none had a verified callback or recorded callback arrival. A Mail API token is already configured and background ingestion is progressing. The immediate receiving prerequisite is a reachable public HTTPS origin, not another credential field.

A passive counter sample from 19:09:45.062 to 19:11:10.567 UTC observed local stored messages increase from **446 to 511**: 65 additions in 85.505 seconds, approximately **45.61 new local messages/minute**. This observes the existing mixed workload and includes historical mail; it is not a provider delivery-latency measurement, an API throughput ceiling or an import completion estimate. No token was decrypted or additional authenticated provider request issued for this observation.

Two content-error records and a history `provider_response` failure were also observed during the investigation. Their causes were not established from metadata; they must be distinguished from slow throughput. Stage states changed as the existing worker retried. Source addresses, credentials and message content were not included in the analysis output.

## Recorded pre-optimization bottlenecks

| Stage | Implemented behavior | Consequence |
| --- | --- | --- |
| Provider → installation | Webhooks require public HTTPS. Current installation cannot configure them. | Polling waits 60 seconds between receiving passes; processing/backoff adds time. Arrival can occur anywhere within that interval. |
| Idle worker → durable job | Worker checks again after a one-second sleep when no work is due. | A callback can wait nearly another second before processing, even when idle. |
| Receiving pass | List every folder; fetch the newest ten full raw messages per folder again, including already stored messages. | Work grows with folders and mailboxes; all lanes share the token budget. |
| Callback during a pass | Durable `requested` counter schedules a fresh pass after the current one finishes. | A new Inbox message can wait behind remaining archive/sent folders before Inbox is revisited. |
| Local storage → visible list | Visible unpaged lists/status refresh every 15 seconds. Open reader/search/continuation snapshots remain stable. | Fast ingestion alone does not make the browser update immediately. Hidden tabs/network failure can add further delay. |
| History scheduling | One global history claim; each source becomes due one second after each step, including page transitions. | A single active source spends significant time waiting. Other active sources can fill some gaps, so this is not a global one-message/second ceiling. |
| History enumeration | Pages contain ten entries although the API permits up to 100. | More listing requests, page checkpoints and scheduled transitions. |
| History verification | Two identical full raw-content/occurrence manifests are required. Raw bodies are fetched again in the second pass and periodic reconciliation. | At least two body downloads per message for stable initial coverage. It preserves identity evidence but costs requests/bytes. |
| Provider request budget | Redis spaces starts by at least 250 ms per token, approximately four request starts/second in steady state. | This is an application setting, not a published Hostinger allowance. Increasing workers alone cannot exceed that budget. |

[Worker loops](../../backend/internal/app/worker.go), [durable claims](../../backend/internal/providers/hostinger_worker.go), [scan/checkpoint behavior](../../backend/internal/providers/hostinger_scan.go), [Redis gate](../../backend/internal/providers/hostinger_rate.go), [HTTP page size](../../backend/internal/integrations/hostinger/client.go), and [browser refresh](../../frontend/src/features/mail/mail-workspace.tsx) were inspected for the initial findings. Their current optimized behavior is documented below and in the integration note; the table is retained as the measured pre-change baseline.

## Measured synthetic experiments

The [opt-in experiments](../../backend/internal/providers/hostinger_performance_test.go) use real disposable PostgreSQL schemas and unique synthetic token budget keys in real Redis DB 15. Provider HTTP is an in-memory transport with injected request latency. Samples below are single local runs, not p50/p95 measurements, production forecasts or live Hostinger results.

| Experiment | Current/control | Experimental comparison | Finding |
| --- | --- | --- | --- |
| Complete history of 12 messages across two pages, including both convergence passes; 100 ms injected HTTP latency | **33.779 s**, 32 HTTP calls, 24 raw fetches, 30 worker steps, 29 idle polls | **7.896 s** with the source's scheduled pause removed only inside the disposable test schema; same 32 calls, 24 fetches and 250 ms budget | **4.28× faster**, 76.63% less elapsed time in this single-source scenario. The protocol, two-pass verification and local deduplication remain identical. |
| Raw body retrieval only, 12 messages; 500 ms injected latency | **6.017 s**, sequential, 12 calls | **3.260 s**, maximum four fetch workers, 12 calls, same budget; three requests observed in flight | **1.85× faster** for network retrieval. This excludes durable import/identity/checkpoint work and cannot be multiplied directly by the previous gain. |
| Simulated callback hint after Inbox was processed, with ten archive messages still pending; 100 ms injected latency | Current receiving scheduler and 250 ms budget | **3.506 s** until the new Inbox message committed locally; 14 additional HTTP calls | Confirms delay inside the current receiving pass. No actual webhook delivery or browser rendering was timed; the browser can still wait for its 15-second refresh. |

The initial history experiment forced only disposable job due dates in its experimental branch; it had not yet changed production source/configuration. Its real Redis wait grew from 0.893 s to 4.073 s while total elapsed time fell, indicating the scheduler was leaving useful budget idle. All scenarios verify expected message/fetch counts; elapsed time itself is reported rather than asserted, avoiding machine-dependent timing assertions.

Run:

```sh
make test-hostinger-performance
```

[The script](../../scripts/test-hostinger-performance.sh) opts in explicitly and sets a 150-second overall timeout. Ordinary Go tests skip these timing scenarios. It requires running local PostgreSQL/Redis, uses existing cached dependencies/toolchain, removes its disposable schemas/budget keys, and neither resets development data nor uses saved credentials. The original measured run finished in 62.618 seconds including fixture setup. The updated experiment now exercises the production optimized scheduler and a counterfactual that reinserts the pause; it does not reproduce the complete old implementation.

## Bounded live read-only sample

After the synthetic investigation, the owner supplied a temporary token. The [read-only probe](../../scripts/probe-hostinger-performance.py) authenticated successfully and discovered seven accessible mailboxes. It made **27 successful authenticated requests**, with at least one second between request starts, while the existing installation continued working. It listed folders and compared the largest available folder, then fetched four messages of at most 1 MiB declared size twice. No provider writes, subscriptions, sends or local ingestion were performed. Raw content stayed in memory; only aggregate timings/byte counts and equality booleans were emitted. The temporary token file was removed after the run.

| Real API sample | Elapsed time | Requests / bytes | Result |
| --- | --- | --- | --- |
| First 100 entries, ten pages of ten | 10.0201 s | 10 / 53,806 | HTTP median 0.6619 s |
| First 100 entries, one page of 100 | 0.9737 s | 1 / 53,112 | HTTP median 0.6510 s; identical UID sequence |
| Four full raw downloads, one worker | 4.1061 s | 4 / 112,071 | HTTP median 0.6882 s |
| Same four downloads, two workers | 3.9512 s | 4 / 112,071 | HTTP median 0.5615 s; identical raw digests |

Stage elapsed time includes conservative pacing; HTTP time excludes that wait. Each stage ran once, sequentially, without an isolated network or randomized order. The approximately 10.29× metadata-enumeration improvement is **not** a 10.29× full-history speedup: both variants still need body retrieval, canonical ingestion and verification. The approximately 4% difference in the small raw sample does not establish a useful parallelism gain. Live testing deliberately did not raise the shared application's request budget or probe provider quota. These results complement, rather than replace, the synthetic latency-controlled comparison.

The initial Python-default-User-Agent request returned HTTP 403, as did an unauthenticated control. With an explicit `RoostMail-ReadOnly-Performance/1.0` User-Agent, the unauthenticated control returned 401 and the authenticated probe succeeded. That initial response was not evidence of a revoked credential; the underlying edge-filter policy remains unknown. The successful probe stops on any HTTP error (including 429), refuses redirects and enforces response-size bounds.

To repeat with Python 3.9+ and a private token file outside the repository:

```sh
python3 scripts/probe-hostinger-performance.py /private/hostinger-token
```

The probe reads mail data into memory but never prints content, mailbox addresses, provider identifiers or credentials. The experiment does not measure email transport, actual webhook delivery, browser appearance, complete import or continuously changing-folder correctness.

## Implemented optimizations and remaining evaluation

The follow-up implements the first five recommendations without another reset or a schema change:

1. **Provider callback configuration remains automatic.** Configure public HTTPS once through `APP_ORIGIN` or `HOSTINGER_CALLBACK_ORIGIN`; the existing manager configures each owned mailbox subscription. Actual activation still requires the installation's reachable origin. No event fields/signatures were invented or remote subscription created in this optimization task.
2. **Local browser push is implemented.** [Authorized SSE](../features/mail-live-updates.md) refreshes status and visible unpaged conversation lists after canonical commit. It preserves reader/search/continuation snapshots, live session/TOTP/inbox authorization and periodic recovery. Ingress buffering and streaming must still be checked on the eventual production HTTPS route.
3. **Worker wake-up and fresh receiving priority are implemented.** The callback transaction emits a PostgreSQL notification after durable work commits. A single worker listener wakes idle lanes immediately, with the one-second job polling retained as recovery. At this stage an event mid-pass started one fresh all-folder pass with Inbox first, then resumed the original saved page. [Migration 33](mail-receiving.md#priority-inbox-checks) now separates callback checks from full probes. Further events cannot recursively interrupt it or starve pending archive work. The callback remains an opaque hint.
4. **Artificial history pauses are removed under a weighted shared budget.** Redis retains 250 ms minimum request spacing per token and `Retry-After` cooldown. When foreground and history requests both wait, a repeating three-foreground/one-history schedule reserves receiving capacity and history progress. Either class uses idle capacity; cancelled/crashed waiters expire. This remains an application budget, not a Hostinger quota claim. Existing independent sending and generation fences remain.
5. **History uses pages of 100 and at most two simultaneous raw fetches.** Page entries are persisted before fetch; results apply in manifest order, with a checkpoint after each item. At most two 25 MiB response bodies are buffered concurrently; metadata size is not trusted as a hard bound. Each item still passes the common canonical ingest and occurrence checks. Existing pre-upgrade cursors without `page_size` retain ten-entry offsets until the next full pass. Two-pass raw verification and unambiguous move/UID-reuse handling remain intact.

**UID-range enumeration and differentiated verification remain evaluated alternatives, not shipped shortcuts.** The contract supports UID sets/ranges, but no UIDVALIDITY/global immutable identity or atomic snapshot is documented. Replacing offset enumeration needs bounded ranges with a pinned upper UID plus live server semantics tests for deletions, moves and folder recreation. An open `last+1:*` must not be assumed to mean strict greater-than. Skipping known UIDs or dropping raw verification solely for speed can miss replacements or merge separate messages; metadata-first display needs its own provisional identity/read-state design.

### Post-implementation synthetic measurements

The updated opt-in run passed all five scenarios in 50.004 s including disposable fixtures. With 12 messages and 100 ms injected HTTP latency, the production history scheduler took **7.623 s**, 30 HTTP calls, 24 raw fetches, 16 worker steps and zero idle polls. The historical old-code sample took 33.779 s/32 calls/30 steps: approximately **4.43×** less elapsed time across these single local samples, not a provider forecast. Reinserting one-second pauses into the otherwise optimized implementation took 21.679 s, with the same 30 calls/24 raw fetches/16 steps; this isolates the current pause counterfactual rather than pretending to recreate old code.

A mid-pass receiving hint reached local commit in **0.748 s and three additional calls**, versus the previous 3.506 s/fourteen-call synthetic sample. This measures an already authenticated durable hint, not provider transport, actual callback latency or browser display. Raw-only sequential/four-worker experiments took 6.023 s/3.259 s at 500 ms injected latency under the same request-start budget; the shipped history fetch limit is two, not four. These values are single samples with machine/network-simulation assumptions, not SLA or p95 estimates.

The implemented improvements preserve token-only setup and avoid a second provider or mailbox password. Direct IMAP/IDLE is a separate possible architecture, not an assumed Mail API feature: official client configuration uses the full email address and mailbox password. Token authentication for direct IMAP and live IDLE behavior were not established; adding per-mailbox passwords would change the accepted setup experience.

## Live validation still required

A temporary token can support a bounded read-only sample of `/me`, paginated folder/message metadata, UID search and a small number of raw fetches. Use a private local file outside the repository with mode 600 or the existing encrypted connection workflow; never paste it into source, documentation, shell arguments or logs. Start paced, respect 429/Retry-After, and avoid quota probing while the installation is already importing.

A token alone cannot measure webhook delivery on a loopback installation. It also needs reachable public HTTPS and a controlled mailbox/message source. Observe timestamps separately for provider availability, callback arrival, durable job claim, authoritative content retrieval, local commit and browser visibility. Report distributions and sample counts; do not use email Date as a reliable acceptance timestamp. Record only safe timings/status/byte counts and sanitized payload shape, not bearer secrets or mail bodies.

A temporary token was supplied and used for the bounded read-only measurements above. No public HTTPS origin was supplied. No active real send, subscription creation, callback-header/payload observation, UID-search experiment or end-to-end delivery benchmark was performed. Import response/content failures remain a separate investigation before promising a completion time.

## Initial investigation verification

The three opt-in experiment groups (five scenarios) passed. A subsequent ordinary `go test -count=1 ./internal/providers ./internal/integrations/hostinger` with disposable PostgreSQL/Redis fixtures passed, and `go vet ./internal/providers` passed. Shell syntax, Python compilation, documentation properties/relative targets and whitespace were checked. That initial investigation changed no application/frontend code, schema, translations or API contract, and did not rerun browser checks. Follow-up implementation verification is recorded in [testing](../engineering/testing.md#hostinger-performance-implementation-verification).

## History efficiency and status review — 2026-12-07

The owner requested an analysis of faster history and clearer user feedback after a mailbox displayed **Failed** while its worker continued processing. This section records observations and recommendations, not an accepted implementation change. Application code, provider configuration and mail data were not changed by this review.

### Current local evidence

Read-only PostgreSQL samples at **19:02:12.166087** and **19:03:43.532942 UTC** observed the affected mailbox's current-pass count grow from **540 to 574**, against a provider-reported **612**. The latter sample confirmed **609 locally stored messages**. Installation-wide canonical storage remained **4,645** at both endpoints. These 91.367 seconds demonstrate repeated verification work and status inconsistency, not a representative import-throughput measurement or proof that every repeated fetch is unnecessary.

The mailbox remained `history_status='failed'`, `history_state='partial'`, `history_error_code='provider_response'` even when its durable history job had an empty error and zero attempts. Its persisted pass counter was **47**; that is a cursor counter, not a measured count of completed passes during this review. Three content-error records existed, all in one sent folder. Receiving had recently completed a scan but was labeled delayed because that scan encountered invalid content. Another mailbox had `history_status='failed'` with `history_state='complete'`, illustrating that a later reconciliation failure is different from missing initial history.

One failed local search-index queue item was also observed. Its cause was not investigated here; recurring search warnings are not evidence that history itself stopped. No credentials were decrypted, no message bodies were printed, and no additional authenticated provider requests were issued by this analysis. Existing background provider work continued normally.

### Confirmed implementation problems

- **Historical failure replaces current activity.** [Scan startup](../../backend/internal/providers/hostinger_scan.go) sets history running only when initializing a new full pass. [Job failure](../../backend/internal/providers/hostinger_worker.go) sets failed, but successful continuation of the saved cursor does not clear that status. The [summary](../../backend/internal/providers/hostinger_status.go) returns the stale source status rather than independent activity, coverage and retry facts.
- **Deterministic content failures prevent successful convergence.** The two-manifest condition additionally requires zero failures. A pass with content errors schedules another complete history pass after 15 minutes. Individual bad messages do not block processing other items, but recurring invalid messages prevent reaching complete and repeatedly incur whole-mailbox work. The precise parser rejection or oversized-response cause of the three observed errors remains unknown because storage collapses those cases into `hostinger_content_invalid`.
- **Known content repeats expensive local work.** After fetching and hashing raw content, an exact occurrence lookup can find an existing canonical identity, but the adapter still performs MIME parsing, image derivatives, ingestion and attachment persistence. [MIME conversion](../../backend/internal/mail/mime.go), [common ingestion](../../backend/internal/mail/incoming.go), [SQL ingestion](../../backend/internal/mail/ingest.go) and [file staging](../../backend/internal/mail/attachment_downloads.go) show avoidable-work candidates. The CPU, storage and SQL share of elapsed time has not been profiled.
- **Progress persistence has duplicate writes.** A history step saves the cursor after each applied item and again at the step end, alongside a separate progress update. The [cursor update](../../backend/internal/providers/hostinger_worker.go) writes the serialized pending page and manifest. Combining redundant end-of-step writes is a candidate; the per-item durable boundary and generation/lease fences must remain.
- **Receiving freshness and coverage share one warning.** A completed scan with any invalid message is marked delayed, as is a genuinely stale ready scan older than three minutes. Users cannot distinguish recent polling with exceptions from a receiving worker that has not completed recently.
- **The card cannot explain recovery with its present contract.** [HostingerConnection](../../frontend/src/features/providers/hostinger-connection.tsx) displays one stage string; counts and the last receiving scan are behind Details. The summary lacks current history error, active exception count, last progress and next retry. It polls every five seconds while mounted, including when the browser document is hidden, and ordinary badge changes have no live announcement. Existing serial requests and abort-on-unmount are useful safeguards.

The supplied screenshot and current source support these findings. Separate independent design and detector assessments found the existing card hierarchy, three independent stages, text/icons/colors and native Details disclosure worth preserving. The deterministic detector returned no findings; it does not verify correctness of runtime status semantics. The provisional usability score was **20/40**, with status visibility and error recovery weakest. Both reviewers attempted fresh local browser tabs, but the automation environment exposed no available browser; no live visual, contrast, keyboard or screen-reader verification is claimed.

### Recommended implementation sequence

1. **Expose truthful activity, coverage and freshness first.** Compute shared server-side facts for history and inbox status consumers: current phase, last committed progress, last successful reconciliation, retry eligibility/time and safe error classification, separately from retained local coverage. Do not equate a short claim gap with a stopped worker or infer liveness solely from count growth. Initial loading, validation of already available history, retry wait, paused access, partial completion and a failure requiring intervention need distinct meanings. Keep automatic retries; an active retry can show **In progress**, a scheduled retry **Trying again soon**, and a stable partial result **Completed with exceptions**. Never upgrade partial coverage to complete merely to remove a red badge.
2. **Make exceptions converge independently of full coverage.** Preserve failed occurrences in a verifiable manifest, allow two stable manifests to establish a completed scan with partial coverage, and schedule bounded per-item retries with backoff. Key deterministic failure knowledge by source generation, folder, UID, raw digest and parser version; retry when content or parser changes, and periodically verify remote changes. Do not sum historical error rows as current exceptions without proving that those occurrences still exist. Continue receiving independently. Add safe structured reasons for HTTP status/response validation, parse stage and size limits, without logging bodies, headers or secrets. These are proposed state/queue changes requiring migration and correctness design before implementation.
3. **Skip redundant local work after authoritative raw verification.** For an identical occurrence/digest with a verified canonical message and current parser/derivative version, avoid repeating MIME conversion and canonical writes. Preserve recovery for missing bodies, original files and previews, source/connection fencing, local shared reading, and ambiguous move/UID-reuse semantics. This reduces local work; it does not remove the raw download required by the current identity contract. Measure the benefit with attachment-rich fixtures before claiming a speedup.
4. **Reduce status and checkpoint overhead.** Consolidate duplicate cursor/progress writes while preserving every committed item. Pause status polling when hidden, refresh on visibility return, back off on failures and use a slower idle cadence. If existing authorized local events are extended to status-only transitions, coalesce them per connection/installation and retain polling recovery; the current mail-content event does not announce every job transition. Never add one stream per mailbox or poll the provider from the browser.
5. **Evaluate remote-work reduction separately.** Larger pages and two simultaneous downloads already ship. Keep the weighted request budget and honor provider cooldown: recent local history included `provider_throttled`. Increasing concurrency alone does not increase that shared budget. UID-range/incremental scanning and skipping known UIDs require provider-semantic validation; neither stable UID identity nor unchanged content follows from matching size/date/UID. Public HTTPS callbacks can reduce receiving delay, but do not fix invalid MIME or historical convergence by themselves.

### Proposed card behavior

Keep the selected mailbox-card layout and scoped semantic colors. Show a short activity line without requiring Details, for example **Importing history** / **609 messages available** / **Some messages need attention**, using independent server facts. Show **574 examined in this pass** only as scan progress, never as **574 of 612 imported** or a fabricated percentage/ETA. Repeated verification of already available history should be described as checking history rather than restarting an import.

When retrying, show the automatic next step and an accurate retry time when known. Receiving should expose the relative last completed check while reporting content exceptions separately. Keep callback configuration, provider codes and detailed counts under Details/Diagnostics. A failed status refresh must mark retained badges as potentially stale; the timestamp of the UI's last successful refresh is different from the last receiving scan. Use one polite, contextual announcement for meaningful stage transitions, not for every changing counter. Preserve English-default and Brazilian Portuguese catalogs, keyboard disclosure and narrow/dark layouts. Technical status remains in settings, as required by [Mail navigation](../features/mail-navigation.md).

These examples are proposed copy, not shipped UI. Any numeric exception count must come from verified active exceptions, not the historical table size. A manual retry control should be added only with a bounded, authorized, idempotent backend operation; reconnecting or resetting the installation is not a general recovery action.

### Verification and decision limits

The existing `make test-hostinger-performance` suite was rerun successfully: all five scenarios passed, package elapsed **48.284 s**, using disposable PostgreSQL schemas, isolated Redis DB 15 keys and synthetic HTTP. The current 12-message two-pass scan took **7.397 s**, **30 calls**, **24 raw fetches**, **16 steps** and zero idle polls. Reinserting one-second scheduler pauses took **20.896 s** with the same calls/fetches/steps. Raw-only sequential/four-worker samples took **6.019 s / 3.261 s** with 500 ms injected latency; the shipped download concurrency remains two. A mid-pass receiving hint reached local commit in **0.744 s**, with three additional calls. These are fresh reference measurements of existing code, not measurements of the recommendations, live Hostinger latency or production percentiles.

Before shipping the recommendations, verify failure → scheduled retry → resumed work, stable partial manifests, later parser/content recovery, generation changes and expired leases. Verify recent receiving with content exceptions separately from stale scans; unchanged raw fast paths must preserve attachment recovery, UID replacement/moves and shared read state. Benchmark mixed receiving/history, malformed and attachment-rich messages using HTTP/raw-byte counts, parse/preview time, SQL transactions/writes, limiter wait, reconciliation age and status-request counts. Require keyboard and announced status transitions, stale-response handling, hidden-tab recovery and both locales/themes at desktop and 320px. New recommendations remain unimplemented and unbenchmarked; application regressions and live visual checks were not run for this documentation-only analysis.

Documentation reconciliation checked this note against the integration, background jobs, navigation, selected Connections layout and recorded performance verification. The newly confirmed stale-status and content-retry behavior is recorded here rather than silently treated as the intended UX. Relative file links and scoped whitespace were checked before committing this review.

## Implemented review follow-up

The owner accepted the 2026-12-07 recommendations. [History progress and recovery](hostinger-history.md) records the implemented shared status projection, stable partial completion, independently bounded content retries, verified local-content reuse, consolidated checkpoints and visibility-aware settings refresh. The review above remains the pre-change evidence and proposal history. The follow-up does not increase provider request capacity or implement unverified UID-range shortcuts. Fresh synthetic timing does not establish a wall-clock speedup under the existing limiter; avoided canonical updates, convergent exception handling and reduced status requests are verified separately.

## Sources and related notes

- [Official Mail API OpenAPI](https://api.mail.hostinger.com/openapi/openapi.json), version 1.4.0 fetched read-only on 2026-12-04: `perPage` maximum 100, UID search sets/ranges, raw/text retrieval and rate-limit warning. No bulk mailbox export/change-stream endpoint or numeric latency/rate SLA was found in that specification.
- [Agentic Mail](https://docs.hostinger.com/emails/agentic-mail): HTTPS callbacks, token scope and automatic pause on repeated failures. [Message listing](https://docs.hostinger.com/emails/mail-api/messages/list-messages) and [search](https://docs.hostinger.com/emails/mail-api/messages/search-messages).
- [Hostinger email client configuration](https://www.hostinger.com/support/1575756-how-to-get-email-account-configuration-details-for-hostinger-email/): direct IMAP/SMTP settings and mailbox-password requirement.
- [Integration implementation](hostinger-integration.md), [synchronization](mail-synchronization.md), [jobs](background-jobs.md), [testing](../engineering/testing.md), [platform index](index.md).
