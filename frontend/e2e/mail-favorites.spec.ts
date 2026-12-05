import { mockMessagePages } from "./mail-fixture";
import { test, expect, type Page } from "@playwright/test";
import {
  a,
  b,
  firstThread,
  fixture,
  message,
  threadSummary,
  chooseFolder,
  chooseAccount,
  capture,
} from "./mail-fixture";

const m1 = "60000000-0000-4000-8000-000000000001";
const m2 = "60000000-0000-4000-8000-000000000002";
const url = `/?inbox=${a}`;
const state = () => ({
  marked: new Set<string>(),
  revision: 1,
  failure: 0,
  writes: [] as { is_favorite: boolean }[],
  gets: [] as string[],
});

async function favorites(page: Page, shared = state(), readOnly = false) {
  await fixture(page, { member: readOnly });
  const summary = () => ({
    ...threadSummary(),
    message_count: 2,
    has_unread: false,
    unread_message_count: 0,
    latest_message_id: m2,
    favorite_message_id: shared.marked.has(m2)
      ? m2
      : shared.marked.has(m1)
        ? m1
        : null,
  });
  await page.route("**/inboxes/*/threads?*", async (route) => {
    const request = new URL(route.request().url());
    const show =
      request.pathname.includes(a) &&
      (request.searchParams.get("folder") !== "favorites" ||
        shared.marked.size > 0);
    await route.fulfill({
      json: {
        items: show ? [summary()] : [],
        list_revision: String(shared.revision),
        history_state: "complete",
      },
    });
  });
  await mockMessagePages(page, async (route) => {
    shared.gets.push(route.request().url());
    await route.fulfill({
      json: {
        thread: summary(),
        snapshot_token: "fixed-snapshot",
        read_version: "0",
        items: [m1, m2].map((id) =>
          message({
            id,
            is_read: true,
            is_favorite: shared.marked.has(id),
            direction: id === m2 ? "outbound" : "inbound",
            subject: id === m1 ? "Original message" : "Latest reply",
          }),
        ),
      },
    });
  });
  await page.route("**/messages/*/favorite", async (route) => {
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    const input = route.request().postDataJSON();
    shared.writes.push(input);
    if (shared.failure)
      return route.fulfill({
        status: shared.failure,
        json: {
          code:
            shared.failure === 404 ? "mail_not_found" : "service_unavailable",
          message: "Unavailable",
        },
      });
    const id = new URL(route.request().url()).pathname.split("/")[6];
    if (input.is_favorite) shared.marked.add(id);
    else shared.marked.delete(id);
    shared.revision++;
    await route.fulfill({
      json: {
        inbox_id: a,
        message_id: id,
        is_favorite: input.is_favorite,
        thread: summary(),
        list_revision: String(shared.revision),
      },
    });
  });
  return shared;
}

test("authorized teammates share inbox favorites across sessions without opening or reading mail", async ({
  page,
  browser,
}) => {
  const shared = await favorites(page);
  await page.goto(url);
  const add = page.getByRole("button", { name: /Add message to favorites/ });
  await add.focus();
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("button", { name: /Remove message from favorites/ }),
  ).toHaveAttribute("aria-pressed", "true");
  expect(shared.writes).toEqual([{ is_favorite: true }]);
  expect(shared.gets).toHaveLength(0);
  // Another authenticated session receives the same inbox state.
  const other = await browser.newContext({
    viewport: { width: 1280, height: 850 },
  });
  try {
    const second = await other.newPage();
    await favorites(second, shared);
    await second.goto(
      `${process.env.APP_URL ?? "http://localhost:3100"}/?inbox=${a}&folder=favorites`,
    );
    await expect(
      second.locator(`[data-thread="${firstThread}"]`),
    ).toBeVisible();
    await second
      .getByRole("button", { name: /Remove message from favorites/ })
      .click();
    await expect(
      second.getByRole("heading", { name: "No favorites yet" }),
    ).toBeVisible();
    expect(shared.writes).toEqual([
      { is_favorite: true },
      { is_favorite: false },
    ]);
  } finally {
    await other.close();
  }
  await page.reload();
  await expect(
    page.getByRole("button", { name: /Add message to favorites/ }),
  ).toHaveAttribute("aria-pressed", "false");
  await chooseAccount(page, b);
  await chooseFolder(page, "Favorites");
  await expect(
    page.getByRole("heading", { name: "No favorites yet" }),
  ).toBeVisible();
});

test("individual reader stars preserve other favorites and favorite navigation anchors the marked message", async ({
  page,
}) => {
  const shared = await favorites(page);
  shared.marked.add(m1);
  await page.goto(`${url}&folder=favorites`);
  await page.locator(`[data-thread="${firstThread}"]`).click();
  await expect.poll(() => shared.gets.length).toBeGreaterThan(0);
  expect(new URL(shared.gets[0]).searchParams.get("anchor_message_id")).toBe(
    m1,
  );
  const first = page.locator(`[data-message="${m1}"]`);
  const last = page.locator(`[data-message="${m2}"]`);
  await expect(
    first.getByRole("button", { name: /Remove message from favorites/ }),
  ).toHaveAttribute("aria-pressed", "true");
  await last.getByRole("button", { name: /Add message to favorites/ }).click();
  await expect(
    last.getByRole("button", { name: /Remove message from favorites/ }),
  ).toHaveAttribute("aria-pressed", "true");
  await first
    .getByRole("button", { name: /Remove message from favorites/ })
    .click();
  await expect(
    first.getByRole("button", { name: /Add message to favorites/ }),
  ).toHaveAttribute("aria-pressed", "false");
  await page.getByRole("button", { name: "Back to conversations" }).click();
  await expect(page.locator(`[data-thread="${firstThread}"]`)).toBeVisible();
  expect([...shared.marked]).toEqual([m2]);
});

test("failed saves retain the star state, offer retry and clear private content on revoked access", async ({
  page,
}) => {
  const shared = await favorites(page);
  shared.failure = 503;
  await page.goto(url);
  const add = page.getByRole("button", { name: /Add message to favorites/ });
  await add.click();
  await expect(
    page.getByRole("alert").filter({ hasText: "Could not save the favorite" }),
  ).toContainText("Could not save the favorite");
  await expect(add).toHaveAttribute("aria-pressed", "false");
  shared.failure = 0;
  await add.click();
  const remove = page.getByRole("button", {
    name: /Remove message from favorites/,
  });
  await expect(remove).toBeVisible();
  await expect(
    page.getByRole("alert").filter({ hasText: "Could not save the favorite" }),
  ).toHaveCount(0);
  shared.failure = 404;
  await remove.click();
  await expect(page.locator(`[data-thread="${firstThread}"]`)).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: /Remove message from favorites/ }),
  ).toHaveCount(0);
});

test("changing inbox while CSRF loads cancels the favorite mutation", async ({
  page,
}) => {
  const shared = await favorites(page);
  await page.goto(url);
  await expect(
    page.getByRole("button", { name: /Add message to favorites/ }),
  ).toBeVisible();
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  let waiting = false;
  await page.route("**/auth/context", async (route) => {
    waiting = true;
    await held;
    await route.fallback();
  });
  await page.getByRole("button", { name: /Add message to favorites/ }).click();
  await expect.poll(() => waiting).toBe(true);
  await chooseAccount(page, b);
  release();
  await expect(page).toHaveURL(new RegExp(`inbox=${b}`));
  await expect(
    page.getByRole("heading", { name: "No conversations stored yet" }),
  ).toBeVisible();
  expect(shared.writes).toHaveLength(0);
});

test("favorites remain accessible in Portuguese, dark theme and narrow layouts", async ({
  page,
}, info) => {
  const shared = await favorites(page);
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
  await page.setViewportSize(
    info.project.name === "mobile"
      ? { width: 320, height: 780 }
      : { width: 1440, height: 900 },
  );
  await page.goto(url);
  await page
    .getByRole("button", { name: /Adicionar mensagem aos favoritos/ })
    .click();
  await expect(
    page.getByRole("button", { name: /Remover mensagem dos favoritos/ }),
  ).toHaveAttribute("aria-pressed", "true");
  await capture(page, `favorites-${info.project.name}-list`);
  await page
    .locator(`[data-thread="${firstThread}"]`)
    .getByText("Alex Morgan", { exact: true })
    .click();
  await expect(page.locator(`[data-message="${m2}"]`)).toBeVisible();
  await capture(page, `favorites-${info.project.name}-reader`);
  expect(shared.writes).toHaveLength(1);
});

test("search stars target the matching message and preserve its reader anchor", async ({
  page,
}) => {
  const shared = await favorites(page);
  await page.route("**/mail-search?*", (route) =>
    route.fulfill({
      json: {
        backend: "postgresql",
        pending_messages: 0,
        failed_messages: 0,
        history_state: "complete",
        items: [
          {
            thread: {
              ...threadSummary(),
              latest_message_id: m2,
              favorite_message_id: null,
            },
            message_id: m1,
            subject: "Original message",
            sender: "Alex <alex@example.test>",
            occurred_at: message().occurred_at,
            excerpt: "Matching original",
            match: "exact",
            is_favorite: false,
          },
        ],
      },
    }),
  );
  await page.goto(url);
  await page.getByRole("searchbox").fill("original");
  await page.getByRole("searchbox").press("Enter");
  await expect(page.locator(`[data-thread="${firstThread}"]`)).toContainText(
    "Original message",
  );
  await page.getByRole("button", { name: /Add message to favorites/ }).click();
  await expect(
    page.getByRole("button", { name: /Remove message from favorites/ }),
  ).toBeVisible();
  expect([...shared.marked]).toEqual([m1]);
  expect(shared.gets).toHaveLength(0);
  await page.locator(`[data-thread="${firstThread}"]`).click();
  await expect(page.locator(`[data-message="${m1}"]`)).toBeVisible();
  expect(new URL(shared.gets[0]).searchParams.get("anchor_message_id")).toBe(
    m1,
  );
});

test("split layout updates the star without replacing the open reader snapshot", async ({
  page,
}) => {
  const shared = await favorites(page);
  shared.marked.add(m1);
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-mail-layout", "split"),
  );
  await page.goto(`${url}&folder=favorites`);
  await expect(page.locator(`[data-message="${m1}"]`)).toBeVisible();
  const gets = shared.gets.length;
  const remove = page
    .locator(`[data-message="${m1}"]`)
    .getByRole("button", { name: /Remove message from favorites/ });
  await remove.click();
  await expect(
    page.getByRole("heading", { name: "No favorites yet" }),
  ).toBeVisible();
  await expect(page.locator(`[data-message="${m1}"]`)).toBeVisible();
  expect(shared.gets).toHaveLength(gets);
});

test("read-only members can consult shared favorites without mutation controls", async ({
  page,
}) => {
  const shared = state();
  shared.marked.add(m1);
  await favorites(page, shared, true);
  await page.goto(`${url}&folder=favorites`);
  await expect(
    page.getByRole("img", { name: "Favorite in this inbox" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: /message (to|from) favorites/ }),
  ).toHaveCount(0);
  await page.locator(`[data-thread="${firstThread}"]`).click();
  await expect(
    page
      .locator(`[data-message="${m1}"]`)
      .getByRole("img", { name: "Favorite in this inbox" }),
  ).toBeVisible();
  expect(shared.writes).toHaveLength(0);
});
