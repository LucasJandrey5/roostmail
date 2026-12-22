import { expect, type Page, type Route } from "@playwright/test";
import { mkdir } from "node:fs/promises";

export const a = "40000000-0000-4000-8000-000000000001";
export const b = "40000000-0000-4000-8000-000000000002";
export const c = "40000000-0000-4000-8000-000000000003";
export const cid = "10000000-0000-4000-8000-000000000001";
export const now = "2026-12-03T10:00:00Z";
export const firstThread = "50000000-0000-4000-8000-000000000001";

export async function fixture(
  page: Page,
  {
    member = false,
    send = false,
    empty = false,
    unreadCounts,
    messageCounts,
    checkStatus,
  }: {
    member?: boolean;
    send?: boolean;
    empty?: boolean;
    unreadCounts?: Record<string, number>;
    checkStatus?: () => unknown;
    messageCounts?: Record<string, Partial<Record<string, number>>>;
  } = {},
) {
  const calls: string[] = [];
  let failList = false,
    stale = false,
    revoked = false;
  const inbox = (id: string) => ({
    id,
    name: id === a ? "Customer support" : id === b ? "Billing" : "Operations",
    address:
      id === a
        ? "support@example.test"
        : id === b
          ? "billing@example.test"
          : "operations@example.test",
    active: true,
    can_send: !member,
    created_at: now,
    updated_at: now,
  });
  const status = (id: string) => ({
    inbox_id: id,
    hostinger: id === a ? checkStatus?.() : undefined,
    history_state: id === b ? "partial" : "complete",
    unread_threads: 2,
    unread_messages: unreadCounts?.[id],
    favorite_messages: messageCounts?.[id]?.favorites,
    folders: ["inbox", "sent", "archive", "spam", "trash"].map((folder) => ({
      folder,
      total_messages: messageCounts?.[id]?.[folder],
      total_threads: 12,
      unread_threads: 2,
    })),
    capabilities: {
      can_change_own_read_state: true,
      can_send: send && !member,
      can_change_shared_state: !member,
    },
    connection: {
      state: id === b ? "disconnected" : "connected",
      error_code: "",
      updated_at: now,
    },
    history: { state: "complete", error_code: "", updated_at: now },
    receiving: {
      state: id === b ? "paused" : "not_implemented",
      error_code: "",
      updated_at: null,
    },
    sending: { state: "not_implemented", error_code: "", updated_at: null },
  });
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request(),
      url = new URL(request.url()),
      path = url.pathname;
    calls.push(`${request.method()} ${path}`);
    const json = (data: unknown, status = 200) =>
      route.fulfill({ status, json: data });
    if (path.endsWith("/auth/context"))
      return json({
        initialized: true,
        user: {
          id: a,
          name: "Fixture user",
          email: "user@example.test",
          role: member ? "member" : "admin",
          active: true,
          created_at: now,
        },
        csrf_token: "fixture-csrf",
        mfa: {
          required: false,
          enrolled: false,
          state: "ready",
          recovery_codes_remaining: 0,
        },
      });
    if (path === "/api/v1/admin/connections")
      return json({ items: [], configured: true });
    if (path === "/api/v1/auth/preferences")
      return json({ regional_format: "en-US" });
    if (path.endsWith("/sender-avatar")) return route.fulfill({ status: 204 });
    if (path === "/api/v1/inboxes")
      return json({
        items: empty
          ? []
          : url.searchParams.has("cursor")
            ? [inbox(c)]
            : [inbox(a), inbox(b)],
        ...(empty || url.searchParams.has("cursor")
          ? {}
          : { next_cursor: "next-accounts" }),
      });
    if (path.endsWith("/mail-capture"))
      return json({ items: [], total: 0, revision: "0" });
    if (path.endsWith("/mail-status")) {
      const id = path.split("/")[4];
      if (revoked)
        return json({ code: "mail_not_found", message: "Not found" }, 404);
      return json(status(id));
    }
    if (/\/inboxes\/[^/]+$/.test(path)) return json(inbox(path.split("/")[4]));
    if (path.endsWith("/threads")) {
      const id = path.split("/")[4];
      if (revoked)
        return json({ code: "mail_not_found", message: "Not found" }, 404);
      if (failList)
        return json(
          { code: "service_unavailable", message: "Unavailable" },
          503,
        );
      if (stale && url.searchParams.has("cursor"))
        return json({ code: "mail_cursor_stale", message: "Stale" }, 409);
      const folder = url.searchParams.get("folder");
      const more = url.searchParams.has("cursor");
      return json({
        items:
          folder === "trash"
            ? []
            : Array.from({ length: more ? 1 : 12 }, (_, index) => ({
                id:
                  index === 0 && !more
                    ? firstThread
                    : `50000000-0000-4000-8000-${String(index + (more ? 100 : 2)).padStart(12, "0")}`,
                inbox_id: id,
                subject: more
                  ? "Older conversation"
                  : id === b
                    ? `Billing question ${index + 1}`
                    : index === 0
                      ? "Delivery schedule for next week"
                      : `Customer question ${index + 1}`,
                latest_sender: "Alex Morgan <alex@example.test>",
                preview:
                  "Could you confirm the delivery dates? We would like to plan the next steps with your team.",
                last_activity_at: now,
                folder: folder === "sent" ? "inbox" : folder,
                folder_version: "1",
                message_count: 3,
                unread_message_count: 1,
                has_unread: true,
                has_outbound: true,
                has_attachments: true,
              })),
        ...(more || folder === "trash" ? {} : { next_cursor: "next-threads" }),
        list_revision: "1",
        total_threads: folder === "trash" ? 0 : 13,
        history_state: "complete",
      });
    }
    if (
      /\/threads\/[^/]+\/(message-headers|messages(?:\/[^/]+)?|read-state)$/.test(
        path,
      )
    ) {
      const id = path.split("/")[4],
        tid = path.split("/")[6];
      const summary = threadSummary(id, tid);
      if (request.method() === "PATCH") {
        expect(request.headers()["x-csrf-token"]).toBe("fixture-csrf");
        return json({
          thread: { ...summary, has_unread: false, unread_message_count: 0 },
          read_version: "2",
        });
      }
      const item = message({
        inbox_id: id,
        thread_id: tid,
        subject: summary.subject,
      });
      if (/\/messages\/[^/]+$/.test(path)) return json(item);
      const data = {
        thread: summary,
        items: [item],
        read_version: "1",
        snapshot_token: "fixture-snapshot",
      };
      return json(
        path.endsWith("/message-headers") ? headerPage(data, url) : data,
      );
    }
    return json(
      { code: "not_found", message: "Fixture route unavailable" },
      404,
    );
  });
  return {
    calls,
    failList: (v: boolean) => (failList = v),
    stale: (v: boolean) => (stale = v),
    revoke: () => (revoked = true),
  };
}

export async function capture(page: Page, name: string) {
  if (!process.env.MAIL_CAPTURE_DIR) return;
  await mkdir(process.env.MAIL_CAPTURE_DIR, { recursive: true });
  await page.evaluate(() => window.scrollTo(0, 0));
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await page.screenshot({
    path: `${process.env.MAIL_CAPTURE_DIR}/${name}.png`,
    fullPage: true,
    animations: "disabled",
  });
}

export async function openListOptions(page: Page) {
  if ((page.viewportSize()?.width ?? 1280) >= 760) return;
  if (await page.locator("#mail-selection-menu").isVisible()) return;
  const portuguese =
    (await page.locator("html").getAttribute("lang")) === "pt-BR";
  await page
    .getByRole("button", {
      name: portuguese ? "Opções de seleção" : "Selection options",
      exact: true,
    })
    .click();
}

export async function refreshMailList(page: Page) {
  const portuguese =
    (await page.locator("html").getAttribute("lang")) === "pt-BR";
  if ((page.viewportSize()?.width ?? 1280) < 760) {
    const exit = page.getByRole("button", {
      name: portuguese ? "Sair da seleção" : "Exit selection",
      exact: true,
    });
    if (await exit.isVisible()) await exit.click();
    await openListOptions(page);
  }
  await page
    .getByRole("button", {
      name: portuguese ? "Atualizar" : "Refresh",
      exact: true,
    })
    .click();
}

export async function selectPageRows(page: Page, selected = true) {
  const portuguese =
    (await page.locator("html").getAttribute("lang")) === "pt-BR";
  if ((page.viewportSize()?.width ?? 1280) < 760) {
    await openListOptions(page);
    await page
      .getByRole("button", {
        name: selected
          ? portuguese
            ? "Selecionar todas nesta página"
            : "Select all on this page"
          : portuguese
            ? "Desmarcar todas"
            : "Deselect all",
        exact: true,
      })
      .click();
  } else {
    await page
      .getByRole("checkbox", {
        name: portuguese
          ? "Selecionar todas nesta página"
          : "Select all on this page",
        exact: true,
      })
      .setChecked(selected);
  }
}

export async function openMailNavigation(page: Page) {
  if (await page.evaluate(() => matchMedia("(max-width: 759px)").matches)) {
    const dialog = page.getByRole("dialog", {
      name: /^(Accounts and folders|Contas e pastas)$/,
    });
    if (!(await dialog.isVisible()))
      await page
        .getByRole("button", {
          name: /^(Open accounts and folders|Abrir contas e pastas)$/,
        })
        .click();
    await expect(dialog).toBeVisible();
  }
}
export async function chooseAccount(page: Page, id: string) {
  await openMailNavigation(page);
  await page
    .getByRole("navigation", { name: "Accounts", exact: true })
    .getByRole("button", {
      name:
        id === b
          ? /Billing.*billing@example\.test/
          : /Customer support.*support@example\.test/,
    })
    .click();
}
export async function chooseFolder(page: Page, folder: string) {
  await openMailNavigation(page);
  await page
    .getByRole("navigation", { name: "Folders", exact: true })
    .getByRole("button", { name: folder, exact: true })
    .focus();
  await page.keyboard.press("Enter");
}

export function threadSummary(inboxId = a, threadId = firstThread) {
  return {
    id: threadId,
    inbox_id: inboxId,
    subject:
      threadId === firstThread
        ? "Delivery schedule for next week"
        : `Customer question ${Number(threadId.slice(-12)) - 1}`,
    latest_sender: "Alex Morgan <alex@example.test>",
    preview: "Could you confirm the delivery dates?",
    last_activity_at: now,
    folder: "inbox",
    folder_version: "1",
    message_count: 3,
    unread_message_count: 2,
    has_unread: true,
    has_outbound: true,
    has_attachments: true,
  };
}
export function message(overrides: Record<string, unknown> = {}) {
  return {
    id: "60000000-0000-4000-8000-000000000001",
    inbox_id: a,
    thread_id: firstThread,
    direction: "inbound",
    from: "Alex Morgan <alex@example.test>",
    to: ["Support <support@example.test>"],
    cc: [],
    bcc: [],
    reply_to: [],
    subject: "Delivery schedule for next week",
    internet_message_id: null,
    occurred_at: now,
    is_read: false,
    is_favorite: false,
    sender_avatar_url: undefined as string | undefined,
    content_state: "available",
    content_error_code: null,
    text: "Hello team,\n\nCould you confirm the delivery dates for next week? We would like to plan the next steps with your team.\n\nThank you,\nAlex",
    html: null,
    attachments: [],
    ...overrides,
  };
}

export async function openPreferences(page: Page) {
  const panel = page.getByRole("region", {
    name: /^(Preferences|Preferências)$/,
  });
  if (!(await panel.isVisible()))
    await page
      .getByRole("button", { name: /^(Preferences|Preferências)$/ })
      .click();
  await expect(panel).toBeVisible();
}

// Existing body fixtures are split into the production metadata/body contract.
// Only header GETs invoke the scenario callback; individual bodies stay behind
// their own route and are never included in a header response.
export function headerPage(
  data: { items: ReturnType<typeof message>[]; [key: string]: unknown },
  url: URL,
) {
  const anchor = url.searchParams.get("anchor_message_id");
  const focus =
    anchor ??
    data.items.find((m) => !m.is_read && m.direction === "inbound")?.id ??
    data.items.at(-1)?.id ??
    "";
  const offset = Number(url.searchParams.get("offset") ?? 0);
  return {
    thread: data.thread,
    read_version: data.read_version,
    snapshot_token: data.snapshot_token,
    focus_id: focus,
    total: data.items.length,
    offset,
    items: data.items.slice(offset, offset + 50).map((m) => ({
      id: m.id,
      inbox_id: m.inbox_id,
      thread_id: m.thread_id,
      from: m.from,
      subject: m.subject,
      direction: m.direction,
      occurred_at: m.occurred_at,
      is_read: m.is_read,
      is_favorite: m.is_favorite ?? false,
      sender_avatar_url: m.sender_avatar_url,
      preview: typeof m.text === "string" ? m.text.slice(0, 240) : null,
      has_attachments: m.attachments.length > 0,
    })),
  };
}

export async function mockMessagePages(
  page: Page,
  handler: (route: Route) => unknown,
) {
  const bodies = new Map<string, ReturnType<typeof message>>();
  await page.route("**/threads/*/messages/*?*", async (route) => {
    const url = new URL(route.request().url());
    const item = bodies.get(url.pathname);
    if (!item)
      return route.fulfill({
        status: 404,
        json: { code: "mail_not_found", message: "Not found" },
      });
    return route.fulfill({ json: item });
  });
  await page.route("**/threads/*/message-headers?*", async (route) => {
    const url = new URL(route.request().url());
    const adapted = new Proxy(route, {
      get(target, property) {
        if (property === "fulfill")
          return async (options: Parameters<Route["fulfill"]>[0]) => {
            const data = options?.json;
            if (
              (!options?.status || options.status === 200) &&
              Array.isArray(data?.items)
            ) {
              for (const item of data.items)
                bodies.set(
                  `${url.pathname.replace(/message-headers$/, "messages")}/${item.id}`,
                  item,
                );
              return route.fulfill({ ...options, json: headerPage(data, url) });
            }
            return route.fulfill(options);
          };
        const value = Reflect.get(target, property);
        return typeof value === "function" ? value.bind(target) : value;
      },
    });
    await handler(adapted);
  });
}
