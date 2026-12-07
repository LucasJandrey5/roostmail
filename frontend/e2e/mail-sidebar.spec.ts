import { test, expect } from "@playwright/test";
import {
  a,
  b,
  c,
  now,
  firstThread,
  fixture,
  openMailNavigation,
  threadSummary,
  capture,
  openPreferences,
} from "./mail-fixture";

test("account address capsule opens immediately outside the rail and preserves navigation", async ({
  page,
}, info) => {
  const mobile = info.project.name === "mobile";
  const address = "billing-notifications@sample-business.example.test";
  const state = await fixture(page, { unreadCounts: { [a]: 3, [b]: 120 } });
  await page.route("**/api/v1/inboxes", (route) =>
    route.fulfill({
      json: {
        items: [a, b].map((id) => ({
          id,
          name: id === a ? "Customer support" : "Billing",
          address: id === a ? "support@example.test" : address,
          active: true,
          can_send: true,
          created_at: now,
          updated_at: now,
        })),
      },
    }),
  );
  await page.setViewportSize({ width: mobile ? 320 : 1440, height: 900 });
  if (mobile) {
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
  }
  await page.goto(`/?inbox=${a}`);
  await expect(
    page.getByRole("button", {
      name: /^Customer support /,
      includeHidden: true,
    }),
  ).toBeAttached();
  await openMailNavigation(page);
  const rail = page.getByRole("navigation", { name: /^(Accounts|Contas)$/ });
  const billing = rail.getByRole("button", { name: /^Billing / });
  const preview = page.locator("[data-account-address-preview]:popover-open");
  // A synchronous check prevents a new opening timer from passing unnoticed.
  expect(
    await billing.evaluate((button) => {
      button.dispatchEvent(
        new PointerEvent("pointerover", {
          bubbles: true,
          pointerType: "mouse",
        }),
      );
      return document.querySelector(
        "[data-account-address-preview]:popover-open",
      )?.textContent;
    }),
  ).toContain(address);
  await expect(billing).not.toHaveAttribute("title");
  await expect(billing.locator("[data-unread-count]")).toHaveText("99+");
  await billing.hover();
  await expect(preview).toBeVisible();
  const bounds = await preview.boundingBox();
  const railBounds = await rail.boundingBox();
  expect(bounds!.x + bounds!.width).toBeGreaterThan(
    railBounds!.x + railBounds!.width,
  );
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(
    (mobile ? 320 : 1440) - 7,
  );
  await preview.getByText(address, { exact: true }).hover();
  await expect(preview).toBeVisible();
  await capture(page, `account-capsule-${info.project.name}`);
  await page.keyboard.press("Escape");
  await expect(preview).toHaveCount(0);
  await openMailNavigation(page);
  await page.keyboard.press("Tab");
  const support = rail.getByRole("button", { name: /^Customer support / });
  await support.focus();
  await expect(preview).toContainText("support@example.test");
  await billing.hover();
  await expect(preview).toHaveCount(1);
  await expect(preview).toContainText(address);
  await page.keyboard.press("Escape");
  await page.emulateMedia({ reducedMotion: "reduce" });
  await openMailNavigation(page);
  await page.keyboard.press("Tab");
  await billing.focus();
  await expect(preview).toContainText(address);
  expect(
    await preview.evaluate(
      (element) => element.getAnimations({ subtree: true }).length,
    ),
  ).toBe(0);
  if (mobile) await billing.tap();
  else await billing.click();
  await expect(page).toHaveURL(new RegExp(`inbox=${b}`));
  await expect(preview).toHaveCount(0);
  expect(state.calls.filter((call) => call.startsWith("POST"))).toEqual([]);
});

test("account badges count personal messages and refresh after reading and polling", async ({
  page,
}, info) => {
  await page.clock.install();
  const counts = { [a]: 3, [b]: 120, [c]: 0 };
  const state = await fixture(page, { unreadCounts: counts });
  let releaseRead!: () => void;
  const holdRead = new Promise<void>((resolve) => {
    releaseRead = resolve;
  });
  await page.route("**/threads/*/read-state", async (route) => {
    await holdRead;
    counts[a] = 0;
    return route.fulfill({
      json: {
        thread: {
          ...threadSummary(),
          has_unread: false,
          unread_message_count: 0,
        },
        read_version: "2",
      },
    });
  });
  await page.goto(`/?view=mail&inbox=${a}&thread=${firstThread}`);
  await expect(
    page.getByRole("heading", {
      name: "Delivery schedule for next week",
      exact: true,
    }),
  ).toBeVisible();
  if (info.project.name === "mobile")
    await page
      .getByRole("button", { name: "Back to conversations", exact: true })
      .click();
  await openMailNavigation(page);
  const accounts = page.getByRole("navigation", {
    name: "Accounts",
    exact: true,
  });
  const support = accounts.getByRole("button", {
    name: /Customer support support/,
  });
  const billing = accounts.getByRole("button", { name: /Billing billing/ });
  await expect(support.locator("[data-unread-count]")).toHaveText("3");
  await expect(support).toHaveAccessibleName(/3 unread messages/);
  await expect(billing.locator("[data-unread-count]")).toHaveText("99+");
  await expect(billing).toHaveAccessibleName(/120 unread messages/);
  await page
    .getByRole("button", { name: "More accounts", exact: true })
    .click();
  const operations = accounts.getByRole("button", {
    name: /Operations operations/,
  });
  await expect(operations).toHaveAccessibleName(/0 unread messages/);
  await expect(operations.locator("[data-unread-count]")).toHaveCount(0);
  await capture(page, `sidebar-counts-${info.project.name}`);
  if (info.project.name === "mobile")
    await page
      .getByRole("dialog", { name: "Accounts and folders" })
      .getByRole("button", { name: "Close navigation", exact: true })
      .click();
  releaseRead();
  await expect.poll(() => counts[a]).toBe(0);
  await openMailNavigation(page);
  await expect(support).toHaveAccessibleName(/0 unread messages/);
  await expect(support.locator("[data-unread-count]")).toHaveCount(0);
  counts[b] = 4;
  await page.clock.runFor(15000);
  await expect(billing.locator("[data-unread-count]")).toHaveText("4");
  state.revoke();
  await page.clock.runFor(15000);
  await expect(accounts.locator("[data-unread-count]")).toHaveCount(0);
});

test("long mailbox identity fits without repeating the address in Portuguese dark navigation", async ({
  page,
}, info) => {
  const address = "sales@sample-business.example";
  await fixture(page, { unreadCounts: { [a]: 8, [b]: 1 } });
  await page.route(`**/inboxes/${a}`, (route) =>
    route.fulfill({
      json: {
        id: a,
        name: address,
        address,
        active: true,
        can_send: true,
        created_at: now,
        updated_at: now,
      },
    }),
  );
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      url: process.env.APP_URL ?? "http://localhost:3100",
    },
  ]);
  await page.setViewportSize(
    info.project.name === "mobile"
      ? { width: 320, height: 760 }
      : { width: 1440, height: 900 },
  );
  await page.goto(`/?view=mail&inbox=${a}`);
  await openPreferences(page);
  await page.getByRole("switch", { name: "Tema escuro", exact: true }).click();
  await page.keyboard.press("Escape");
  if (info.project.name === "mobile")
    await page.getByRole("button", { name: "Abrir contas e pastas" }).click();
  const folders = page.getByRole("complementary", {
    name: "Pastas",
    exact: true,
  });
  await expect(
    folders.getByRole("heading", { name: "sales", exact: true }),
  ).toBeVisible();
  const identity = folders.getByRole("button", {
    name: `Copiar endereço de email: ${address}`,
    exact: true,
  });
  const domain = identity.locator(':scope > span[aria-hidden="true"]').first();
  await expect(domain).toHaveText("@sample-business.example");
  await expect(identity).toHaveAttribute("title", new RegExp(address));
  await expect(page.locator('[data-unread-count="8"]')).toBeVisible();
  const bounds = await domain.evaluate((node) => ({
    width: node.clientWidth,
    scroll: node.scrollWidth,
    height: node.clientHeight,
    scrollHeight: node.scrollHeight,
    line: parseFloat(getComputedStyle(node).lineHeight),
  }));
  expect(bounds.scroll).toBeLessThanOrEqual(bounds.width);
  expect(bounds.height).toBeGreaterThanOrEqual(bounds.line);
  expect(bounds.scrollHeight).toBeLessThanOrEqual(bounds.height + 1);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await capture(page, `sidebar-address-${info.project.name}-pt-BR-dark`);
});

test("switching inboxes and folders preserves the rail and every known badge during slow loading", async ({
  page,
}) => {
  await fixture(page, { unreadCounts: { [a]: 3, [b]: 120 } });
  await page.goto(`/?view=mail&inbox=${a}`);
  await openMailNavigation(page);
  const accounts = page.getByRole("navigation", {
    name: "Accounts",
    exact: true,
  });
  await expect(accounts.locator("[data-unread-count]")).toHaveCount(2);
  await accounts.evaluate((node) => {
    const badge = node.querySelector('[data-unread-count="120"]');
    Object.assign(window, {
      __sidebarNode: node,
      __badgeNode: badge,
      __badgeFlickered: false,
    });
    new MutationObserver(() => {
      if (
        !node.isConnected ||
        node.querySelectorAll("[data-unread-count]").length !== 2
      )
        Object.assign(window, { __badgeFlickered: true });
    }).observe(node.parentElement!, { childList: true, subtree: true });
  });
  let release!: () => void;
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(`**/inboxes/${b}/mail-status`, async (route) => {
    await hold;
    await route.fallback();
  });
  await accounts.getByRole("button", { name: /Billing billing/ }).click();
  await expect(
    page.getByText("Loading this account…", { exact: true }),
  ).toBeVisible();
  await openMailNavigation(page);
  await expect(accounts.locator('[data-unread-count="3"]')).toHaveText("3");
  await expect(accounts.locator('[data-unread-count="120"]')).toHaveText("99+");
  release();
  await expect(
    page.getByRole("heading", { name: "Billing", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("navigation", { name: "Folders", exact: true })
    .getByRole("button", { name: "Sent", exact: true })
    .click();
  await openMailNavigation(page);
  await expect(accounts.locator("[data-unread-count]")).toHaveCount(2);
  await page.goBack();
  await openMailNavigation(page);
  await page.goBack();
  await openMailNavigation(page);
  await expect(
    accounts.getByRole("button", { name: /Customer support support/ }),
  ).toHaveAttribute("aria-current", "page");
  const continuity = await accounts.evaluate((node) => {
    const state = window as typeof window & {
      __sidebarNode: Element;
      __badgeNode: Element;
      __badgeFlickered: boolean;
    };
    return {
      sameRail: node === state.__sidebarNode,
      sameBadge:
        node.querySelector('[data-unread-count="120"]') === state.__badgeNode,
      flickered: state.__badgeFlickered,
    };
  });
  expect(continuity).toEqual({
    sameRail: true,
    sameBadge: true,
    flickered: false,
  });
});
