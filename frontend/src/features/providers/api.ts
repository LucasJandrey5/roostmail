import { APIError, authRequest } from "@/lib/api/auth";
import type { components } from "@/lib/api/schema";

export type Connection = components["schemas"]["ProviderConnection"];
export type Domain = components["schemas"]["ResendSenderDomain"];
export type Page<T> = { items: T[]; next_cursor?: string };
export const base = "/admin/connections";

// Resolve every page, with malformed/repeating cursor protection. Each request
// remains independently bounded by the shared authenticated client timeout.
export async function all<T>(path: string): Promise<T[]> {
  const items: T[] = [];
  let cursor = "";
  const seen = new Set<string>();
  for (let page = 0; page < 100; page++) {
    const data = await authRequest<Page<T>>(
      `${path}${cursor ? `?cursor=${encodeURIComponent(cursor)}` : ""}`,
    );
    if (!data || !Array.isArray(data.items))
      throw new APIError("Invalid page", 502, {}, "unexpected_response");
    items.push(...data.items);
    if (!data.next_cursor) return items;
    if (seen.has(data.next_cursor)) break;
    seen.add(data.next_cursor);
    cursor = data.next_cursor;
  }
  throw new APIError(
    "Discovery limit reached",
    400,
    {},
    "provider_discovery_limit",
  );
}
export function sendingReady(domain?: Domain) {
  const s = domain?.snapshot;
  return (
    s?.capabilities.sending === "enabled" &&
    (s.status === "verified" ||
      ["DKIM", "SPF"].every((kind) =>
        (s.records ?? []).some(
          (r) => r.record.toUpperCase() === kind && r.status === "verified",
        ),
      ))
  );
}
