import { APIError, authRequest } from "@/lib/api/auth";
import type { components } from "@/lib/api/schema";
import { emptyDraft, type DraftInput, uuid } from "@/lib/draft-recovery";

export type Draft = components["schemas"]["MailDraft"];
export type DraftPage = components["schemas"]["MailDraftPage"];
function checkDraft(d: Draft, owner: string, inbox: string, id: string) {
  if (
    !d ||
    d.id !== id ||
    d.owner_id !== owner ||
    d.inbox_id !== inbox ||
    !/^[1-9][0-9]{0,18}$/.test(d.version) ||
    !["active", "submitted"].includes(d.state) ||
    Object.keys(emptyDraft()).some((key) =>
      key === "attachment_ids"
        ? d.attachment_ids != null &&
          (!Array.isArray(d.attachment_ids) ||
            d.attachment_ids.length > 20 ||
            d.attachment_ids.some((id) => !uuid(id)))
        : key === "body_document"
          ? d.body_document != null &&
            (d.body_document.version !== 1 ||
              d.body_document.doc?.type !== "doc")
          : typeof d[key as keyof Draft] !== "string",
    ) ||
    (d.attachments !== undefined &&
      (!Array.isArray(d.attachments) ||
        d.attachments.length > 20 ||
        d.attachments.some(
          (file) =>
            !uuid(file.id) ||
            typeof file.filename !== "string" ||
            !Number.isSafeInteger(file.size) ||
            file.size < 0 ||
            file.size > 5 * 1024 * 1024,
        ))) ||
    (d.state === "submitted" &&
      (!d.outgoing ||
        !uuid(d.outgoing.id) ||
        ![
          "queued",
          "dispatching",
          "accepted",
          "sent",
          "delivered",
          "rejected",
          "uncertain",
        ].includes(d.outgoing.state)))
  )
    throw new APIError("Invalid draft response.", 0, {}, "unexpected_response");
  return d;
}
export async function loadDraft(owner: string, inbox: string, id: string) {
  return checkDraft(
    await authRequest<Draft>(`/inboxes/${inbox}/drafts/${id}`),
    owner,
    inbox,
    id,
  );
}
export async function listDrafts(owner: string, inbox: string, cursor = "") {
  const d = await authRequest<DraftPage>(
    `/inboxes/${inbox}/drafts${cursor ? `?cursor=${encodeURIComponent(cursor)}` : ""}`,
  );
  if (
    !d ||
    d.owner_id !== owner ||
    d.inbox_id !== inbox ||
    !Array.isArray(d.items) ||
    d.items.length > 50 ||
    (d.next_cursor !== null && !uuid(d.next_cursor)) ||
    d.items.some(
      (row) =>
        !uuid(row.id) ||
        typeof row.subject !== "string" ||
        typeof row.to_input !== "string" ||
        !["active", "submitted"].includes(row.state),
    )
  )
    throw new APIError("Invalid draft list.", 0, {}, "unexpected_response");
  return d;
}
export async function saveDraft(
  owner: string,
  inbox: string,
  id: string,
  input: DraftInput,
) {
  return checkDraft(
    await authRequest<Draft>(
      `/inboxes/${inbox}/drafts/${id}`,
      "PUT",
      input,
      undefined,
      undefined,
      owner,
    ),
    owner,
    inbox,
    id,
  );
}
export async function sendDraft(
  owner: string,
  inbox: string,
  id: string,
  version: string,
) {
  return checkDraft(
    await authRequest<Draft>(
      `/inboxes/${inbox}/drafts/${id}/send`,
      "POST",
      { version },
      undefined,
      undefined,
      owner,
    ),
    owner,
    inbox,
    id,
  );
}
export function discardDraft(
  owner: string,
  inbox: string,
  id: string,
  version: string,
) {
  return authRequest<void>(
    `/inboxes/${inbox}/drafts/${id}`,
    "DELETE",
    { version },
    undefined,
    undefined,
    owner,
  );
}
