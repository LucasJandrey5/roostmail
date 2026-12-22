import { APIError, authRequest } from "@/lib/api/auth";
import type { components } from "@/lib/api/schema";

export type Inbox = components["schemas"]["Inbox"];
export type Folder = components["schemas"]["MailView"];
export type MailStatus = components["schemas"]["MailStatus"];
export type Thread = components["schemas"]["MailThread"];
export type SearchPage = components["schemas"]["MailSearchPage"];
export type SearchHit = components["schemas"]["MailSearchHit"];
export type SearchInput = {
  q: string;
  from?: string;
  to?: string;
  after?: string;
  before?: string;
  folder?: string;
  unread?: boolean;
  attachments?: boolean;
  sort?: "relevance" | "newest";
};
export type ThreadPage = components["schemas"]["MailThreadPage"];
export async function loadCapture(
  id: string,
  folder: Folder,
  cursor: string,
  signal: AbortSignal,
) {
  const q = new URLSearchParams({ folder, limit: "25" });
  if (cursor) q.set("cursor", cursor);
  const data = await authRequest<components["schemas"]["MailCapturePage"]>(
    `${inboxPath(id)}/mail-capture?${q}`,
    "GET",
    undefined,
    signal,
  );
  if (
    !data ||
    !Array.isArray(data.items) ||
    !count(data.total) ||
    !version(data.revision) ||
    (data.next_cursor !== undefined && typeof data.next_cursor !== "string") ||
    data.items.some(
      (i) =>
        !i ||
        i.inbox_id !== id ||
        typeof i.id !== "string" ||
        !nullableText(i.subject) ||
        !nullableText(i.from) ||
        !count(i.size_bytes) ||
        !["pending", "unavailable"].includes(i.state) ||
        typeof i.reason !== "string" ||
        !Number.isFinite(Date.parse(i.occurred_at)),
    )
  )
    invalid();
  return data;
}
export type Message = components["schemas"]["MailMessage"];
export type MessagePage = components["schemas"]["MailMessagePage"];
export type FavoriteResult = components["schemas"]["MailFavoriteResult"];
export type ReadResult = components["schemas"]["MailReadResult"];
export type BulkReadInput = components["schemas"]["MailBulkReadInput"];
export type PlacementInput = components["schemas"]["MailPlacementInput"];
export type PlacementResult = components["schemas"]["MailPlacementResult"];

export async function savePlacement(
  inbox: string,
  input: PlacementInput,
  signal: AbortSignal,
  current: () => boolean,
) {
  const data = await authRequest<PlacementResult>(
    inboxPath(inbox) + "/placement",
    "PATCH",
    input,
    signal,
    current,
  );
  if (
    !data ||
    data.inbox_id !== inbox ||
    !version(data.list_revision) ||
    !Array.isArray(data.threads) ||
    data.threads.length !== input.thread_ids.length ||
    new Set(data.threads.map((thread) => thread.id)).size !==
      data.threads.length ||
    data.threads.some(
      (thread) =>
        !validThread(thread, inbox) ||
        !input.thread_ids.includes(thread.id) ||
        thread.folder !== input.folder,
    )
  )
    invalid();
  return data;
}
export const folders: components["schemas"]["MailFolder"][] = [
  "inbox",
  "sent",
  "archive",
  "spam",
  "trash",
];
export const mailViews: Folder[] = [
  "inbox",
  "favorites",
  "sent",
  "archive",
  "spam",
  "trash",
];
// Build only the existing authorized message route; never accept an external URL.
export function senderAvatarPath(inbox: string, message?: string) {
  const uuid =
    /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
  return uuid.test(inbox) && message && uuid.test(message)
    ? `/api/v1/inboxes/${inbox}/messages/${message}/sender-avatar`
    : undefined;
}

export const inboxPath = (id: string) => `/inboxes/${encodeURIComponent(id)}`;
const nullableText = (value: unknown) =>
  value === null || typeof value === "string";
const count = (value: unknown) =>
  typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
const version = (value: unknown) =>
  typeof value === "string" && /^\d{1,19}$/.test(value);
const strings = (value: unknown): value is string[] =>
  Array.isArray(value) && value.every((v) => typeof v === "string");
const validThread = (i: Thread, inbox: string) =>
  i &&
  i.inbox_id === inbox &&
  typeof i.id === "string" &&
  nullableText(i.subject) &&
  nullableText(i.preview) &&
  nullableText(i.latest_sender) &&
  count(i.message_count) &&
  count(i.unread_message_count) &&
  (i.read_version === undefined || version(i.read_version)) &&
  (i.latest_message_id === undefined ||
    typeof i.latest_message_id === "string") &&
  (i.favorite_message_id === undefined ||
    nullableText(i.favorite_message_id)) &&
  typeof i.has_unread === "boolean" &&
  typeof i.has_attachments === "boolean" &&
  Number.isFinite(Date.parse(i.last_activity_at));
const validInbox = (i: Inbox) =>
  i &&
  typeof i.id === "string" &&
  typeof i.name === "string" &&
  typeof i.address === "string";
function invalid(): never {
  throw new APIError(
    "Unexpected mail response",
    502,
    {},
    "unexpected_response",
  );
}

export async function loadInboxes(cursor = "", signal?: AbortSignal) {
  const data = await authRequest<components["schemas"]["InboxPage"]>(
    `/inboxes${cursor ? `?cursor=${encodeURIComponent(cursor)}` : ""}`,
    "GET",
    undefined,
    signal,
  );
  if (
    !data ||
    !Array.isArray(data.items) ||
    data.items.some((i) => !validInbox(i)) ||
    (data.next_cursor !== undefined &&
      (typeof data.next_cursor !== "string" || data.next_cursor === cursor))
  )
    invalid();
  return data;
}

export async function loadInbox(id: string) {
  const data = await authRequest<Inbox>(inboxPath(id));
  if (!validInbox(data) || data.id !== id) invalid();
  return data;
}

export type InboxCheck = components["schemas"]["InboxCheck"];

function validateCheck(check: InboxCheck) {
  if (
    !check ||
    typeof check.scope !== "string" ||
    !check.scope ||
    !version(check.revision) ||
    !version(check.completed) ||
    !["idle", "queued", "checking", "delayed", "failed"].includes(
      check.state,
    ) ||
    [check.checked_at, check.retry_at].some(
      (v) =>
        v !== null &&
        (typeof v !== "string" || !Number.isFinite(Date.parse(v))),
    )
  )
    invalid();
  return check;
}

export async function requestInboxCheck(id: string, signal: AbortSignal) {
  return validateCheck(
    await authRequest<InboxCheck>(
      `${inboxPath(id)}/mail-refresh`,
      "POST",
      {},
      signal,
    ),
  );
}

export async function loadStatus(id: string, signal?: AbortSignal) {
  const data = await authRequest<MailStatus>(
    `${inboxPath(id)}/mail-status`,
    "GET",
    undefined,
    signal,
  );
  if (data?.hostinger?.inbox_check !== undefined)
    validateCheck(data.hostinger.inbox_check);
  if (
    !data ||
    data.inbox_id !== id ||
    (
      [
        "favorite_messages",
        "total_messages",
        "unread_messages",
        "received_messages",
        "sent_messages",
      ] as const
    ).some((key) => data[key] !== undefined && !count(data[key])) ||
    !Array.isArray(data.folders) ||
    data.folders.some(
      (f) => !f || (f.total_messages !== undefined && !count(f.total_messages)),
    ) ||
    !data.capabilities ||
    typeof data.capabilities.can_change_own_read_state !== "boolean" ||
    (data.capabilities.can_change_read_state !== undefined &&
      typeof data.capabilities.can_change_read_state !== "boolean") ||
    (data.capabilities.can_change_shared_state !== undefined &&
      typeof data.capabilities.can_change_shared_state !== "boolean") ||
    (data.capabilities.can_manage_drafts !== undefined &&
      typeof data.capabilities.can_manage_drafts !== "boolean") ||
    !["none", "partial", "complete"].includes(data.history_state) ||
    (["connection", "history", "receiving", "sending"] as const).some(
      (stage) => {
        const lane = data[stage];
        return (
          !lane ||
          ![
            "unbound",
            "not_implemented",
            "connected",
            "disconnected",
            "unavailable",
            "restricted",
            "pending",
            "running",
            "complete",
            "ready",
            "delayed",
            "paused",
            "failed",
          ].includes(lane.state) ||
          typeof lane.error_code !== "string" ||
          (lane.updated_at !== null &&
            !Number.isFinite(Date.parse(lane.updated_at)))
        );
      },
    ) ||
    folders.some(
      (folder) => !data.folders.some((f) => f && f.folder === folder),
    )
  )
    invalid();
  return data;
}

export async function loadThreads(id: string, folder: Folder, cursor = "") {
  const query = new URLSearchParams({ folder, limit: "50" });
  if (cursor) query.set("cursor", cursor);
  const data = await authRequest<ThreadPage>(
    `${inboxPath(id)}/threads?${query}`,
  );
  if (
    !data ||
    !Array.isArray(data.items) ||
    !version(data.list_revision) ||
    (data.total_threads !== undefined && !count(data.total_threads)) ||
    data.items.some(
      (i) =>
        !i ||
        i.inbox_id !== id ||
        typeof i.id !== "string" ||
        (i.latest_message_id !== undefined &&
          typeof i.latest_message_id !== "string") ||
        (i.favorite_message_id !== undefined &&
          !nullableText(i.favorite_message_id)) ||
        !nullableText(i.subject) ||
        !nullableText(i.preview) ||
        !nullableText(i.latest_sender) ||
        !count(i.message_count) ||
        typeof i.has_unread !== "boolean" ||
        typeof i.has_attachments !== "boolean" ||
        !Number.isFinite(Date.parse(i.last_activity_at)),
    ) ||
    (data.next_cursor !== undefined &&
      (typeof data.next_cursor !== "string" || data.next_cursor === cursor))
  )
    invalid();
  return data;
}

export const threadPath = (inbox: string, thread: string) =>
  `${inboxPath(inbox)}/threads/${encodeURIComponent(thread)}`;

const validMessage = (m: Message, inbox: string, thread: string) =>
  !(
    !m ||
    typeof m.id !== "string" ||
    m.inbox_id !== inbox ||
    m.thread_id !== thread ||
    !["inbound", "outbound"].includes(m.direction) ||
    typeof m.is_read !== "boolean" ||
    (m.is_favorite !== undefined && typeof m.is_favorite !== "boolean") ||
    !nullableText(m.from) ||
    (m.sender_avatar_url !== undefined &&
      m.sender_avatar_url !==
        `/api/v1/inboxes/${encodeURIComponent(inbox)}/messages/${encodeURIComponent(m.id)}/sender-avatar`) ||
    !nullableText(m.subject) ||
    !strings(m.to) ||
    !strings(m.cc) ||
    !strings(m.bcc) ||
    !strings(m.reply_to) ||
    !Number.isFinite(Date.parse(m.occurred_at)) ||
    !["available", "unavailable"].includes(m.content_state) ||
    ![
      null,
      "mail_content_too_large",
      "mail_content_missing",
      "mail_content_invalid",
    ].includes(m.content_error_code) ||
    !nullableText(m.text) ||
    !nullableText(m.html) ||
    (m.content_state === "unavailable" &&
      (m.text !== null || m.html !== null)) ||
    !Array.isArray(m.attachments) ||
    m.attachments.some(
      (a) =>
        !a ||
        typeof a.id !== "string" ||
        !nullableText(a.filename) ||
        !nullableText(a.content_type) ||
        (a.download_url !== undefined &&
          a.download_url !==
            `/api/v1/inboxes/${encodeURIComponent(inbox)}/messages/${encodeURIComponent(m.id)}/attachments/${encodeURIComponent(a.id)}/download`) ||
        (a.preview_url !== undefined &&
          a.preview_url !==
            `/api/v1/inboxes/${encodeURIComponent(inbox)}/messages/${encodeURIComponent(m.id)}/attachments/${encodeURIComponent(a.id)}/preview`) ||
        (a.size_bytes !== null && !count(a.size_bytes)),
    )
  );

export type MessageHeader = components["schemas"]["MailMessageHeader"];
export type HeaderPage = components["schemas"]["MailHeaderPage"];
export const headerPageSize = 50;

export async function loadHeaders(
  inbox: string,
  thread: string,
  signal: AbortSignal,
  snapshot = "",
  offset = 0,
  anchor?: string,
) {
  const query = new URLSearchParams();
  if (snapshot) {
    query.set("snapshot_token", snapshot);
    query.set("offset", String(offset));
  } else if (anchor) query.set("anchor_message_id", anchor);
  const data = await authRequest<HeaderPage>(
    `${threadPath(inbox, thread)}/message-headers?${query}`,
    "GET",
    undefined,
    signal,
  );
  if (
    !data ||
    !validThread(data.thread, inbox) ||
    data.thread.id !== thread ||
    !version(data.read_version) ||
    !count(data.total) ||
    !count(data.offset) ||
    data.offset % headerPageSize !== 0 ||
    (data.offset >= data.total && data.offset !== 0) ||
    typeof data.snapshot_token !== "string" ||
    !data.snapshot_token ||
    (snapshot &&
      (data.snapshot_token !== snapshot || data.offset !== offset)) ||
    typeof data.focus_id !== "string" ||
    !Array.isArray(data.items) ||
    data.items.length !== Math.min(headerPageSize, data.total - data.offset) ||
    new Set(data.items.map((m) => m?.id)).size !== data.items.length ||
    (!snapshot &&
      data.total > 0 &&
      (!data.items.some((m) => m.id === data.focus_id) ||
        (anchor && data.focus_id !== anchor))) ||
    data.items.some(
      (m) =>
        !m ||
        typeof m.id !== "string" ||
        m.inbox_id !== inbox ||
        m.thread_id !== thread ||
        !nullableText(m.from) ||
        !nullableText(m.subject) ||
        !nullableText(m.preview) ||
        !["inbound", "outbound"].includes(m.direction) ||
        !Number.isFinite(Date.parse(m.occurred_at)) ||
        typeof m.is_read !== "boolean" ||
        typeof m.is_favorite !== "boolean" ||
        typeof m.has_attachments !== "boolean" ||
        (m.sender_avatar_url !== undefined &&
          m.sender_avatar_url !==
            `/api/v1/inboxes/${encodeURIComponent(inbox)}/messages/${encodeURIComponent(m.id)}/sender-avatar`),
    )
  )
    invalid();
  return data;
}

export async function loadMessageBody(
  inbox: string,
  thread: string,
  id: string,
  snapshot: string,
  signal: AbortSignal,
) {
  const query = new URLSearchParams({ snapshot_token: snapshot });
  const data = await authRequest<Message>(
    `${threadPath(inbox, thread)}/messages/${encodeURIComponent(id)}?${query}`,
    "GET",
    undefined,
    signal,
  );
  if (!validMessage(data, inbox, thread) || data.id !== id) invalid();
  return data;
}

export async function loadMessages(
  inbox: string,
  thread: string,
  cursor = "",
  signal?: AbortSignal,
  anchor?: string,
  start?: "unread_or_latest",
) {
  const query = new URLSearchParams({ limit: "10" });
  if (anchor && !cursor) query.set("anchor_message_id", anchor);
  else if (start && !cursor) query.set("start", start);
  if (cursor) query.set("cursor", cursor);
  const data = await authRequest<MessagePage>(
    `${threadPath(inbox, thread)}/messages?${query}`,
    "GET",
    undefined,
    signal,
  );
  if (
    !data ||
    !validThread(data.thread, inbox) ||
    data.thread.id !== thread ||
    !version(data.read_version) ||
    (anchor && !cursor && data.items?.[0]?.id !== anchor) ||
    (data.previous_cursor !== undefined &&
      (typeof data.previous_cursor !== "string" ||
        !data.previous_cursor ||
        data.previous_cursor === cursor)) ||
    typeof data.snapshot_token !== "string" ||
    !data.snapshot_token ||
    !Array.isArray(data.items) ||
    data.items.length > 50 ||
    new Set(data.items.map((m) => m?.id)).size !== data.items.length ||
    data.items.some((m) => !validMessage(m, inbox, thread)) ||
    (data.next_cursor !== undefined &&
      (typeof data.next_cursor !== "string" ||
        !data.next_cursor ||
        data.next_cursor === cursor))
  )
    invalid();
  return data;
}

export async function markDisplayedRead(
  inbox: string,
  thread: string,
  ids: string[],
  expected: string,
  signal: AbortSignal,
  canSend: () => boolean,
) {
  const data = await authRequest<ReadResult>(
    `${threadPath(inbox, thread)}/read-state`,
    "PATCH",
    {
      is_read: true,
      message_ids: ids,
      expected_read_version: expected,
    } satisfies components["schemas"]["MailReadInput"],
    signal,
    canSend,
  );
  if (
    !data ||
    !validThread(data.thread, inbox) ||
    data.thread.id !== thread ||
    !version(data.read_version)
  )
    invalid();
  return data;
}

export async function saveSharedReading(
  inbox: string,
  input: BulkReadInput,
  signal: AbortSignal,
  canSend: () => boolean,
) {
  const data = await authRequest<components["schemas"]["MailBulkReadResult"]>(
    `${inboxPath(inbox)}/read-state`,
    "PATCH",
    input,
    signal,
    canSend,
  );
  if (
    !data ||
    data.inbox_id !== inbox ||
    !count(data.changed_messages) ||
    !Array.isArray(data.threads) ||
    data.threads.length > 50 ||
    data.threads.some(
      (thread) => !validThread(thread, inbox) || !version(thread.read_version),
    ) ||
    new Set(data.threads.map((thread) => thread.id)).size !==
      data.threads.length ||
    (input.thread_ids
      ? data.threads.length !== input.thread_ids.length ||
        data.threads.some((thread) => !input.thread_ids!.includes(thread.id))
      : data.threads.length !== 0)
  )
    invalid();
  return data;
}

export function navigateMail(
  values: Record<string, string | null>,
  replace = false,
) {
  const url = new URL(window.location.href);
  if (
    ["inbox", "folder"].some(
      (name) => name in values && values[name] !== url.searchParams.get(name),
    )
  ) {
    url.searchParams.delete("drafts");
  }
  for (const [name, value] of Object.entries(values)) {
    if (value) url.searchParams.set(name, value);
    else url.searchParams.delete(name);
  }
  if (url.href !== window.location.href)
    window.history[replace ? "replaceState" : "pushState"](null, "", url);
}

export async function loadSearch(
  inbox: string,
  input: SearchInput,
  cursor = "",
  signal?: AbortSignal,
) {
  const query = new URLSearchParams({ limit: "20" });
  for (const [key, value] of Object.entries(input))
    if (value !== undefined && value !== "" && value !== false)
      query.set(key, String(value));
  if (cursor) query.set("cursor", cursor);
  const data = await authRequest<SearchPage>(
    `${inboxPath(inbox)}/mail-search?${query}`,
    "GET",
    undefined,
    signal,
  );
  if (
    !data ||
    data.backend !== "postgresql" ||
    (data.total_threads !== undefined && !count(data.total_threads)) ||
    !count(data.pending_messages) ||
    !count(data.failed_messages) ||
    (data.partial_messages !== undefined && !count(data.partial_messages)) ||
    !["none", "partial", "complete"].includes(data.history_state) ||
    !Array.isArray(data.items) ||
    data.items.length > 50 ||
    new Set(data.items.map((h) => h?.thread?.id)).size !== data.items.length ||
    data.items.some(
      (h) =>
        !h ||
        !validThread(h.thread, inbox) ||
        typeof h.message_id !== "string" ||
        (h.is_favorite !== undefined && typeof h.is_favorite !== "boolean") ||
        !nullableText(h.subject) ||
        !nullableText(h.sender) ||
        typeof h.excerpt !== "string" ||
        !Number.isFinite(Date.parse(h.occurred_at)) ||
        !["exact", "prefix", "corrected"].includes(h.match),
    ) ||
    (data.next_cursor !== undefined &&
      (typeof data.next_cursor !== "string" || data.next_cursor === cursor))
  )
    invalid();
  return data;
}

export async function setFavorite(
  inbox: string,
  thread: string,
  message: string,
  isFavorite: boolean,
  signal: AbortSignal,
  canSend: () => boolean,
) {
  const data = await authRequest<FavoriteResult>(
    `${inboxPath(inbox)}/messages/${encodeURIComponent(message)}/favorite`,
    "PATCH",
    { is_favorite: isFavorite },
    signal,
    canSend,
  );
  if (
    !data ||
    data.inbox_id !== inbox ||
    data.message_id !== message ||
    data.is_favorite !== isFavorite ||
    !validThread(data.thread, inbox) ||
    data.thread.id !== thread ||
    !version(data.list_revision)
  )
    invalid();
  return data;
}

export type DownloadState = components["schemas"]["MailAttachmentDownload"];
export async function attachmentDownloadState(
  url: string,
  prepare: boolean,
  signal: AbortSignal,
): Promise<DownloadState> {
  const path = url
    .replace(/^\/api\/v1/, "")
    .replace(
      /\/download$/,
      prepare ? "/download-requests" : "/download-status",
    );
  const value = await authRequest<DownloadState>(
    path,
    prepare ? "POST" : "GET",
    undefined,
    signal,
  );
  if (
    !value ||
    !["unprepared", "pending", "ready", "retryable", "unavailable"].includes(
      value.state,
    ) ||
    ![
      "",
      "storage_unconfigured",
      "source_unavailable",
      "original_unavailable",
      "retrieval_failed",
      "queue_full",
    ].includes(value.reason)
  )
    throw new APIError(
      "Invalid attachment state.",
      0,
      {},
      "unexpected_response",
    );
  return value;
}
