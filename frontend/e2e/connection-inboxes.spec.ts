import { expect, test, type Page } from "@playwright/test";
import { fixture, capture, now, cid, a, b } from "./mail-fixture";

async function setup(page: Page, unavailable = false, member = false) {
  await fixture(page, { empty: true, member });
  const writes: Record<string, unknown>[] = [];
  let fail = true;
  let requested = false;
  let finished = false;
  let emptyResult = false;
  let reject = false;
  const checks: string[] = [];
  await page.route("**/api/v1/admin/connections**", (route) => {
    if (new URL(route.request().url()).pathname.endsWith("/check")) {
      checks.push(route.request().method());
      if (reject) {
        reject = false;
        return route.fulfill({
          status: 503,
          json: { code: "provider_unavailable", message: "Unavailable" },
        });
      }
      requested = true;
      finished = false;
      return route.fulfill({ status: 204 });
    }
    if (new URL(route.request().url()).pathname.endsWith("/hostinger"))
      return route.fulfill({
        json: {
          issues: [],
          discovery_state: requested && !finished ? "pending" : "complete",
          discovery_error: "",
          discovered_at: now,
          mailboxes:
            finished && !emptyResult
              ? [
                  {
                    source_id: a,
                    inbox_id: a,
                    address: "new@example.test",
                    available: true,
                    history: "pending",
                    receiving: "pending",
                    sending: "pending",
                  },
                ]
              : [],
          poll_interval_seconds: 60,
        },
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
    checks,
    finishDiscovery: (empty = false) => {
      finished = true;
      emptyResult = empty;
    },
    rejectNext: () => {
      reject = true;
    },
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
  await page.getByRole("link", { name: "Add mailbox", exact: true }).click();
  await expect(page).toHaveURL(
    new RegExp(`/settings/hostinger/add-mailbox\\?connection=${cid}`),
  );
  const guide = page.getByRole("region", {
    name: "Create a mailbox in Hostinger",
  });
  await expect(guide.getByRole("listitem")).toHaveCount(3);
  await expect(
    page.getByRole("button", { name: "Verify and discover mailboxes" }),
  ).toBeDisabled();
  await expect(guide).toContainText("All mailboxes");
  await expect(guide.getByRole("link")).toHaveAttribute(
    "href",
    "https://hpanel.hostinger.com/emails",
  );
  await page
    .getByRole("link", { name: "Back to connection", exact: true })
    .click();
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
  await page.goto(`/settings/hostinger/add-mailbox?connection=${cid}`);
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
  await page
    .getByRole("link", { name: "Adicionar caixa", exact: true })
    .click();
  const guide = page.getByRole("region", {
    name: "Criar uma caixa na Hostinger",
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
  await page
    .getByRole("link", { name: "Voltar para conexão", exact: true })
    .click();
  await expect(
    page.getByRole("tab", { name: "Credenciais", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Criar uma caixa na Hostinger" }),
  ).toHaveCount(0);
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

test("manual discovery waits for the worker, blocks duplicates and opens the found mailbox", async ({
  page,
}) => {
  const data = await setup(page);
  await page.goto(
    `/settings/hostinger/add-mailbox?connection=${cid}&retained=yes`,
  );
  await expect(
    page.getByRole("heading", { name: "Add mailboxes in Hostinger" }),
  ).toBeFocused();
  const button = page.getByRole("button", {
    name: "Verify and discover mailboxes",
  });
  await button.click();
  await expect(
    page.getByRole("button", { name: "Finding mailboxes…" }),
  ).toBeDisabled();
  expect(data.checks).toEqual(["POST"]);
  data.finishDiscovery();
  await expect(
    page.getByRole("status").filter({ hasText: "1 accessible mailbox found." }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "new@example.test" }),
  ).toHaveAttribute(
    "href",
    `/settings?connection=${cid}&retained=yes&inbox=${a}`,
  );
  await page.reload();
  await expect(button).toBeEnabled();
});

test("manual discovery reports failures and an empty completed search with retry", async ({
  page,
}) => {
  const data = await setup(page);
  await page.goto(`/settings/hostinger/add-mailbox?connection=${cid}`);
  data.rejectNext();
  await page
    .getByRole("button", { name: "Verify and discover mailboxes" })
    .click();
  await expect(page.getByRole("alert").first()).toBeVisible();
  await page
    .getByRole("button", { name: "Verify and discover mailboxes" })
    .click();
  data.finishDiscovery(true);
  await expect(
    page
      .getByRole("status")
      .filter({ hasText: "No accessible mailboxes found" }),
  ).toBeVisible();
  expect(data.checks).toEqual(["POST", "POST"]);
});

test("missing or other-provider connections never offer Hostinger discovery", async ({
  page,
}) => {
  await setup(page);
  for (const selected of ["", b]) {
    await page.goto(`/settings/hostinger/add-mailbox?connection=${selected}`);
    await expect(
      page.getByRole("button", { name: "Verify and discover mailboxes" }),
    ).toHaveCount(0);
    await expect(
      page.getByRole("link", { name: "Back to connection" }),
    ).toBeVisible();
  }
});
