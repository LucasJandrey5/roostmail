import { DraftServer } from "./draft-fixture";
import { test, expect } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import {
  fixture,
  a,
  openMailNavigation,
  openPreferences,
  chooseFolder,
} from "./mail-fixture";

test("preferences opens on hover or tap and keeps changes with the reader mounted", async ({
  page,
}, info) => {
  const f = await fixture(page);
  await page.goto(`/?inbox=${a}`);
  const trigger = page.getByRole("button", {
    name: "Preferences",
    exact: true,
  });
  const panel = page.getByRole("region", { name: "Preferences", exact: true });
  await expect(panel).not.toBeVisible();
  await expect(
    page.getByRole("switch", { name: "Dark theme", exact: true }),
  ).not.toBeVisible();
  if (info.project.name === "desktop") await trigger.hover();
  else await trigger.click();
  await expect(panel).toBeInViewport();
  expect(
    (await panel
      .getByRole("combobox", { name: "Language", exact: true })
      .boundingBox())!.width,
  ).toBeGreaterThan(180);
  await panel.getByRole("switch", { name: "Dark theme", exact: true }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await expect(
    panel.getByRole("switch", { name: "Dark theme", exact: true }),
  ).toBeChecked();
  await panel
    .getByRole("button", { name: "Side by side", exact: true })
    .click();
  await expect(page.locator("[data-body]")).toBeVisible();
  const calls = f.calls.filter((c) => c.endsWith("/message-headers")).length;
  await panel.getByRole("button", { name: "Rows", exact: true }).click();
  await panel
    .getByRole("button", { name: "Side by side", exact: true })
    .click();
  expect(f.calls.filter((c) => c.endsWith("/message-headers")).length).toBe(
    calls,
  );
  expect(
    await page.evaluate(() => localStorage.getItem("roostmail-mail-layout")),
  ).toBe("split");
  await panel
    .getByRole("combobox", { name: "Language", exact: true })
    .selectOption("pt-BR");
  await expect(page.locator("html")).toHaveAttribute("lang", "pt-BR");
  await openPreferences(page);
  await page
    .getByRole("region", { name: "Preferências", exact: true })
    .getByRole("link", { name: "Abrir configurações", exact: true })
    .click();
  await expect(page).toHaveURL(/\/settings(?:\?|$)/);
});

test("theme slider supports keyboard, persistence, system updates and reduced motion", async ({
  page,
}) => {
  await fixture(page);
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto(`/?inbox=${a}`);
  await openPreferences(page);
  const control = page.getByRole("switch", { name: "Dark theme", exact: true });
  await expect(control).not.toBeChecked();
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(control).toBeChecked();
  await control.press("Space");
  await expect(control).not.toBeChecked();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  await control.press("Enter");
  await expect(control).toBeChecked();
  expect(
    await page.evaluate(() => localStorage.getItem("roostmail-theme")),
  ).toBe("dark");
  await page.reload();
  await openPreferences(page);
  await expect(control).toBeChecked();
  await page.emulateMedia({ colorScheme: "light", reducedMotion: "reduce" });
  await expect(control).toBeChecked();
  await control.press("Space");
  await expect(control).not.toBeChecked();
  expect(
    await control
      .locator("span")
      .evaluate((el) => getComputedStyle(el).transitionDuration),
  ).toBe("0s");
});

test("theme slider still works when browser storage is blocked", async ({
  page,
}) => {
  await fixture(page);
  await page.addInitScript(() => {
    Storage.prototype.setItem = () => {
      throw new Error("Storage blocked");
    };
  });
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto(`/?inbox=${a}`);
  await openPreferences(page);
  const control = page.getByRole("switch", { name: "Dark theme", exact: true });
  await control.click();
  await expect(control).toBeChecked();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await control.click();
  await expect(control).not.toBeChecked();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
});

test("keyboard dismissal and desktop pointer dismissal preserve access", async ({
  page,
}, info) => {
  await fixture(page);
  await page.goto(`/?inbox=${a}`);
  const trigger = page.getByRole("button", {
    name: "Preferences",
    exact: true,
  });
  const panel = page.getByRole("region", { name: "Preferences", exact: true });
  if (info.project.name === "desktop") {
    await trigger.hover();
    await expect(panel).toBeVisible();
    await page.mouse.move(0, 0);
    await expect(panel).not.toBeVisible();
  }
  await trigger.focus();
  await trigger.press("ArrowDown");
  await expect(
    panel.getByRole("combobox", { name: "Language", exact: true }),
  ).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(panel).not.toBeVisible();
  await expect(trigger).toBeFocused();
  await trigger.press("Enter");
  await expect(panel).toBeVisible();
});

test("compose sits below the address and the redundant folder heading is hidden", async ({
  page,
}, info) => {
  await fixture(page, { send: true });
  await new DraftServer().attach(page);
  const mobile = info.project.name === "mobile";
  if (mobile) await page.setViewportSize({ width: 320, height: 760 });
  await page.goto(`/?inbox=${a}`);
  const heading = page.locator("[data-list-heading]");
  await expect(heading).toHaveClass("sr-only");
  const toolbarAction = page.getByRole("button", {
    name: mobile ? "Open accounts and folders" : "Refresh",
    exact: true,
  });
  expect((await toolbarAction.boundingBox())!.y).toBeLessThan(100);
  await openMailNavigation(page);
  const sidebar = page.getByRole("complementary", {
    name: "Folders",
    exact: true,
  });
  const compose = sidebar.getByRole("button", { name: "Compose", exact: true });
  await expect(compose).toBeVisible();
  const address = sidebar.getByRole("button", { name: /Copy email address/ });
  expect((await compose.boundingBox())!.y).toBeGreaterThan(
    (await address.boundingBox())!.y,
  );
  await compose.click();
  await expect(page.getByLabel("To", { exact: true })).toBeFocused();
  await expect(
    page.getByRole("dialog", { name: "Accounts and folders", exact: true }),
  ).not.toBeVisible();
  if (!mobile) {
    await chooseFolder(page, "Sent");
    await chooseFolder(page, "Inbox");
    await expect(page.getByLabel("To", { exact: true })).toBeEditable();
  }
});

test("menu and sidebar fit Portuguese dark mode at narrow widths", async ({
  page,
}, info) => {
  await fixture(page, { send: true });
  const mobile = info.project.name === "mobile";
  await page.setViewportSize(
    mobile ? { width: 320, height: 760 } : { width: 1440, height: 900 },
  );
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
  await page.goto(`/?inbox=${a}`);
  await openPreferences(page);
  await expect(
    page.getByRole("region", { name: "Preferências", exact: true }),
  ).toBeInViewport();
  await expect(
    page.getByRole("button", { name: "Lado a lado", exact: true }),
  ).toBeInViewport();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await mkdir("/tmp/roostmail-preferences", { recursive: true });
  await page.screenshot({
    path: `/tmp/roostmail-preferences/${info.project.name}-menu.png`,
  });
  await page.keyboard.press("Escape");
  if (mobile)
    await page
      .getByRole("button", { name: "Abrir contas e pastas", exact: true })
      .click();
  await expect(
    page.getByRole("button", { name: "Escrever", exact: true }),
  ).toBeVisible();
  await page.screenshot({
    path: `/tmp/roostmail-preferences/${info.project.name}-sidebar.png`,
  });
});
