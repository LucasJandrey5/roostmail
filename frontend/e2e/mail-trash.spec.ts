import { selectPageRows } from "./mail-fixture";
import { test, expect, type Page } from "@playwright/test";
import {
  a,
  b,
  firstThread,
  fixture,
  threadSummary,
  message,
  headerPage,
  capture,
  openMailNavigation,
} from "./mail-fixture";

const second = "50000000-0000-4000-8000-000000000002";
async function trashFixture(
  page: Page,
  readOnly = false,
  initialFolder = "inbox",
) {
  await fixture(page, { member: readOnly });
  const folders = new Map([
    [firstThread, initialFolder],
    [second, initialFolder],
  ]);
  const writes: { folder: string; thread_ids: string[] }[] = [];
  let fail = false,
    denied = false;
  const summary = (id: string) => ({
    ...threadSummary(a, id),
    folder: folders.get(id) ?? "inbox",
  });
  await page.route("**/threads/*/read-state", (route) => {
    const id = new URL(route.request().url()).pathname.split("/")[6];
    return route.fulfill({
      json: {
        thread: { ...summary(id), has_unread: false, unread_message_count: 0 },
        read_version: "2",
      },
    });
  });
  await page.route("**/threads?*", (route) => {
    const folder =
      new URL(route.request().url()).searchParams.get("folder") ?? "inbox";
    const items = [...folders]
      .filter(([, value]) => folder === value)
      .map(([id]) => summary(id));
    return route.fulfill({
      json: {
        items,
        total_threads: items.length,
        history_state: "complete",
        list_revision: String(writes.length + 1),
      },
    });
  });
  await page.route("**/threads/*/message-headers?*", (route) => {
    const url = new URL(route.request().url());
    const id = url.pathname.split("/")[6];
    return route.fulfill({
      json: headerPage(
        {
          thread: summary(id),
          items: [message({ thread_id: id })],
          read_version: "1",
          snapshot_token: "trash-snapshot",
        },
        url,
      ),
    });
  });
  await page.route("**/inboxes/*/placement", (route) => {
    const input = route.request().postDataJSON();
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    writes.push(input);
    if (fail || denied)
      return route.fulfill({
        status: denied ? 403 : 503,
        json: {
          code: denied ? "forbidden" : "service_unavailable",
          message: "Unavailable",
        },
      });
    for (const id of input.thread_ids) folders.set(id, input.folder);
    return route.fulfill({
      json: {
        inbox_id: a,
        list_revision: String(writes.length + 1),
        threads: input.thread_ids.map(summary),
      },
    });
  });
  return {
    writes,
    fail: (value: boolean) => (fail = value),
    deny: () => (denied = true),
  };
}

test("delete from the reader and restore from Trash", async ({
  page,
}, info) => {
  const state = await trashFixture(page);
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  const remove = page.getByRole("button", {
    name: "Delete conversation",
    exact: true,
  });
  await expect(remove).toBeVisible();
  await capture(page, `trash-reader-${info.project.name}`);
  await remove.focus();
  await page.keyboard.press("Enter");
  await expect.poll(() => state.writes.length).toBe(1);
  expect(state.writes[0]).toEqual({
    folder: "trash",
    thread_ids: [firstThread],
  });
  await expect(page).not.toHaveURL(/thread=/);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Trash", exact: true }).click();
  await page.locator(`[data-thread="${firstThread}"]`).click();
  const reader = page.getByRole("region", {
    name: "Message reader",
    exact: true,
  });
  await expect(
    page.getByRole("button", { name: "Delete conversation", exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: /permanently|empty trash/i }),
  ).toHaveCount(0);
  await page
    .getByRole("button", { name: "Move to Inbox", exact: true })
    .click();
  await expect.poll(() => state.writes.length).toBe(2);
  expect(state.writes[1]).toEqual({
    folder: "inbox",
    thread_ids: [firstThread],
  });
  await expect(reader).toHaveCount(0);
});

test("selected delete retains rows on failure and supports retry", async ({
  page,
}, info) => {
  const state = await trashFixture(page);
  await page.goto(`/?inbox=${a}`);
  await selectPageRows(page);
  state.fail(true);
  await page
    .getByRole("button", { name: "Delete selected conversations" })
    .click();
  await expect(
    page.getByRole("alert").filter({ hasText: "Could not move" }),
  ).toBeVisible();
  expect(state.writes[0]).toEqual({
    folder: "trash",
    thread_ids: [firstThread, second],
  });
  await expect(page.locator("[data-thread]")).toHaveCount(2);
  await capture(page, `trash-retry-${info.project.name}`);
  state.fail(false);
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  await expect(page.locator("[data-thread]")).toHaveCount(0);
  expect(state.writes[1]).toEqual(state.writes[0]);
});

test("Spam can be deleted and Trash selection can be restored", async ({
  page,
}) => {
  const state = await trashFixture(page, false, "spam");
  await page.goto(`/?inbox=${a}&folder=spam`);
  await selectPageRows(page);
  await page
    .getByRole("button", { name: "Delete selected conversations" })
    .click();
  await expect(page.locator("[data-thread]")).toHaveCount(0);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Trash", exact: true }).click();
  await selectPageRows(page);
  await expect(
    page.getByRole("button", { name: "Delete selected conversations" }),
  ).toHaveCount(0);
  await page
    .getByRole("button", { name: "Move selected conversations to Inbox" })
    .click();
  await expect(page.locator("[data-thread]")).toHaveCount(0);
  expect(state.writes.map((write) => write.folder)).toEqual(["trash", "inbox"]);
});

test("read-only users cannot delete and a denied deletion clears private mail", async ({
  page,
}) => {
  await trashFixture(page, true);
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  await expect(
    page.getByRole("heading", {
      name: "Delivery schedule for next week",
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Delete conversation", exact: true }),
  ).toHaveCount(0);
  await page.unrouteAll({ behavior: "wait" });
  const state = await trashFixture(page);
  await page.reload();
  state.deny();
  await page
    .getByRole("button", { name: "Delete conversation", exact: true })
    .click();
  await expect(
    page.getByRole("heading", {
      name: "Delivery schedule for next week",
      exact: true,
    }),
  ).toHaveCount(0);
});

test("inbox navigation cancels deletion while CSRF is pending", async ({
  page,
}) => {
  const state = await trashFixture(page);
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  await expect(
    page.getByRole("button", { name: "Delete conversation", exact: true }),
  ).toBeVisible();
  let release!: () => void;
  const gate = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/auth/context", async (route) => {
    await gate;
    await route.fallback();
  });
  await page
    .getByRole("button", { name: "Delete conversation", exact: true })
    .click();
  await page.evaluate(
    (id) => window.history.pushState(null, "", `/?inbox=${id}`),
    b,
  );
  release();
  await expect(page).toHaveURL(new RegExp(b));
  await expect(
    page.getByRole("button", { name: "Delete conversation", exact: true }),
  ).toHaveCount(0);
  expect(state.writes).toHaveLength(0);
});

test("Portuguese dark delete control fits at 320px", async ({ page }, info) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      domain: "localhost",
      path: "/",
    },
  ]);
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-theme", "dark"),
  );
  await trashFixture(page);
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  await expect(
    page.getByRole("button", { name: "Excluir conversa", exact: true }),
  ).toBeVisible();
  await capture(page, `trash-portuguese-${info.project.name}`);
});
