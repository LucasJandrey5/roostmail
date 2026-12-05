import { test, expect, type Page } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import { fixture, a, firstThread, threadSummary } from "./mail-fixture";

test.skip(
  ({ isMobile }) => !isMobile,
  "Classic mobile interactions are scoped below 760px; desktop behavior has separate suites.",
);

const second = "50000000-0000-4000-8000-000000000002";
const messageID = "60000000-0000-4000-8000-000000000001";
const row = (page: Page, id = firstThread) =>
  page.locator(`[data-thread-row="${id}"]`);
const avatar = (page: Page, id = firstThread) =>
  row(page, id).getByRole("checkbox");

async function mobileFixture(page: Page, member = false) {
  const state = await fixture(page, { member });
  const items = [firstThread, second].map((id) => ({
    ...threadSummary(a, id),
    latest_message_id: id === firstThread ? messageID : undefined,
    favorite_message_id: null,
  }));
  await page.route("**/inboxes/*/threads?*", (route) =>
    route.fulfill({
      json: {
        items,
        total_threads: 2,
        list_revision: "1",
        history_state: "complete",
      },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  await expect(row(page)).toBeVisible();
  return state;
}

test("classic mobile rows use avatar selection and right-side favorites", async ({
  page,
}) => {
  const state = await mobileFixture(page);
  await expect(avatar(page)).toHaveCSS("opacity", "0");
  await expect(row(page).locator("[data-sender-avatar]")).toHaveCSS(
    "width",
    "40px",
  );
  await expect(
    page.getByRole("checkbox", {
      name: "Select all on this page",
      exact: true,
    }),
  ).toHaveCount(0);
  await expect(row(page).getByRole("group")).toHaveCount(0);
  const star = row(page).getByRole("button", {
    name: /Add message to favorites/,
  });
  const content = row(page).locator("[data-thread]");
  const starBox = (await star.boundingBox())!,
    contentBox = (await content.boundingBox())!;
  expect(starBox.x).toBeGreaterThanOrEqual(contentBox.x + contentBox.width);
  expect(starBox.width).toBeGreaterThanOrEqual(44);
  expect((await row(page).boundingBox())!.height).toBeGreaterThanOrEqual(100);
  expect(
    state.calls.some(
      (call) => call.startsWith("PATCH") || /message-headers/.test(call),
    ),
  ).toBe(false);
});

test("avatar and message taps select without opening bodies, and Escape restores browsing", async ({
  page,
}) => {
  const state = await mobileFixture(page);
  await row(page).locator("label").tap();
  await expect(
    page.getByRole("button", { name: "Exit selection", exact: true }),
  ).toBeVisible();
  await expect(page.getByRole("search")).toBeHidden();
  await expect(
    row(page).getByRole("button", { name: /Add message to favorites/ }),
  ).toBeHidden();
  await row(page, second).locator("[data-thread]").tap();
  await expect(avatar(page, second)).toBeChecked();
  await expect(
    page.getByRole("status").filter({ hasText: "2 selected" }),
  ).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(avatar(page)).not.toBeChecked();
  await expect(avatar(page)).toBeFocused();
  await expect(page.getByRole("search")).toBeVisible();
  expect(
    state.calls.some(
      (call) => call.startsWith("PATCH") || /message-headers/.test(call),
    ),
  ).toBe(false);
});

test("long press selects at 500ms and consumes the release click", async ({
  page,
}) => {
  const state = await mobileFixture(page);
  await page.clock.install();
  await page.clock.pauseAt(new Date(Date.now() + 1000));
  const content = row(page).locator("[data-thread]");
  await content.dispatchEvent("pointerdown", {
    button: 0,
    pointerId: 1,
    pointerType: "touch",
    isPrimary: true,
    clientX: 120,
    clientY: 160,
  });
  await page.clock.runFor(499);
  await expect(avatar(page)).not.toBeChecked();
  await page.clock.runFor(1);
  await expect(avatar(page)).toBeChecked();
  await content.dispatchEvent("pointerup", {
    pointerId: 1,
    pointerType: "touch",
  });
  await content.dispatchEvent("click", { detail: 1 });
  await expect(avatar(page)).toBeChecked();
  await expect(page).not.toHaveURL(/thread=/);
  expect(
    state.calls.some(
      (call) => call.startsWith("PATCH") || /message-headers/.test(call),
    ),
  ).toBe(false);
});

test("scroll movement, pointer cancellation and unmount cancel a pending hold", async ({
  page,
}) => {
  await mobileFixture(page);
  await page.clock.install();
  await page.clock.pauseAt(new Date(Date.now() + 1000));
  const content = row(page).locator("[data-thread]");
  const start = {
    button: 0,
    pointerId: 2,
    pointerType: "touch",
    isPrimary: true,
    clientX: 120,
    clientY: 160,
  };
  await content.dispatchEvent("pointerdown", start);
  await content.dispatchEvent("pointermove", { ...start, clientY: 180 });
  await page.clock.runFor(600);
  await expect(avatar(page)).not.toBeChecked();
  await content.dispatchEvent("pointerdown", start);
  await content.dispatchEvent("pointercancel", { pointerId: 2 });
  await page.clock.runFor(600);
  await expect(avatar(page)).not.toBeChecked();
  await content.dispatchEvent("pointerdown", start);
  await page.goto(`/?inbox=${a}&folder=trash`);
  await page.clock.runFor(600);
  await expect(
    page.getByRole("button", { name: "Exit selection", exact: true }),
  ).toHaveCount(0);
});

test("overflow offers explicit selection and read-only users keep permitted actions", async ({
  page,
}) => {
  await mobileFixture(page, true);
  await page
    .getByRole("button", { name: "Selection options", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Select messages", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Exit selection", exact: true }),
  ).toBeVisible();
  await avatar(page).check();
  await expect(
    page.getByRole("button", {
      name: "Mark selected as read for everyone",
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", {
      name: "Delete selected conversations",
      exact: true,
    }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("button", {
      name: "Archive selected conversations",
      exact: true,
    }),
  ).toHaveCount(0);
  await page
    .getByRole("button", { name: "Selection options", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Select all on this page", exact: true })
    .click();
  await expect(avatar(page, second)).toBeChecked();
});

test("contextual shared actions retain selection on failure and refresh after archive", async ({
  page,
}) => {
  const state = await mobileFixture(page);
  const read = new Set<string>(),
    archived = new Set<string>();
  const writes: Record<string, unknown>[] = [];
  let fail = true;
  const summary = (id: string) => ({
    ...threadSummary(a, id),
    folder: archived.has(id) ? "archive" : "inbox",
    has_unread: !read.has(id),
    unread_message_count: read.has(id) ? 0 : 2,
    read_version: String(writes.length),
  });
  await page.route("**/inboxes/*/threads?*", (route) =>
    route.fulfill({
      json: {
        items: [firstThread, second]
          .filter((id) => !archived.has(id))
          .map(summary),
        total_threads: 2 - archived.size,
        history_state: "complete",
        list_revision: String(writes.length + 1),
      },
    }),
  );
  await page.route(/\/inboxes\/[^/]+\/(read-state|placement)$/, (route) => {
    const input = route.request().postDataJSON();
    writes.push(input);
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    if (fail)
      return route.fulfill({
        status: 503,
        json: { code: "service_unavailable", message: "Unavailable" },
      });
    for (const id of input.thread_ids) {
      if (input.folder) archived.add(id);
      else if (input.is_read) read.add(id);
    }
    return route.fulfill({
      json: {
        inbox_id: a,
        list_revision: String(writes.length + 1),
        changed_messages: input.thread_ids.length,
        threads: input.thread_ids.map(summary),
      },
    });
  });
  await avatar(page).check();
  await row(page, second).locator("[data-thread]").click();
  await page
    .getByRole("button", {
      name: "Mark selected as read for everyone",
      exact: true,
    })
    .click();
  await expect(
    page.getByRole("button", { name: "Try again", exact: true }),
  ).toBeVisible();
  await expect(avatar(page)).toBeChecked();
  fail = false;
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await expect(
    page.getByRole("button", {
      name: "Mark selected as unread for everyone",
      exact: true,
    }),
  ).toBeVisible();
  expect(read.size).toBe(2);
  await expect(
    page.getByRole("button", {
      name: "Mark selected as unread for everyone",
      exact: true,
    }),
  ).toBeFocused();
  await page
    .getByRole("button", {
      name: "Archive selected conversations",
      exact: true,
    })
    .click();
  await expect(page.locator("[data-thread-row]")).toHaveCount(0);
  await expect(page.getByRole("search")).toBeVisible();
  expect(writes).toEqual([
    { is_read: true, thread_ids: [firstThread, second] },
    { is_read: true, thread_ids: [firstThread, second] },
    { folder: "archive", thread_ids: [firstThread, second] },
  ]);
  expect(state.calls.some((call) => /message-headers/.test(call))).toBe(false);
  await page
    .getByRole("button", { name: "Selection options", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Refresh", exact: true }),
  ).toBeEnabled();
});

test("Portuguese dark classic rows and contextual actions fit at 320px", async ({
  page,
}) => {
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      url: process.env.APP_URL ?? "http://localhost:3100",
    },
  ]);
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-theme", "dark"),
  );
  await page.setViewportSize({ width: 320, height: 800 });
  await mobileFixture(page);
  await mkdir("/tmp/roostmail-mobile-classic", { recursive: true });
  await page.screenshot({
    path: "/tmp/roostmail-mobile-classic/normal-pt-dark.png",
  });
  await avatar(page).check();
  for (const button of await page
    .locator('[class*="listToolbar"] button:visible')
    .all())
    await expect(button).toBeInViewport();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: "/tmp/roostmail-mobile-classic/selected-pt-dark.png",
  });
});
