import { selectPageRows } from "./mail-fixture";
import { test, expect, type Page } from "@playwright/test";
import {
  a,
  b,
  firstThread,
  fixture,
  threadSummary,
  capture,
  openMailNavigation,
} from "./mail-fixture";

const second = "50000000-0000-4000-8000-000000000002";
async function archiveFixture(page: Page, readOnly = false) {
  await fixture(page, { member: readOnly });
  const folders = new Map([
    [firstThread, "inbox"],
    [second, "inbox"],
  ]);
  const writes: { folder: string; thread_ids: string[] }[] = [];
  let fail = false,
    revoke = false;
  await page.route("**/threads?*", (route) => {
    const folder =
      new URL(route.request().url()).searchParams.get("folder") ?? "inbox";
    const items = [...folders]
      .filter(([, value]) => value === folder)
      .map(([id, value]) => ({ ...threadSummary(a, id), folder: value }));
    return route.fulfill({
      json: {
        items,
        total_threads: items.length,
        list_revision: String(writes.length + 1),
        history_state: "complete",
      },
    });
  });
  await page.route("**/inboxes/*/placement", (route) => {
    const input = route.request().postDataJSON();
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    writes.push(input);
    if (fail || revoke)
      return route.fulfill({
        status: revoke ? 403 : 503,
        json: {
          code: revoke ? "forbidden" : "service_unavailable",
          message: "Unavailable",
        },
      });
    for (const id of input.thread_ids) folders.set(id, input.folder);
    return route.fulfill({
      json: {
        inbox_id: a,
        list_revision: String(writes.length + 1),
        threads: input.thread_ids.map((id: string) => ({
          ...threadSummary(a, id),
          folder: input.folder,
        })),
      },
    });
  });
  return {
    writes,
    fail: (value: boolean) => (fail = value),
    revoke: () => (revoke = true),
  };
}

test("archive from the reader and restore selected conversations", async ({
  page,
}, info) => {
  const state = await archiveFixture(page);
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  const archive = page.getByRole("button", {
    name: "Archive conversation",
    exact: true,
  });
  await expect(archive).toBeVisible();
  await capture(page, `archive-reader-${info.project.name}`);
  await archive.focus();
  await page.keyboard.press("Enter");
  await expect.poll(() => state.writes.length).toBe(1);
  expect(state.writes[0]).toEqual({
    folder: "archive",
    thread_ids: [firstThread],
  });
  await expect(page).not.toHaveURL(/thread=/);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Archive", exact: true }).click();
  const row = page.getByRole("button", {
    name: /Alex Morgan.*Delivery schedule/,
  });
  await expect(row).toBeVisible();
  await selectPageRows(page);
  await page
    .getByRole("button", { name: "Move selected conversations to Inbox" })
    .click();
  await expect.poll(() => state.writes.length).toBe(2);
  expect(state.writes[1]).toEqual({
    folder: "inbox",
    thread_ids: [firstThread],
  });
  await expect(row).toHaveCount(0);
});

test("selected archive is atomic and failures retain rows for retry", async ({
  page,
}) => {
  const state = await archiveFixture(page);
  await page.goto(`/?inbox=${a}`);
  await selectPageRows(page);
  state.fail(true);
  await page
    .getByRole("button", { name: "Archive selected conversations" })
    .click();
  await expect(
    page.getByRole("alert").filter({ hasText: "Could not move" }),
  ).toContainText("Could not move");
  expect(state.writes[0].thread_ids).toEqual([firstThread, second]);
  await expect(page.locator("[data-thread]")).toHaveCount(2);
  state.fail(false);
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  await expect(page.locator("[data-thread]")).toHaveCount(0);
  expect(state.writes[1]).toEqual(state.writes[0]);
});

test("denied archive clears private content and read-only users have no archive action", async ({
  page,
}) => {
  const state = await archiveFixture(page);
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  state.revoke();
  await page
    .getByRole("button", { name: "Archive conversation", exact: true })
    .click();
  await expect(
    page.getByRole("heading", {
      name: "Delivery schedule for next week",
      exact: true,
    }),
  ).toHaveCount(0);
  await page.unrouteAll({ behavior: "wait" });
  await archiveFixture(page, true);
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  await expect(
    page.getByRole("heading", {
      name: "Delivery schedule for next week",
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Archive conversation", exact: true }),
  ).toHaveCount(0);
});

test("switching inbox while CSRF loads cancels the archive request", async ({
  page,
}) => {
  const state = await archiveFixture(page);
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  await expect(
    page.getByRole("button", { name: "Archive conversation", exact: true }),
  ).toBeVisible();
  let release!: () => void;
  const gate = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/auth/context", async (route) => {
    await gate;
    await route.fallback();
  });
  await page
    .getByRole("button", { name: "Archive conversation", exact: true })
    .click();
  await page.evaluate(
    (id) => window.history.pushState(null, "", `/?inbox=${id}`),
    b,
  );
  release();
  await expect(page).toHaveURL(new RegExp(b));
  await expect(
    page.getByRole("button", { name: "Archive conversation", exact: true }),
  ).toHaveCount(0);
  expect(state.writes).toHaveLength(0);
});

test("Portuguese dark archive controls fit a narrow viewport", async ({
  page,
}, info) => {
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
  await archiveFixture(page);
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  await expect(
    page.getByRole("button", { name: "Arquivar conversa", exact: true }),
  ).toBeVisible();
  await capture(page, `archive-portuguese-${info.project.name}`);
});
