import { test, expect } from "@playwright/test";
import { fixture, a, cid, openMailNavigation, openPreferences, capture } from "./mail-fixture";

test("inbox settings navigation opens the list without carrying the selected inbox", async ({
  page,
}, info) => {
  await fixture(page);
  await page.goto(`/?inbox=${a}&source=retained`);
  await openMailNavigation(page);
  await page
    .getByRole("button", { name: "Inbox settings", exact: true })
    .click();
  await expect(page).toHaveURL(/\/settings\?source=retained$/);
  const listHeading = page.getByRole("heading", {
    name: "Your inboxes.",
    exact: true,
  });
  await expect(listHeading).toBeVisible();
  await capture(page, `inbox-settings-list-${info.project.name}`);

  await page
    .getByRole("button", { name: /Customer support support@example.test/ })
    .click();
  await expect(
    page.getByRole("heading", { name: "Customer support", exact: true }),
  ).toBeVisible();
  const sections = page.getByRole("navigation", {
    name: "Workspace sections",
    exact: true,
  });
  await sections.getByRole("button", { name: "Inboxes", exact: true }).click();
  await expect(page).toHaveURL(/\/settings\?source=retained$/);
  await expect(listHeading).toBeVisible();
  await page.goBack();
  await expect(
    page.getByRole("heading", { name: "Customer support", exact: true }),
  ).toBeVisible();
  await sections
    .getByRole("button", { name: "Your account", exact: true })
    .click();
  await sections.getByRole("button", { name: "Inboxes", exact: true }).click();
  await expect(page).toHaveURL(/\/settings\?source=retained$/);
  await expect(listHeading).toBeVisible();
});

test("home opens messages, settings has its own route, and the logo returns home", async ({
  page,
}, info) => {
  await fixture(page);
  await page.goto("/");
  await expect(page.locator(".topbar").getByRole("search")).toBeVisible();
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule/ }),
  ).toBeVisible();
  expect(new URL(page.url()).pathname).toBe("/");
  expect(new URL(page.url()).searchParams.get("inbox")).toBe(a);
  expect(new URL(page.url()).searchParams.has("view")).toBe(false);
  await openPreferences(page);
  const gear = page.getByRole("link", { name: "Open settings", exact: true });
  await expect(gear).toHaveAttribute("href", "/settings");
  await gear.click();
  await expect(page).toHaveURL(/\/settings$/);
  await expect(
    page.getByRole("heading", { name: "Your inboxes.", exact: true }),
  ).toBeVisible();
  await page.reload();
  await expect(
    page.getByRole("navigation", { name: "Workspace sections", exact: true }),
  ).toBeVisible();
  await capture(page, `settings-route-${info.project.name}`);
  await page.getByRole("link", { name: "RoostMail", exact: true }).click();
  await expect(page.locator(".topbar").getByRole("search")).toBeVisible();
  expect(new URL(page.url()).pathname).toBe("/");
  await page.goBack();
  await expect(page).toHaveURL(/\/settings$/);
  await page.goForward();
  await expect(page.locator(".topbar").getByRole("search")).toBeVisible();
  await openMailNavigation(page);
  await page.getByRole("link", { name: "RoostMail", exact: true }).click();
  await expect(page.locator(".topbar").getByRole("search")).toBeVisible();
  await capture(page, `home-route-${info.project.name}`);
});

test("legacy configuration links redirect and sections survive reload and Back", async ({
  page,
}) => {
  await fixture(page);
  await page.goto(`/?settings=resend&connection=${cid}&source=retained`);
  await expect(page).toHaveURL(
    new RegExp(`/settings/connections\\?connection=${cid}&source=retained$`),
  );
  const sections = page.getByRole("navigation", {
    name: "Workspace sections",
    exact: true,
  });
  await expect(
    sections.getByRole("button", { name: "Connections", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await page.reload();
  await expect(
    sections.getByRole("button", { name: "Connections", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await sections
    .getByRole("button", { name: "Your account", exact: true })
    .click();
  await expect(page).toHaveURL(/\/settings\/account\?source=retained$/);
  await expect(
    page.getByRole("heading", { name: "Your account.", exact: true }),
  ).toBeVisible();
  await page.goBack();
  await expect(
    sections.getByRole("button", { name: "Connections", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await page.goto(`/?inbox=${a}`);
  await expect(page.locator(".topbar").getByRole("search")).toBeVisible();
});

test("direct configuration routes keep authentication and member restrictions", async ({
  page,
}) => {
  const f = await fixture(page, { member: true });
  await page.goto("/settings/team");
  await expect(
    page.getByRole("heading", { name: "My inboxes.", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Team", exact: true }),
  ).toHaveCount(0);
  expect(f.calls.some((call) => call.includes("/admin/users"))).toBe(false);
  await page.route("**/auth/context", (route) =>
    route.fulfill({
      json: {
        initialized: true,
        user: null,
        csrf_token: "fixture-csrf",
        mfa: null,
      },
    }),
  );
  await page.goto("/settings/account");
  await expect(
    page.getByRole("heading", { name: "Welcome back.", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("navigation", { name: "Workspace sections", exact: true }),
  ).toHaveCount(0);
});

test("unknown settings routes show the existing not-found recovery", async ({
  page,
}) => {
  await fixture(page);
  await page.goto("/settings/unknown");
  await expect(
    page.getByRole("heading", { name: "Page not found.", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("link", { name: "Return to workspace", exact: true })
    .click();
  await expect(page.locator(".topbar").getByRole("search")).toBeVisible();
});
