import { test, expect } from "@playwright/test";
import {
  a,
  b,
  firstThread,
  chooseFolder,
  threadSummary,
  now,
  fixture,
  capture,
  chooseAccount,
  openMailNavigation,
  openPreferences,
} from "./mail-fixture";

test("reference layout keeps compact navigation and swaps list for full-width reading", async ({
  page,
}, info) => {
  await fixture(page);
  const mobile = info.project.name === "mobile";
  await page.setViewportSize(
    mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 },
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
    await page.goto(`/?view=mail&inbox=${a}`);
    for (const theme of ["light", "dark"]) {
      await openPreferences(page);
      await page
        .getByRole("switch", {
          name: locale === "en" ? "Dark theme" : "Tema escuro",
          exact: true,
        })
        .setChecked(theme === "dark");
      await page.keyboard.press("Escape");
      const row = page.locator("button[data-thread]").filter({
        hasText: "Delivery schedule for next week",
      });
      await expect(row).toBeVisible();
      if (locale === "en" && theme === "light") {
        await expect(row).toHaveAccessibleName(/Unread/);
        await expect(row).toHaveAccessibleName(/attachments/i);
      }
      expect(
        await page.evaluate(
          () => document.documentElement.scrollHeight <= innerHeight,
        ),
      ).toBeTruthy();
      const topbar = page.locator(".topbar");
      const search = topbar.getByRole("search");
      await expect(search).toBeVisible();
      await expect(topbar.locator("summary")).toHaveCount(0);
      const searchBox = (await search.boundingBox())!;
      const settings = topbar.getByRole("button", {
        name: locale === "en" ? "Preferences" : "Preferências",
        exact: true,
      });
      const settingsBox = (await settings.boundingBox())!;
      expect(searchBox.x + searchBox.width).toBeLessThanOrEqual(settingsBox.x);
      await expect(settings).toHaveText("");
      await expect(topbar.locator(".roostmail-brand")).toHaveCount(0);
      if (!mobile) {
        const brand = (await page
          .getByRole("link", { name: "RoostMail", exact: true })
          .first()
          .boundingBox())!;
        const accounts = (await page
          .getByRole("navigation", {
            name: locale === "en" ? "Accounts" : "Contas",
            exact: true,
          })
          .boundingBox())!;
        expect(brand.x + brand.width).toBeLessThanOrEqual(searchBox.x);
        expect(brand.y + brand.height).toBeLessThanOrEqual(accounts.y);
      }
      const rowBox = (await row.locator("..").boundingBox())!;
      expect(rowBox.height).toBeLessThanOrEqual(mobile ? 100 : 48);
      expect(rowBox.width).toBeGreaterThan(mobile ? 350 : 1100);
      await expect(page.locator(".topbar")).toHaveCSS(
        "height",
        mobile ? "58px" : "64px",
      );
      await capture(page, `identity-${info.project.name}-${locale}-${theme}`);
      if (locale === "en") {
        await row.click();
        await expect(row).not.toBeVisible();
        await expect(
          page.getByRole("heading", {
            name: "Delivery schedule for next week",
          }),
        ).toBeFocused();
        await expect(page.locator("[data-body]")).toBeVisible();
        const body = (await page.locator("[data-body]").boundingBox())!;
        const content = await page
          .getByRole("region", { name: "Message reader", exact: true })
          .locator(":scope > div")
          .last()
          .evaluate((node) => {
            const style = getComputedStyle(node);
            const left = parseFloat(style.paddingLeft);
            return {
              x: node.getBoundingClientRect().x + left,
              width: node.clientWidth - left - parseFloat(style.paddingRight),
            };
          });
        expect(body.x).toBeCloseTo(content.x, 0);
        expect(body.width).toBeCloseTo(content.width, 0);
        await capture(page, `identity-reader-${info.project.name}-${theme}`);
        await page
          .getByRole("button", { name: "Back to conversations" })
          .click();
        await expect(row).toBeFocused();
      }
    }
  }
  for (const width of [320, 760, 1024, 1600]) {
    await page.setViewportSize({ width, height: 900 });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBeTruthy();
  }
  expect(errors).toEqual([]);
});

test("mobile navigation contains focus, closes with Escape and restores its trigger", async ({
  page,
}, info) => {
  test.skip(info.project.name !== "mobile", "Mobile drawer interaction");
  await fixture(page);
  await page.goto(`/?view=mail&inbox=${a}`);
  await openMailNavigation(page);
  const dialog = page.getByRole("dialog", { name: "Accounts and folders" });
  const close = dialog.getByRole("button", { name: "Close navigation" });
  await expect(close).toBeFocused();
  await expect(
    dialog.getByRole("link", { name: "RoostMail", exact: true }),
  ).toBeVisible();
  await page.keyboard.press("Shift+Tab");
  expect(
    await dialog.evaluate((node) => node.contains(document.activeElement)),
  ).toBeTruthy();
  await page.keyboard.press("Tab");
  await expect(close).toBeFocused();
  await expect(page.locator(".topbar")).toHaveAttribute("inert");
  await capture(page, "identity-navigation-mobile");
  await page.keyboard.press("Escape");
  await expect(dialog).not.toBeVisible();
  await expect(
    page.getByRole("button", { name: "Open accounts and folders" }),
  ).toBeFocused();
  await expect(page.locator(".topbar")).not.toHaveAttribute("inert");
  await chooseAccount(page, b);
  await expect(
    page.getByRole("button", { name: /Billing question 1 / }),
  ).toBeVisible();
  await expect(dialog).not.toBeVisible();
});

test("account failures expose recovery while navigation is closed", async ({
  page,
}) => {
  await fixture(page);
  let failInitial = true;
  let failMore = true;
  await page.route(/\/api\/v1\/inboxes(?:\?.*)?$/, async (route) => {
    const more = new URL(route.request().url()).searchParams.has("cursor");
    if (more ? failMore : failInitial) {
      await route.fulfill({
        status: 503,
        contentType: "application/json",
        body: JSON.stringify({
          code: "internal_error",
          message: "Unavailable",
        }),
      });
    } else {
      await route.fallback();
    }
  });
  await page.goto("/?view=mail");
  const retry = page.getByRole("button", { name: "Try again", exact: true });
  await expect(retry).toBeVisible();
  failInitial = false;
  await retry.click();
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule for next week/ }),
  ).toBeVisible();
  await openMailNavigation(page);
  await page.getByRole("button", { name: "More accounts" }).click();
  await expect(page.getByRole("dialog")).not.toBeVisible();
  await expect(retry).toBeVisible();
  failMore = false;
  await retry.click();
  await expect(retry).not.toBeVisible();
  await openMailNavigation(page);
  await expect(page.getByRole("button", { name: /Operations/ })).toBeVisible();
});

test("topbar settings icon opens configuration and browser back returns to mail", async ({
  page,
}) => {
  await fixture(page);
  await page.goto(`/?view=mail&inbox=${a}`);
  await expect(page.locator(".topbar").getByRole("search")).toBeVisible();
  await openPreferences(page);
  await page.getByRole("link", { name: "Open settings", exact: true }).click();
  await expect(page).toHaveURL(/\/settings(?:\?|$)/);
  await expect(
    page.getByRole("navigation", { name: "Workspace sections", exact: true }),
  ).toBeVisible();
  await expect(page.locator(".topbar").getByRole("search")).toHaveCount(0);
  await page.goBack();
  await expect(page.locator(".topbar").getByRole("search")).toBeVisible();
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule/ }),
  ).toBeVisible();
});

test("layout changes preserve the reader, selection and browser preference", async ({
  page,
}) => {
  const f = await fixture(page);
  await page.goto(`/?inbox=${a}&source=retained`);
  const first = page.locator(`[data-thread="${firstThread}"]`);
  await expect(first).toBeVisible();
  await expect(page.locator("[data-body]")).toHaveCount(0);
  expect(new URL(page.url()).searchParams.get("thread")).toBeNull();
  await openPreferences(page);
  await page.getByRole("button", { name: "Side by side", exact: true }).click();
  await expect(first).toHaveAttribute("aria-current", "true");
  await expect(page).toHaveURL(new RegExp(`thread=${firstThread}`));
  await expect(page.locator("[data-body]")).toBeVisible();
  const messageCalls = f.calls.filter((call) =>
    call.endsWith("/message-headers"),
  ).length;
  await page.getByRole("button", { name: "Rows", exact: true }).click();
  await openPreferences(page);
  await page.getByRole("button", { name: "Side by side", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Side by side", exact: true }),
  ).toHaveAttribute("aria-pressed", "true");
  await expect(first).toHaveAttribute("aria-current", "true");
  expect(
    f.calls.filter((call) => call.endsWith("/message-headers")).length,
  ).toBe(messageCalls);
  await page.reload();
  await openPreferences(page);
  await expect(
    page.getByRole("button", { name: "Side by side", exact: true }),
  ).toHaveAttribute("aria-pressed", "true");
  await expect(first).toHaveAttribute("aria-current", "true");
  await page.keyboard.press("Escape");
  const second = page.getByRole("button", { name: /Customer question 2 / });
  await second.click();
  await expect(second).toHaveAttribute("aria-current", "true");
  await page.goBack();
  await expect(first).toHaveAttribute("aria-current", "true");
  await page.goForward();
  await expect(second).toHaveAttribute("aria-current", "true");
  await chooseFolder(page, "Archive");
  await expect(first).toHaveAttribute("aria-current", "true");
  await expect(page).toHaveURL(/source=retained/);
  await chooseFolder(page, "Trash");
  await expect(
    page.getByRole("heading", { name: "This folder is empty" }),
  ).toBeVisible();
  await expect(page.locator("[data-body]")).toHaveCount(0);
});

test("layout controls still work when browser storage is unavailable", async ({
  page,
}) => {
  await page.addInitScript(() => {
    Storage.prototype.getItem = () => {
      throw new Error("Storage unavailable");
    };
    Storage.prototype.setItem = () => {
      throw new Error("Storage unavailable");
    };
  });
  await fixture(page);
  await page.goto(`/?inbox=${a}`);
  const toggle = page.getByRole("button", {
    name: "Side by side",
    exact: true,
  });
  await expect(page.locator(`[data-thread="${firstThread}"]`)).toBeVisible();
  await openPreferences(page);
  await toggle.focus();
  await expect(toggle).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(toggle).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("[data-body]")).toBeVisible();
  await page.getByRole("button", { name: "Rows", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Rows", exact: true }),
  ).toHaveAttribute("aria-pressed", "true");
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Back to conversations" }).click();
  await expect(page.locator("[data-body]")).toHaveCount(0);
  await expect(page.locator(`[data-thread="${firstThread}"]`)).toBeFocused();
});

test("split layout adapts to both locales and themes without closing the reader", async ({
  page,
}, info) => {
  test.setTimeout(60_000);
  await fixture(page);
  const mobile = info.project.name === "mobile";
  await page.setViewportSize(
    mobile ? { width: 320, height: 844 } : { width: 1440, height: 900 },
  );
  for (const locale of ["en", "pt-BR"]) {
    await page.context().addCookies([
      {
        name: "roostmail-locale",
        value: locale,
        url: process.env.APP_URL ?? "http://localhost:3100",
      },
    ]);
    await page.goto(`/?inbox=${a}`);
    const split = page.getByRole("button", {
      name: locale === "en" ? "Side by side" : "Lado a lado",
      exact: true,
    });
    await openPreferences(page);
    await split.click();
    for (const theme of ["light", "dark"]) {
      await openPreferences(page);
      await page
        .getByRole("switch", {
          name: locale === "en" ? "Dark theme" : "Tema escuro",
          exact: true,
        })
        .setChecked(theme === "dark");
      await page.keyboard.press("Escape");
      await expect(page.locator("[data-body]")).toBeVisible();
      const list = page.getByRole("region", {
        name: locale === "en" ? "Conversations" : "Conversas",
        exact: true,
      });
      const reader = page.getByRole("region", {
        name: locale === "en" ? "Message reader" : "Leitura da mensagem",
        exact: true,
      });
      const listBox = (await list.boundingBox())!;
      const readerBox = (await reader.boundingBox())!;
      if (mobile)
        expect(listBox.y + listBox.height).toBeLessThanOrEqual(readerBox.y + 1);
      else
        expect(listBox.x + listBox.width).toBeLessThanOrEqual(readerBox.x + 1);
      await capture(page, `split-${info.project.name}-${locale}-${theme}`);
      expect(
        await page.evaluate(() => ({
          width: document.documentElement.scrollWidth,
          height: document.documentElement.scrollHeight,
          viewport: [innerWidth, innerHeight],
        })),
      ).toEqual({
        width: mobile ? 320 : 1440,
        height: mobile ? 844 : 900,
        viewport: mobile ? [320, 844] : [1440, 900],
      });
    }
  }
});

test("split layout automatically opens the first search match and clears an empty result", async ({
  page,
}) => {
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-mail-layout", "split"),
  );
  await fixture(page);
  const match = "50000000-0000-4000-8000-000000000003";
  const anchor = "60000000-0000-4000-8000-000000000001";
  const bodies: URL[] = [];
  page.on("request", (request) => {
    if (request.url().includes("/message-headers?"))
      bodies.push(new URL(request.url()));
  });
  await page.route("**/mail-search?*", (route) =>
    route.fulfill({
      json: {
        items:
          new URL(route.request().url()).searchParams.get("q") === "missing"
            ? []
            : [
                {
                  thread: threadSummary(a, match),
                  message_id: anchor,
                  subject: "Search match",
                  sender: "Alex Morgan",
                  occurred_at: now,
                  excerpt: "Matched preview",
                  match: "exact",
                },
              ],
        history_state: "complete",
        pending_messages: 0,
        failed_messages: 0,
        backend: "postgresql",
      },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  await expect(page.locator("[data-body]")).toBeVisible();
  const search = page.getByRole("searchbox", {
    name: "Search this inbox",
    exact: true,
  });
  await search.fill("delivery");
  await search.press("Enter");
  await expect(
    page.locator("[data-thread]").filter({ hasText: "Search match" }),
  ).toHaveAttribute("aria-current", "true");
  await expect(page).toHaveURL(new RegExp(`thread=${match}`));
  await expect
    .poll(() =>
      bodies.some(
        (url) =>
          url.pathname.includes(match) &&
          url.searchParams.get("anchor_message_id") === anchor,
      ),
    )
    .toBe(true);
  await expect(page.locator("[data-body]")).toBeVisible();
  await search.fill("missing");
  await search.press("Enter");
  await expect(page.locator("[data-thread]")).toHaveCount(0);
  await expect(page.locator("[data-body]")).toHaveCount(0);
});
