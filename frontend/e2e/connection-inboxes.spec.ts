import { expect, test, type Page } from "@playwright/test";
import { fixture, capture, now, cid, a, b } from "./mail-fixture";

async function setup(page: Page, unavailable = false, member = false) {
  await fixture(page, { empty: true, member });
  const writes: Record<string, unknown>[] = [];
  let fail = true;
  await page.route("**/api/v1/admin/connections**", (route) => {
    if (new URL(route.request().url()).pathname.endsWith("/hostinger"))
      return route.fulfill({
        json: { issues: [], mailboxes: [], poll_interval_seconds: 60 },
      });
    return route.fulfill({
      json: {
        configured: true,
        items: [
          {
            id: cid,
            name: "Primary Hostinger",
            provider: "hostinger",
            status: unavailable ? "disconnected" : "connected",
            generation: 1,
            fingerprint: "fixture",
            error_code: "",
            created_at: now,
          },
          {
            id: b,
            name: "Primary Resend",
            provider: "resend",
            status: "connected",
            generation: 1,
            fingerprint: "fixture2",
            error_code: "",
            created_at: now,
          },
        ],
      },
    });
  });
  await page.route("**/api/v1/admin/inboxes", (route) => {
    const data = route.request().postDataJSON();
    writes.push(data);
    if (fail)
      return route.fulfill({
        status: 409,
        json: {
          code: "address_in_use",
          message: "Duplicate address",
          field_errors: {
            address: { code: "address_in_use", message: "Duplicate address" },
          },
        },
      });
    return route.fulfill({
      status: 201,
      json: {
        id: a,
        ...data,
        active: true,
        can_send: true,
        created_at: now,
        updated_at: now,
      },
    });
  });
  return {
    writes,
    succeed: () => {
      fail = false;
    },
  };
}

test("Resend creation preserves input on failure and uses the selected connection", async ({
  page,
}) => {
  const data = await setup(page);
  await page.goto("/settings");
  await expect(
    page.getByRole("heading", { name: "Connections", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Create inbox", exact: true }),
  ).toHaveCount(0);
  await page.getByRole("link", { name: "Primary Resend", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`connection=${b}`));
  const trigger = page.getByRole("button", {
    name: "Create inbox",
    exact: true,
  });
  await trigger.click();
  const form = page.getByRole("form", { name: "Create inbox" });
  await expect(form.getByLabel("Inbox name")).toBeFocused();
  await form.getByLabel("Inbox name").fill("Sales");
  await form.getByLabel("Email address").fill("sales@example.test");
  await capture(page, `connection-create-light-${test.info().project.name}`);
  await form.getByRole("button", { name: "Create inbox", exact: true }).click();
  await expect(form.getByRole("alert").first()).toBeVisible();
  await expect(form.getByLabel("Inbox name")).toHaveValue("Sales");
  data.succeed();
  await form.getByRole("button", { name: "Create inbox", exact: true }).click();
  await expect(
    page.getByRole("link", { name: "Open inbox", exact: true }),
  ).toHaveAttribute("href", `/settings?inbox=${a}`);
  await expect(trigger).toBeFocused();
  expect(data.writes.at(-1)).toEqual({
    name: "Sales",
    address: "sales@example.test",
    connection_id: b,
  });
  await page
    .getByRole("link", { name: "Back to inboxes", exact: true })
    .click();
});

test("Hostinger guides external creation even when disconnected; Resend cancel never writes", async ({
  page,
}) => {
  const data = await setup(page, true);
  await page.goto(`/settings?connection=${cid}`);
  await expect(
    page.getByRole("button", { name: "Create inbox", exact: true }),
  ).toHaveCount(0);
  const guide = page.getByRole("region", {
    name: "Add mailboxes in Hostinger",
  });
  await expect(guide.getByRole("listitem")).toHaveCount(3);
  await expect(guide).toContainText("every five minutes");
  await expect(guide).toContainText("All mailboxes");
  await expect(guide.getByRole("link")).toHaveAttribute(
    "href",
    "https://hpanel.hostinger.com/emails",
  );
  await page
    .getByRole("link", { name: "Back to inboxes", exact: true })
    .click();
  await page.getByRole("link", { name: "Primary Resend", exact: true }).click();
  const trigger = page.getByRole("button", {
    name: "Create inbox",
    exact: true,
  });
  await trigger.click();
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(trigger).toBeFocused();
  await expect(page.getByRole("form", { name: "Create inbox" })).toHaveCount(0);
  expect(data.writes).toHaveLength(0);
});

test("members cannot open connection creation", async ({ page }) => {
  const data = await setup(page, false, true);
  await page.goto(`/settings?connection=${cid}`);
  await expect(
    page.getByRole("heading", { name: "My inboxes." }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Create inbox", exact: true }),
  ).toHaveCount(0);
  expect(data.writes).toHaveLength(0);
});

test("Portuguese Hostinger guide and Resend creation fit narrow dark screens", async ({
  page,
}) => {
  await setup(page);
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      url: process.env.APP_URL ?? "http://127.0.0.1:3138",
    },
  ]);
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-theme", "dark"),
  );
  await page.setViewportSize({
    width: test.info().project.name === "mobile" ? 320 : 1440,
    height: 900,
  });
  await page.goto(`/settings?connection=${cid}`);
  const guide = page.getByRole("region", {
    name: "Adicione caixas na Hostinger",
  });
  await expect(guide.getByRole("listitem")).toHaveCount(3);
  await expect(
    page.getByRole("button", { name: "Criar caixa de entrada", exact: true }),
  ).toHaveCount(0);
  await expect(guide.getByRole("link")).toHaveAttribute("target", "_blank");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await capture(page, `hostinger-guide-${test.info().project.name}`);
  await page.getByRole("tab", { name: "Credenciais", exact: true }).click();
  await expect(guide).toBeHidden();
  await page.goto(`/settings?connection=${b}`);
  await page
    .getByRole("button", { name: "Criar caixa de entrada", exact: true })
    .click();
  await expect(page.getByRole("form")).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await capture(page, `connection-create-${test.info().project.name}`);
});
