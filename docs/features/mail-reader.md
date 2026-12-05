---
title: Mail Message Reader
type: subject
status: implemented
tags: [features, email, frontend, security]
---

# Mail Message Reader

The [conversation reading review](mail-conversation-reading-review.md) records the repetition investigation and implemented message/quotation disclosures. Original stored content and message identities remain unchanged.

The owner selected **Cronologia compacta**, option 1 of the [history-navigation comparison](../product/conversation-history-proposals.md). The running reader now browses one chronological header list without earlier/later loading buttons; bodies are retrieved individually on expansion.

The [sender-avatar implementation](sender-avatars.md) supplies a Gmail-like header and cached decorative domain logos with immediate initials fallback. Images do not imply verified identity; BIMI and verification indicators remain future work.

## Scope and locations

Stage 5 of the [workspace plan](inbox-workspace-plan.md) connects conversation selection to the compact chronological header timeline. [MessageReader](../../frontend/src/features/mail/message-reader.tsx) uses the [typed local client](../../frontend/src/features/mail/api.ts) and preserves [navigation](mail-navigation.md), selected-row focus, and list scroll. A deep link loads its conversation independently of the current list page. All authorization remains in Go through the [mail API](mail-api.md).

In Rows layout, the reader replaces the conversation list at every width, with a persistent return toolbar and a content area filling the available panel width inside responsive gutters. The optional [Side by side layout](mail-navigation.md#navigation-and-layout) keeps the list visible beside the reader on wide screens and above it on narrower screens, selecting the first conversation automatically when none is explicitly selected. The return control closes the reader only in Rows; split layout retains the open conversation and focuses its list row. Switching layouts preserves the current reader snapshot. It shows sender, To recipients, localized date/time, the conversation subject and attachment metadata. At the owner’s request, the reader omits the message-count line and the Message details disclosure, including its repeated subject, Cc/Bcc/Reply-To fields and direction. The underlying metadata and reply addressing remain unchanged. At the owner’s request, HTML is preferred whenever available, with sender formatting and images displayed by default. There is no formatted/plain-text toggle. Text-only messages and safe fallback content remain readable. Empty, missing, oversized, and invalid content have distinct localized states. Attachments use compact cards with names, types, available sizes and authorized PNG/JPEG/GIF previews; original download controls remain unavailable.

Address-only senders appear once, without literal angle brackets in the avatar; a separate address appears only beside a distinct display name. Formatted bodies have 16px fallback padding and images retain their aspect ratio when constrained to the reader width. Sender CSS can override these document defaults. Plain-text bodies also fill the available width; sender-defined HTML template widths remain intact.

Address display names use readable UTF-8, including accents and non-Latin scripts. [MIME ingestion](../../backend/internal/mail/mime.go) uses [presentation formatting](../../backend/internal/mail/addresses.go) rather than serializing names back into RFC 2047 wire encoding. Names remain quoted to preserve commas and escaped characters for address parsing. Quoting escapes only quotes and backslashes, preserves Unicode spaces and replaces control characters with spaces; Go string-literal escapes are not valid substitutes for RFC quoted pairs. Existing encoded metadata is decoded when authorized list, reader and search-result responses are read; no reimport, metadata rewrite or read-state reset is required. Unsupported or malformed encoded addresses retain their original text. [Migration 16](../../backend/db/migrations/00016_mail_address_search.sql) separately requeues encoded address metadata so existing search projections use those same readable names.

Display-name decoding also handles encoded words embedded inside quoted names alongside ordinary text, such as an encoded first name followed by a surname and company. The address parser leaves those quoted words untouched, so the formatter explicitly decodes the parsed name before quoting it for the API. Decoding happens after mailbox parsing to keep decoded punctuation from changing the recipient address. Unknown charsets and invalid decoded UTF-8 retain the original name.

The [frontend address presenter](../../frontend/src/features/mail/address-display.ts) removes syntactic outer quotes and unescapes quoted pairs in single-address names for conversation rows, tooltips, reader headers and recipient details. Literal quotes, backslashes, commas and angle brackets within a name remain visible. Address-only senders display their address once. Unsupported address-list strings retain their original text. API values and reply inputs retain their parseable quoting; presentation strings are never reused as outgoing addresses.

Reply prefill selects actual mailbox components rather than the first angle-bracketed text in a display name. All explicit Reply-To addresses are retained; unsupported free-form lists are not guessed into a recipient. Reply subjects use one leading `Re:` even after repeated replies. [Composition](../platform/hostinger-integration.md#composition-replies-and-outcomes) still requires user submission and backend validation; this formatting behavior never sends a message by itself.

Opening a conversation still focuses its subject for navigation and assistive technology. The noninteractive heading has no input-like focus outline; keyboard focus on message expansion and other controls remains visible. Subjects retain the received text, including a literal `Re:` with no further title.

The [selected Miniaturas direction](../product/attachment-card-proposals.md) is implemented as [compact attachment cards and authorized image previews](attachment-previews.md). PNG/JPEG/GIF thumbnails and a keyboard-accessible modal use bounded local PNG derivatives; documents retain metadata and an independent download action. Older Hostinger originals are recovered through a coalesced background lane, independently of message-body snapshots and shared inbox reading. [Original downloads](../platform/attachment-storage.md) now work independently of previews; CID body-image resolution remains unavailable.

## Shared conversation Trash

The reader toolbar exposes [Delete conversation](mail-trash.md) outside Trash and Move to Inbox inside Trash. Delete moves the whole conversation to shared local Trash; stored bodies, attachments, favorites and read state remain available. Successful actions return to the refreshed list.

## Shared conversation archive

The reader toolbar exposes [Archive/Move to Inbox](mail-archive.md) after authorized conversation metadata loads. The action moves the whole conversation for everyone, preserves reading/favorites and returns an affected reader to the refreshed list.

## Shared inbox favorites

Each message header exposes a [shared inbox favorite](mail-favorites.md) control, including collapsed or unavailable messages. Star changes preserve expanded content and the opening message anchor. They do not change shared inbox reading, folder placement or provider flags.

## Pagination and recovery

The opening `message-headers` GET returns a body-free range of up to 50 headers around the explicit search/favorite anchor, otherwise the first shared unread inbound message or the latest message when all are read. It also returns the frozen total, range offset, focus ID, snapshot token and shared read version. The selected header and the final header start expanded. Other headers show sender, time, a bounded plain-text preview, unread state and attachment indication.

The timeline reserves space for every 50-header range. Intersection observers automatically mount/fetch nearby ranges; distant ranges retain their measured height and release metadata/body components. Loading and error placeholders retain the reserved height, avoiding a load/unmount loop when scrolling into an unloaded range. Focused ranges remain mounted; a keyboard-focusable range container can reveal unloaded headers without losing focus. Explicit expansion/collapse choices and confirmed shared reads survive range remounts. This bounds mounted headers and bodies to nearby/focused ranges; it does not download every body or background-fetch every metadata range. Range offsets can still cost database work in very long threads; production-scale capacity is not established.

An expanded header requests exactly its own local body using the same actor/inbox/thread-bound snapshot. Collapsing it or leaving its range cancels/discards pending content and unmounts the formatted frame. Reopening fetches again; there is no persistent body cache. Subject navigation focus uses `preventScroll` so the initial unread/search positioning is retained. Read success does not change expansion choices. New arrivals, including late historical inserts, stay outside the opened ingestion watermark. Reopen/reload to obtain a new snapshot. The legacy body-page API remains available for other clients.

Metadata/body failures have local retry; an invalid/expired snapshot requires explicit conversation reload. Session failures use the shared authentication redirect. Denied metadata/body/read requests clear the selected account's private region. Selection changes abort requests and discard obsolete responses. Shared authenticated mutations recheck cancellation and current selection after CSRF retrieval, before sending. An already committed write cannot be undone by aborting its response.

## Message and quotation disclosures

Each loaded message has a keyboard-accessible expand/collapse button, sender/time, shared unread indicator and attachment indication. Collapsed messages show a bounded preview and mount no body iframe or attachment details. The initial first unread message and the newest message, when loaded at the end of the snapshot, start expanded. An explicit search/favorite anchor also starts expanded. Other messages, including earlier pages, start collapsed. Expansion choices remain stable during the open session; a successful shared read save removes its unread indicator without collapsing the message. No body or choice is saved to browser storage.

[Quotation detection](../../frontend/src/features/mail/quoted-content.ts) folds only trailing reply history with recognizable structure. Plain text requires a localized reply attribution followed by trailing `>` lines. HTML recognizes trailing Gmail/Yahoo quote containers, cite-type blockquotes, or attributed blockquotes after sanitization. Unmarked standalone quotations, known forwarded material, quote-only bodies and quotations with subsequent unquoted answers remain visible. Ambiguous or unsupported formats retain their content, as do bodies with more than 100 quotation candidates. This is conservative structural detection, not a universal semantic reply parser; inline text inserted inside an otherwise recognized quoted container cannot always be distinguished from quoted text. “Show quoted content” restores the complete sanitized body; the original stored body is never changed.

The quote control stays in the parent interface, and sender markup remains in the existing opaque iframe. Folded HTML omits the quoted subtree from that frame, including its images, until revealed. A new frame must report readiness before it can qualify for automatic reading. Search/favorite anchors reveal the full sanitized body because the API supplies a message ID rather than a matching body offset. Replies remain attached to their explicitly expanded message and retain existing sending capability checks.

## Shared automatic reading

[The display-driven read queue](../../frontend/src/features/mail/use-displayed-read.ts) accepts only available, unread, inbound bodies that have readable text or a permitted image and have intersected the visible viewport after rendering. HTML must finish loading in its frame first. Hidden tabs, collapsed messages/previews, unavailable/empty bodies, off-screen bodies, outgoing messages, and unfetched pages do not trigger reading. Quoted copies never mark the original message read; only the expanded message's own local ID can enter the read queue. Opening a subject or fetching a page alone is insufficient. The current account capability also gates automatic reading; read-only members can change the same inbox marker when the backend grants that capability.

Writes contain explicit displayed `message_ids`, `is_read: true`, and the current shared `expected_read_version`; they never send a user ID or whole-thread snapshot target. Requests are serialized, use fresh CSRF, and update the list summary only from the successful server response. A newly loaded page cannot replace the queue's confirmed read version. Concurrent arrivals remain unread, so a conversation may retain its unread indicator after displayed messages are read.

The current-selection guard checks the Mail home pathname `/`, the selected inbox/thread, tab visibility and absence of legacy settings navigation both before requesting CSRF and before sending the write. It accepts canonical Mail URLs without `view=mail` as well as legacy links containing that parameter. The old parameter-only check blocked automatic reading on the canonical home despite a visible body; the pathname check corrects that mismatch with the implemented navigation routes.

A failed save keeps the bodies visible and offers an explicit retry in a single contextual announcement, without moving focus away from reading. A read-version conflict reloads the conversation and suspends automatic reading for that open session, preserving changes from another window. Returning to the list and opening again starts a new reading intent. Explicit shared read/unread controls and folder-scoped mark-all-read are implemented in [shared inbox reading](shared-mail-reading.md); shared folder actions remain future work. [Live list/status updates](mail-live-updates.md) are implemented separately and preserve the open reader snapshot.

## Untrusted content boundary

[The HTML renderer](../../frontend/src/features/mail/safe-body.ts) uses pinned DOMPurify 3.5.1 in the browser with an explicit HTML tag/attribute allowlist. It preserves email tables, inline styles, embedded style rules, classes, IDs, and image elements. The passive `type` attribute is retained only on `blockquote` elements so cite markers survive quotation detection. Sender scripts, event handlers, forms, embeds, SVG/MathML markup, refresh/base tags, and other active content are excluded. Only absolute HTTP/HTTPS and mailto links survive; credential-bearing and relative URLs are removed. Allowed links open a separate tab with `noopener noreferrer` and no referrer. Sanitized text remains available as an automatic fallback when the formatted content cannot be displayed.

Author styles are parsed through CSSOM. Style rules and nested media/supports rules survive; imports, font rules, custom properties, and declarations containing resource-loading functions are removed. This preserves layout, color, spacing, and typography while restricting image requests to permitted `img` sources. HTTP/HTTPS image URLs and base64 raster data images load automatically. Relative, same-application, credential-bearing, and unsupported image URLs are removed. Images without a permitted source, including unresolved CID images, are replaced with a compact localized unavailable-image label and any alternative text, inserted as text rather than HTML. Their original dimensions/styles are discarded. The application-owned frame script also replaces images that fail to load, including failures completed before the script starts. Labels alone do not qualify an otherwise unreadable body for automatic reading. Remote images load directly from the browser with no referrer; this includes tracking pixels and therefore no longer provides the original stage-5 remote-image privacy policy.

Sanitized markup is placed in an opaque-origin `srcdoc` iframe. The sandbox allows popups and script execution for an application-owned resize reporter, but never same-origin access. CSP permits only that reporter’s generated nonce; sender scripts and event handlers remain excluded. Frames, forms, fonts, connections, objects, and base URLs are denied. The parent accepts resize reports only from the current frame window, with opaque origin, the current random token, and a finite height. The frame expands to the body height and observes image/layout changes; the main reader supplies scrolling. Pathological heights are capped at 200,000px. Sender colors are preserved even when the surrounding application is dark, with a light document fallback and local font fallbacks. Email markup never enters the application’s DOM or style scope.

The original reply deferral is superseded by [Hostinger composition/replies](../platform/hostinger-integration.md); the current workspace exposes reply actions only when its account capability grants sending. CID body-image resolution remains unsupported; the separate authorized attachment-preview API does not inject its PNGs into sender HTML. Unavailable-image labels do not recover those bytes. CSS background images and external web fonts remain unsupported. Browser image failures are represented by labels rather than repaired. This policy preserves ordinary email formatting while keeping the active-content boundary.

## Verification

Original stage-5 checks are recorded in [reader verification](../engineering/testing.md#mail-reader-verification); the owner-requested rendering change is recorded in [formatted reader verification](../engineering/testing.md#formatted-reader-verification). No backend contract, data model, provider operation, or mail delivery behavior changes in this stage.

The follow-up [unavailable-image verification](../engineering/testing.md#reader-unavailable-image-verification) covers compact CID/failed-image fallbacks, address-only senders, responsive image proportions, localization and unread preservation. It uses synthetic messages rather than the private messages in the reported screenshots.

[Address presentation verification](../engineering/testing.md#mail-address-presentation-verification) covers MIME decoding, legacy authorized responses, search-result senders and reader heading/control focus.

[Mail home automatic reading verification](../engineering/testing.md#mail-home-automatic-reading-verification) covers canonical list clicks/deep links, successful unread-summary updates, legacy reader behavior and cancellation during CSRF lookup.

The owner-requested [full-width reader verification](../engineering/testing.md#full-width-mail-reader) covers panel-width geometry, responsive layouts and preserved HTML rendering.

## Sources

- [DOMPurify configuration and security guidance](https://github.com/cure53/DOMPurify)
- [Iframe sandbox, origin, and referrer behavior](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/iframe)

## Related notes

- [Mail API](mail-api.md)
- [Local mail data model](../architecture/mail-data-model.md)
- [Frontend structure](../architecture/frontend.md)
- [Internationalization](../architecture/internationalization.md)

## Opening search matches

[Search results](email-search.md) pass an authorized `anchor_message_id` to the opening header request. The backend returns the metadata range containing that message inside the same ingestion snapshot; the reader positions and expands that exact entry. Other metadata ranges load automatically through ordinary scrolling. Search/list excerpts do not mark reading, and skipped intermediate bodies are never loaded merely to reach the anchor. The existing displayed-body reading controls apply to whichever bodies are actually shown.

The selected chronology implementation and its current verification are recorded in [testing](../engineering/testing.md#compact-conversation-chronology).
