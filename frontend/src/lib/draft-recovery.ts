import type { components } from "./api/schema";

export type DraftContent = Pick<
  components["schemas"]["MailDraftInput"],
  | "to_input"
  | "cc_input"
  | "bcc_input"
  | "subject"
  | "body"
  | "attachment_ids"
  | "body_document"
  | "reply_message_id"
>;
export type DraftInput = components["schemas"]["MailDraftInput"];
export type Recovery = {
  owner: string;
  inbox: string;
  id: string;
  version: string;
  content: DraftContent;
  operation?: DraftInput;
  sendVersion?: string;
  updatedAt: string;
  attachments?: components["schemas"]["MailComposeAttachment"][];
};
const prefix = "roostmail-draft-recovery:";
let epoch = 0;
export const draftRecoveryEpoch = () => epoch;
export const uuid = (value: string) =>
  /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(
    value,
  );
export const emptyDraft = (): DraftContent => ({
  to_input: "",
  cc_input: "",
  bcc_input: "",
  subject: "",
  body: "",
  body_document: null,
  attachment_ids: [],
  reply_message_id: "",
});
export function contentOf(value: DraftContent): DraftContent {
  return Object.fromEntries(
    Object.keys(emptyDraft()).map((key) => [
      key,
      value[key as keyof DraftContent] ??
        (key === "attachment_ids" ? [] : null),
    ]),
  ) as DraftContent;
}
const key = (owner: string, inbox: string, id: string) =>
  `${prefix}${owner}:${inbox}:${id}`;
export function clearDraftRecovery(owner?: string, inbox?: string) {
  ++epoch;
  try {
    for (const name of Object.keys(sessionStorage)) {
      if (
        name.startsWith(prefix) &&
        (!owner || name.startsWith(`${prefix}${owner}:`)) &&
        (!inbox || name.startsWith(`${prefix}${owner}:${inbox}:`))
      )
        sessionStorage.removeItem(name);
    }
  } catch {
    /* Saving still works when browser storage is unavailable. */
  }
}
export function keepOnlyDraftOwner(owner: string) {
  try {
    for (const name of Object.keys(sessionStorage))
      if (name.startsWith(prefix) && !name.startsWith(`${prefix}${owner}:`))
        sessionStorage.removeItem(name);
  } catch {
    /* No cross-account recovery when storage is blocked. */
  }
}
export function writeRecovery(record: Recovery): boolean {
  try {
    sessionStorage.setItem(
      key(record.owner, record.inbox, record.id),
      JSON.stringify(record),
    );
    return true;
  } catch {
    return false;
  }
}
export function removeRecovery(owner: string, inbox: string, id: string) {
  try {
    sessionStorage.removeItem(key(owner, inbox, id));
  } catch {
    /* Server copy remains authoritative. */
  }
}
export function readRecoveries(owner: string, inbox: string): Recovery[] {
  const records: Recovery[] = [];
  try {
    for (const name of Object.keys(sessionStorage)) {
      if (!name.startsWith(`${prefix}${owner}:${inbox}:`)) continue;
      try {
        const value = JSON.parse(
          sessionStorage.getItem(name) ?? "null",
        ) as Recovery;
        if (
          !value ||
          value.owner !== owner ||
          value.inbox !== inbox ||
          !uuid(value.id) ||
          !/^(0|[1-9][0-9]{0,18})$/.test(value.version) ||
          !value.content ||
          Object.keys(emptyDraft()).some((field) =>
            field === "attachment_ids"
              ? value.content.attachment_ids != null &&
                (!Array.isArray(value.content.attachment_ids) ||
                  value.content.attachment_ids.length > 20 ||
                  value.content.attachment_ids.some((id) => !uuid(id)))
              : field === "body_document"
                ? value.content.body_document != null &&
                  (value.content.body_document.version !== 1 ||
                    value.content.body_document.doc?.type !== "doc")
                : typeof value.content[field as keyof DraftContent] !==
                  "string",
          ) ||
          Date.now() - Date.parse(value.updatedAt) > 86400000 ||
          !Number.isFinite(Date.parse(value.updatedAt))
        ) {
          sessionStorage.removeItem(name);
          continue;
        }
        if (
          value.operation &&
          (!uuid(value.operation.mutation_id) ||
            !/^(0|[1-9][0-9]{0,18})$/.test(value.operation.version))
        ) {
          sessionStorage.removeItem(name);
          continue;
        }
        if (
          !Array.isArray(value.attachments) ||
          value.attachments.length > 20 ||
          value.attachments.some(
            (file) =>
              !uuid(file.id) ||
              typeof file.filename !== "string" ||
              !Number.isSafeInteger(file.size) ||
              file.size < 0 ||
              file.size > 5 * 1024 * 1024,
          )
        )
          value.attachments = [];
        value.content = contentOf(value.content);
        records.push(value);
      } catch {
        sessionStorage.removeItem(name);
      }
    }
  } catch {
    /* Recovery is optional, never a prerequisite for server saves. */
  }
  return records;
}
