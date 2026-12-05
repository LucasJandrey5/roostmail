import { test, expect } from "@playwright/test";
import {
  a,
  b,
  firstThread,
  fixture,
  capture,
  chooseAccount,
  chooseFolder,
  openMailNavigation,
  openPreferences,
} from "./mail-fixture";

test("account, folder and conversation history preserves URL, focus and list scroll", async ({
  page,
}) => {
  const f = await fixture(page);
  await page.goto(`/?view=mail&inbox=${a}&source=retained`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "More accounts" }).click();
  await expect(
    page.getByRole("button", { name: /Operations.*operations@example\.test/ }),
  ).toBeVisible();
  await chooseFolder(page, "Archive");
  await expect(page).toHaveURL(/folder=archive/);
  const row = page
    .locator("button[data-thread]")
    .filter({ hasText: /Delivery schedule for next week/ });
  await row.click();
  await expect(
    page.getByRole("heading", { name: "Delivery schedule for next week" }),
  ).toBeFocused();
  await expect(page).toHaveURL(new RegExp(`thread=${firstThread}`));
  await page.goBack();
  await expect(row).toBeFocused();
  await page.goForward();
  await expect(
    page.getByRole("heading", { name: "Delivery schedule for next week" }),
  ).toBeFocused();
  await page.getByRole("button", { name: "Back to conversations" }).click();
  const tenth = page.getByRole("button", { name: /Customer question 10/ });
  await tenth.scrollIntoViewIfNeeded();
  const listScroll = await tenth.evaluate(
    (element) => element.parentElement!.scrollTop,
  );
  await tenth.click();
  await page.getByRole("button", { name: "Back to conversations" }).click();
  await expect(
    page.getByRole("button", { name: /Customer question 10/ }),
  ).toBeFocused();
  expect(
    await tenth.evaluate((element) => element.parentElement!.scrollTop),
  ).toBeCloseTo(listScroll, 0);
  await chooseAccount(page, b);
  await openMailNavigation(page);
  await expect(page.getByRole("heading", { name: /^billing$/i })).toBeVisible();
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule for next week/ }),
  ).toHaveCount(0);
  await expect(page).toHaveURL(/source=retained/);
  expect(new URL(page.url()).searchParams.get("thread")).toBeNull();
  expect(f.calls.some((call) => call.endsWith("/message-headers"))).toBe(true);
  await page.getByRole("button", { name: "Inbox settings" }).click();
  await expect(page).toHaveURL(/\/settings(?:\?|$)/);
  await page.goBack();
  await expect(page.locator("h1")).toHaveText("Mail");
});

test("list failure, stale pagination, empty folder and revoked access recover honestly", async ({
  page,
}) => {
  const f = await fixture(page);
  f.failList(true);
  await page.goto(`/?view=mail&inbox=${a}`);
  await expect(
    page
      .getByRole("region", { name: "Conversations", exact: true })
      .getByRole("alert"),
  ).toBeVisible();
  f.failList(false);
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule/ }),
  ).toBeVisible();
  f.stale(true);
  await page.getByRole("button", { name: "Next page" }).click();
  await expect(
    page.getByText("The conversation list changed. Reload it to continue."),
  ).toBeInViewport();
  f.stale(false);
  await page.getByRole("button", { name: "Reload conversations" }).click();
  await page.getByRole("button", { name: "Next page" }).click();
  await expect(
    page.getByRole("button", { name: /Older conversation/ }),
  ).toBeVisible();
  await chooseFolder(page, "Trash");
  await expect(
    page.getByRole("heading", { name: "This folder is empty" }),
  ).toBeVisible();
  f.revoke();
  await chooseAccount(page, b);
  await expect(
    page
      .getByRole("main")
      .getByRole("alert")
      .filter({ hasText: "no longer have access" }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: /Customer question/ }),
  ).toHaveCount(0);
});

test("mail navigation keeps technical connection states out of the folder sidebar", async ({
  page,
}) => {
  const f = await fixture(page);
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  const sidebar = page.getByRole("complementary", { name: "Folders" });
  await expect(
    sidebar.getByRole("navigation", { name: "Folders" }).getByRole("button"),
  ).toHaveCount(6);
  await expect(sidebar.locator("dl")).toHaveCount(0);
  await expect(
    sidebar.getByText("Not implemented yet", { exact: true }),
  ).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Sync history" })).toHaveCount(
    0,
  );
  expect(
    f.calls.some(
      (call) => call.includes("mail-sync") || call.includes("mail-webhook"),
    ),
  ).toBe(false);
});

test("read-only member sees stored history without administrator controls", async ({
  page,
}) => {
  await fixture(page, { member: true });
  await page.goto(`/?view=mail&inbox=${b}`);
  await expect(
    page.getByRole("button", { name: /Billing question 1 / }),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Sync history" })).toHaveCount(
    0,
  );
  await openPreferences(page);
  await page.getByRole("link", { name: "Open settings", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Connections", exact: true }),
  ).toHaveCount(0);
});

test("empty accounts do not fabricate history", async ({ page }) => {
  await fixture(page, { empty: true });
  await page.goto("/?view=mail");
  await expect(
    page.getByText("You do not have access to any inboxes yet."),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Choose an account" }),
  ).toBeVisible();
});

test("both languages and themes keep navigation usable", async ({
  page,
}, info) => {
  await fixture(page);
  await page.setViewportSize(
    info.project.name === "mobile"
      ? { width: 390, height: 844 }
      : { width: 1440, height: 1000 },
  );
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  for (const locale of ["en", "pt-BR"]) {
    await page.context().addCookies([
      {
        name: "roostmail-locale",
        value: locale,
        url: process.env.APP_URL ?? "http://localhost:3100",
      },
    ]);
    await page.goto(`/?view=mail&inbox=${a}&source=retained`);
    for (const theme of ["light", "dark"]) {
      const label = locale === "en" ? "Dark theme" : "Tema escuro";
      await openPreferences(page);
      await page
        .getByRole("switch", { name: label, exact: true })
        .setChecked(theme === "dark");
      await page.keyboard.press("Escape");
      await expect(
        page
          .locator("button[data-thread]")
          .filter({ hasText: /Delivery schedule/ }),
      ).toBeVisible();
      await capture(page, `${info.project.name}-${locale}-${theme}`);
    }
  }
  await page
    .locator("button[data-thread]")
    .filter({ hasText: /Delivery schedule/ })
    .click();
  await expect(
    page.getByRole("button", { name: "Voltar às conversas" }),
  ).toBeVisible();
  await capture(page, `reader-${info.project.name}`);
  await page.setViewportSize({ width: 320, height: 780 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  expect(errors).toEqual([]);
});

test("a late list response cannot replace another account or deep-linked selection", async ({
  page,
}) => {
  await fixture(page);
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(`**/inboxes/${a}/threads?*`, async (route) => {
    await held;
    await route.fulfill({
      json: { items: [], list_revision: "1", history_state: "complete" },
    });
  });
  await page.goto(`/?view=mail&inbox=${a}&thread=${firstThread}&keep=yes`);
  await expect(
    page.getByRole("heading", { name: "Delivery schedule for next week" }),
  ).toBeFocused();
  await page.getByRole("button", { name: "Back to conversations" }).click();
  await chooseAccount(page, b);
  await expect(
    page.getByRole("button", { name: /Billing question 1 / }),
  ).toBeVisible();
  release();
  await expect(
    page.getByRole("heading", { name: "This folder is empty" }),
  ).toHaveCount(0);
  await openPreferences(page);
  await page
    .getByRole("combobox", { name: "Language", exact: true })
    .selectOption("pt-BR");
  await expect(page.locator("h1")).toHaveText("Mensagens");
  expect(new URL(page.url()).searchParams.get("inbox")).toBe(b);
  expect(new URL(page.url()).searchParams.get("keep")).toBe("yes");
});
