import { test, expect, type Page, type TestInfo } from "@playwright/test";
import {
  a,
  b,
  firstThread,
  fixture,
  threadSummary,
  capture,
} from "./mail-fixture";

test.skip(
  ({ isMobile }) => isMobile,
  "Mobile uses avatar selection and contextual actions, covered by mail-mobile-list.spec.ts.",
);

const second = "50000000-0000-4000-8000-000000000002";
async function rowFixture(page: Page, readOnly = false) {
  const shell = await fixture(page, { member: readOnly });
  const folders = new Map([
    [firstThread, "inbox"],
    [second, "inbox"],
  ]);
  const unread = new Map([
    [firstThread, true],
    [second, false],
  ]);
  const writes: {
    path: string;
    input: { folder?: string; is_read?: boolean; thread_ids: string[] };
  }[] = [];
  let fail = false,
    denied = false;
  const summary = (id: string) => ({
    ...threadSummary(a, id),
    folder: folders.get(id)!,
    has_unread: unread.get(id)!,
    unread_message_count: unread.get(id) ? 2 : 0,
    read_version: String(writes.length),
  });
  await page.route("**/threads?*", (route) => {
    const folder =
      new URL(route.request().url()).searchParams.get("folder") ?? "inbox";
    const items = [...folders]
      .filter(([, value]) => value === folder)
      .map(([id]) => summary(id));
    return route.fulfill({
      json: {
        items,
        total_threads: items.length,
        list_revision: String(writes.length + 1),
        history_state: "complete",
      },
    });
  });
  await page.route("**/mail-search?*", (route) =>
    route.fulfill({
      json: {
        backend: "postgresql",
        items: [
          {
            thread: summary(firstThread),
            message_id: "60000000-0000-4000-8000-000000000001",
            subject: "Matching message",
            sender: "Alex Morgan <alex@example.test>",
            excerpt: "Matching text",
            occurred_at: "2026-12-03T10:00:00Z",
            match: "exact",
          },
        ],
        total_threads: 1,
        pending_messages: 0,
        failed_messages: 0,
        history_state: "complete",
      },
    }),
  );
  await page.route(/\/inboxes\/[^/]+\/(placement|read-state)$/, (route) => {
    const path = new URL(route.request().url()).pathname;
    const input = route.request().postDataJSON();
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    writes.push({ path, input });
    if (fail || denied)
      return route.fulfill({
        status: denied ? 403 : 503,
        json: {
          code: denied ? "forbidden" : "service_unavailable",
          message: "Unavailable",
        },
      });
    for (const id of input.thread_ids) {
      if (input.folder) folders.set(id, input.folder);
      else unread.set(id, !input.is_read);
    }
    return route.fulfill({
      json: {
        inbox_id: a,
        list_revision: String(writes.length + 1),
        threads: input.thread_ids.map(summary),
        changed_messages: input.thread_ids.length,
      },
    });
  });
  return {
    writes,
    calls: shell.calls,
    fail: (value: boolean) => (fail = value),
    deny: () => (denied = true),
  };
}
const row = (page: Page, id = firstThread) =>
  page.locator(`[data-thread-row="${id}"]`);
async function reveal(page: Page, info: TestInfo, id = firstThread) {
  const target = row(page, id);
  if (info.project.name === "mobile") {
    await target.locator("[data-thread]").focus();
    await page.keyboard.press("Tab");
  } else await target.hover();
  await expect(target.getByRole("group")).toHaveCSS("opacity", "1");
  return target.getByRole("group");
}

test("hover and keyboard replace metadata with ordered actions without changing row geometry", async ({
  page,
}, info) => {
  const state = await rowFixture(page);
  await page.goto(`/?inbox=${a}`);
  const target = row(page);
  const group = target.getByRole("group");
  await expect(group).toHaveCSS("opacity", "0");
  await expect(target.locator("time")).toHaveCSS("opacity", "1");
  const before = await target.boundingBox();
  await reveal(page, info);
  await expect(target.locator("time")).toHaveCSS("opacity", "0");
  await expect(target.locator('[class*="threadFooter"]')).toHaveCSS(
    "opacity",
    "0",
  );
  await expect(group.getByRole("button").first()).toHaveAttribute(
    "type",
    "button",
  );
  expect(
    await group
      .getByRole("button")
      .evaluateAll((buttons) =>
        buttons.map((button) => button.getAttribute("aria-label")),
      ),
  ).toEqual([
    "Delete conversation",
    "Archive conversation",
    "Mark as read for everyone: Delivery schedule for next week",
  ]);
  expect((await target.boundingBox())?.height).toBe(before?.height);
  await capture(page, `row-actions-${info.project.name}`);
  await page.mouse.move(0, 0);
  await page.evaluate(() => (document.activeElement as HTMLElement)?.blur());
  await expect(group).toHaveCSS("opacity", "0");
  await expect(target.locator("time")).toHaveCSS("opacity", "1");
  expect(state.writes).toHaveLength(0);
  expect(
    state.calls.some((call) =>
      /\/threads\/[^/]+\/(?:messages|message-headers)(?:\/|$)/.test(call),
    ),
  ).toBe(false);
});

test("the envelope toggles the row's shared read state without selection or opening", async ({
  page,
}, info) => {
  const state = await rowFixture(page);
  await page.goto(`/?inbox=${a}`);
  const group = await reveal(page, info);
  await group
    .getByRole("button", { name: /^Mark as read for everyone:/ })
    .click();
  await expect(row(page).locator("[data-thread]")).toHaveAttribute(
    "data-unread",
    "false",
  );
  await expect(
    group.getByRole("button", { name: /^Mark as unread for everyone:/ }),
  ).toBeEnabled();
  await group
    .getByRole("button", { name: /^Mark as unread for everyone:/ })
    .click();
  await expect(row(page).locator("[data-thread]")).toHaveAttribute(
    "data-unread",
    "true",
  );
  expect(state.writes.map((write) => write.input)).toEqual([
    { is_read: true, thread_ids: [firstThread] },
    { is_read: false, thread_ids: [firstThread] },
  ]);
  await expect(page).not.toHaveURL(/thread=/);
  await expect(page.locator("[data-thread-row] input:checked")).toHaveCount(0);
  expect(
    state.calls.some((call) =>
      /\/threads\/[^/]+\/(?:messages|message-headers)(?:\/|$)/.test(call),
    ),
  ).toBe(false);
});

test("delete and archive target only their row and restore keyboard focus", async ({
  page,
}, info) => {
  const state = await rowFixture(page);
  await page.goto(`/?inbox=${a}`);
  await row(page).locator("[data-thread]").focus();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");
  await expect(row(page)).toHaveCount(0);
  await expect(row(page, second).locator("[data-thread]")).toBeFocused();
  const group = await reveal(page, info, second);
  await group
    .getByRole("button", { name: "Archive conversation", exact: true })
    .click();
  await expect(page.locator("[data-thread-row]")).toHaveCount(0);
  expect(state.writes.map((write) => write.input)).toEqual([
    { folder: "trash", thread_ids: [firstThread] },
    { folder: "archive", thread_ids: [second] },
  ]);
  await expect(page).not.toHaveURL(/thread=/);
});

test("placement failure retains the row for retry and denial clears private content", async ({
  page,
}, info) => {
  const state = await rowFixture(page);
  await page.goto(`/?inbox=${a}`);
  state.fail(true);
  const group = await reveal(page, info);
  await group
    .getByRole("button", { name: "Delete conversation", exact: true })
    .click();
  await expect(
    page.getByRole("alert").filter({ hasText: "Could not move" }),
  ).toBeVisible();
  await expect(row(page)).toHaveCount(1);
  state.fail(false);
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await expect(row(page)).toHaveCount(0);
  state.deny();
  const next = await reveal(page, info, second);
  await next
    .getByRole("button", { name: "Delete conversation", exact: true })
    .click();
  await expect(page.locator("[data-thread-row]")).toHaveCount(0);
  expect(state.writes[1].input).toEqual(state.writes[0].input);
});

test("read-only members receive only the permitted envelope action", async ({
  page,
}, info) => {
  const state = await rowFixture(page, true);
  await page.goto(`/?inbox=${a}`);
  const group = await reveal(page, info);
  await expect(group.getByRole("button")).toHaveCount(1);
  await group.getByRole("button", { name: /^Mark as read/ }).click();
  await expect(row(page).locator("[data-thread]")).toHaveAttribute(
    "data-unread",
    "false",
  );
  expect(
    state.writes.every((write) => write.path.endsWith("/read-state")),
  ).toBe(true);
});

test("navigation while CSRF loads prevents a stale row mutation", async ({
  page,
}, info) => {
  const state = await rowFixture(page);
  await page.goto(`/?inbox=${a}`);
  const group = await reveal(page, info);
  let release!: () => void;
  const gate = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/auth/context", async (route) => {
    await gate;
    await route.fallback();
  });
  await group
    .getByRole("button", { name: "Delete conversation", exact: true })
    .click();
  await page.evaluate(
    (id) => window.history.pushState(null, "", `/?inbox=${id}`),
    b,
  );
  release();
  await expect(page).toHaveURL(new RegExp(b));
  await expect(row(page)).toHaveCount(0);
  expect(state.writes).toHaveLength(0);
});

test("search actions target the matching conversation without opening its body", async ({
  page,
}, info) => {
  const state = await rowFixture(page);
  await page.goto(`/?inbox=${a}`);
  await page.getByLabel("Search this inbox", { exact: true }).fill("matching");
  await page
    .getByRole("button", { name: "Search", exact: true })
    .last()
    .click();
  await expect(row(page).getByRole("group")).toHaveAttribute(
    "aria-label",
    "Actions for Matching message",
  );
  const group = await reveal(page, info);
  await group.getByRole("button", { name: /^Mark as read/ }).click();
  await expect(row(page).locator("[data-thread]")).toHaveAttribute(
    "data-unread",
    "false",
  );
  expect(state.writes[0].input.thread_ids).toEqual([firstThread]);
  expect(
    state.calls.some((call) =>
      /\/threads\/[^/]+\/(?:messages|message-headers)(?:\/|$)/.test(call),
    ),
  ).toBe(false);
});

test("split and Portuguese dark narrow rows retain readable controls and the open reader", async ({
  page,
}, info) => {
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      domain: "localhost",
      path: "/",
    },
  ]);
  await page.addInitScript(() => {
    localStorage.setItem("roostmail-theme", "dark");
    localStorage.setItem("roostmail-mail-layout", "split");
  });
  if (info.project.name === "mobile")
    await page.setViewportSize({ width: 320, height: 800 });
  const state = await rowFixture(page);
  await page.goto(`/?inbox=${a}`);
  await expect(
    page.getByRole("heading", {
      name: "Delivery schedule for next week",
      exact: true,
    }),
  ).toBeVisible();
  const group = await reveal(page, info, second);
  await expect(
    group.getByRole("button", { name: "Excluir conversa", exact: true }),
  ).toBeVisible();
  const actionBounds = await group.boundingBox();
  const subjectBounds = await row(page, second).locator("strong").boundingBox();
  expect(actionBounds).not.toBeNull();
  expect(subjectBounds).not.toBeNull();
  expect(subjectBounds!.x + subjectBounds!.width).toBeLessThanOrEqual(
    actionBounds!.x + 1,
  );
  await capture(page, `row-actions-split-${info.project.name}`);
  const bodies = state.calls.filter((call) =>
    call.includes("/messages/"),
  ).length;
  await group
    .getByRole("button", { name: "Excluir conversa", exact: true })
    .click();
  await expect(row(page, second)).toHaveCount(0);
  await expect(
    page.getByRole("heading", {
      name: "Delivery schedule for next week",
      exact: true,
    }),
  ).toBeVisible();
  expect(state.calls.filter((call) => call.includes("/messages/")).length).toBe(
    bodies,
  );
});
