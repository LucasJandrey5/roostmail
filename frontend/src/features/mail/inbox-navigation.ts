import { authRequest } from "@/lib/api/auth";
import type { components } from "@/lib/api/schema";
import { loadInboxes, type Inbox } from "./api";

export type InboxColor = components["schemas"]["InboxNavigationColor"];
export const inboxPalette: InboxColor[] = [
  "neutral",
  "blue",
  "violet",
  "green",
  "amber",
  "rose",
  "teal",
  "orange",
  "slate",
];
export const navigationChanged = "roostmail-inbox-navigation-changed";

export async function loadNavigationInboxes(signal: AbortSignal) {
  const items: Inbox[] = [];
  const cursors = new Set<string>();
  let cursor = "";
  do {
    const page = await loadInboxes(cursor, signal);
    items.push(...page.items);
    if (items.length > 1000) throw new Error("tooMany");
    cursor = page.next_cursor ?? "";
    if (cursor && cursors.has(cursor)) throw new Error("Invalid pagination");
    cursors.add(cursor);
  } while (cursor);
  if (new Set(items.map((item) => item.id)).size !== items.length)
    throw new Error("Invalid pagination");
  return items;
}

export function saveNavigationInboxes(
  owner: string,
  items: Inbox[],
  signal: AbortSignal,
) {
  return authRequest<void>(
    "/inboxes/navigation",
    "PUT",
    {
      items: items.map((item) => ({
        inbox_id: item.id,
        color: item.color ?? "neutral",
      })),
    },
    signal,
    undefined,
    owner,
  );
}

export function moveInbox(items: Inbox[], source: string, target: string) {
  const from = items.findIndex((item) => item.id === source);
  const to = items.findIndex((item) => item.id === target);
  if (from < 0 || to < 0 || from === to) return items;
  const next = [...items];
  next.splice(to, 0, next.splice(from, 1)[0]);
  return next;
}
