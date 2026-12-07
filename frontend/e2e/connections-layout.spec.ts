import { expect, test, type Page } from "@playwright/test";
import { fixture, capture, now, cid, a, b } from "./mail-fixture";

async function connectionLayout(page: Page) {
  await fixture(page, { empty: true });
  let scans = 398;
  let reads = 0;
  const readConnections: string[] = [];
  const writes: string[] = [];
  await page.route("**/api/v1/admin/connections**", (route) => {
    const request = route.request();
    if (request.method() !== "GET") {
      writes.push(request.method());
      return route.fulfill({ status: 204 });
    }
    if (new URL(request.url()).pathname.endsWith("/hostinger")) {
      reads++;
      readConnections.push(new URL(request.url()).pathname.split("/").at(-2)!);
      return route.fulfill({
        json: {
          discovered_at: now,
          issues: [],
          poll_interval_seconds: 60,
          mailboxes: [
            {
              source_id: a,
              inbox_id: a,
              address: "contato@sample-business.example.test",
              history: "failed",
              receiving: "delayed",
              sending: "pending",
              available: true,
              receiving_mode: "polling",
              callback_error: "hostinger_https_required",
              last_reconciled_at: now,
              processed: scans,
              total: 611,
            },
          ],
        },
      });
    }
    return route.fulfill({
      json: {
        configured: true,
        items: [
          {
            id: cid,
            provider: "hostinger",
            name: "Primary Hostinger",
            fingerprint: "primary123",
            generation: 1,
            status: "connected",
            last_checked_at: now,
            error_code: "",
            created_at: now,
          },
          {
            id: b,
            provider: "hostinger",
            name: "Second Hostinger",
            fingerprint: "second123",
            generation: 1,
            status: "connected",
            last_checked_at: now,
            error_code: "",
            created_at: now,
          },
        ],
      },
    });
  });
  return {
    writes,
    readConnections,
    reads: () => reads,
    advance: () => {
      scans = 399;
    },
  };
}

test("connection tabs isolate credentials and diagnostics and retain polling and keyboard focus", async ({
  page,
}) => {
  const data = await connectionLayout(page);
  await page.goto("/settings/connections");
  await expect(
    page.getByRole("link", { name: "Primary Hostinger", exact: true }),
  ).toBeVisible();
  await expect(page.getByRole("tab")).toHaveCount(0);
  expect(data.reads()).toBe(0);
  await capture(page, `connections-selector-${test.info().project.name}`);
  await page
    .getByRole("link", { name: "Primary Hostinger", exact: true })
    .click();
  const first = page.getByRole("article", {
    name: "Primary Hostinger",
    exact: true,
  });
  const second = page.getByRole("article", {
    name: "Second Hostinger",
    exact: true,
  });
  const mailboxes = first.getByRole("tab", { name: "Mailboxes", exact: true });
  const credentials = first.getByRole("tab", {
    name: "Credentials",
    exact: true,
  });
  const diagnostics = first.getByRole("tab", {
    name: "Diagnostics",
    exact: true,
  });
  await expect(first.getByText("Failed", { exact: true })).toBeVisible();
  await expect(first.getByText("Delayed", { exact: true })).toBeVisible();
  await expect(first.getByText("Not verified", { exact: true })).toBeVisible();
  await expect(first.getByText("primary123", { exact: true })).toBeHidden();
  await expect(first.getByText("398", { exact: true }).first()).toBeHidden();
  const mailbox = first.getByRole("article", {
    name: "contato@sample-business.example.test",
    exact: true,
  });
  await expect(
    mailbox.getByRole("heading", {
      name: "contato@sample-business.example.test",
      exact: true,
    }),
  ).toBeVisible();
  await expect(mailbox.getByText("contato@", { exact: true })).toBeVisible();
  await expect(
    mailbox.getByText("sample-business.example.test", { exact: true }),
  ).toBeVisible();
  await expect(
    mailbox.getByRole("button", { name: "Details", exact: true }),
  ).toHaveAttribute("aria-expanded", "false");
  await capture(page, `connections-tabs-${test.info().project.name}`);
  await mailboxes.focus();
  await mailboxes.press("ArrowRight");
  await expect(credentials).toBeFocused();
  await expect(credentials).toHaveAttribute("aria-selected", "true");
  await expect(first.getByText("primary123", { exact: true })).toBeVisible();
  await capture(page, `connections-credentials-${test.info().project.name}`);
  await expect(second).toHaveCount(0);
  await credentials.press("End");
  await expect(diagnostics).toBeFocused();
  await expect(
    first.getByRole("tabpanel", { name: "Diagnostics", exact: true }),
  ).toBeVisible();
  await expect(
    first
      .getByRole("tabpanel", { name: "Diagnostics", exact: true })
      .getByText("398", { exact: true }),
  ).toBeVisible();
  await capture(page, `connections-diagnostics-${test.info().project.name}`);
  data.advance();
  const reads = data.reads();
  await expect.poll(data.reads, { timeout: 10_000 }).toBeGreaterThan(reads);
  await expect(
    first
      .getByRole("tabpanel", { name: "Diagnostics", exact: true })
      .getByText("399", { exact: true }),
  ).toBeVisible();
  await expect(diagnostics).toHaveAttribute("aria-selected", "true");
  await diagnostics.press("Home");
  await first.getByRole("button", { name: "Details", exact: true }).click();
  await expect(
    first
      .getByRole("tabpanel", { name: "Mailboxes", exact: true })
      .getByText("399", { exact: true }),
  ).toBeVisible();
  const details = mailbox.getByRole("button", { name: "Details", exact: true });
  await expect(details).toHaveAttribute("aria-expanded", "true");
  await credentials.click();
  await mailboxes.click();
  await expect(details).toHaveAttribute("aria-expanded", "true");
  await expect(
    mailbox.getByRole("region", { name: "Mailbox details", exact: true }),
  ).toBeVisible();
  await details.focus();
  await details.press("Enter");
  await expect(details).toHaveAttribute("aria-expanded", "false");
  const manage = first.getByRole("button", { name: "Manage", exact: true });
  await manage.click();
  await expect(credentials).toHaveAttribute("aria-selected", "true");
  await expect(first.getByLabel("Connection name")).toBeFocused();
  await expect(mailboxes).toBeDisabled();
  await first.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(manage).toBeFocused();
  expect(data.readConnections.every((id) => id === cid)).toBe(true);
  expect(data.writes).toHaveLength(0);
});

test("Portuguese dark Hostinger tabs and expanded details fit 320px", async ({
  page,
}, info) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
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
  await page.setViewportSize({ width: 320, height: 850 });
  await connectionLayout(page);
  await page.goto("/settings/connections");
  await expect(
    page.getByText("Selecione uma conexão para ver os detalhes."),
  ).toBeVisible();
  await capture(page, `connections-selector-pt-dark-${info.project.name}`);
  await page
    .getByRole("link", { name: "Primary Hostinger", exact: true })
    .click();
  const card = page.getByRole("article", {
    name: "Primary Hostinger",
    exact: true,
  });
  await expect(card.getByText("Não verificado", { exact: true })).toBeVisible();
  await capture(page, `connections-tabs-pt-dark-${info.project.name}`);
  for (const name of ["Credenciais", "Diagnóstico", "Caixas"]) {
    await card.getByRole("tab", { name, exact: true }).click();
    await expect(
      card.getByRole("tabpanel", { name, exact: true }),
    ).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
  }
  await card.getByRole("button", { name: "Detalhes", exact: true }).click();
  await expect(
    card
      .getByRole("tabpanel", { name: "Caixas", exact: true })
      .getByText("398", { exact: true }),
  ).toBeVisible();
  await capture(page, `connections-tabs-details-pt-dark-${info.project.name}`);
  expect(errors).toEqual([]);
});

test("connection selection supports back, forward, reload and switching", async ({
  page,
}) => {
  const data = await connectionLayout(page);
  await page.goto("/settings/connections");
  const second = page.getByRole("link", {
    name: "Second Hostinger",
    exact: true,
  });
  await second.focus();
  await second.press("Enter");
  await expect(page).toHaveURL(new RegExp(`connection=${b}`));
  await expect(
    page.getByRole("heading", { name: "Second Hostinger", exact: true }),
  ).toBeFocused();
  await expect(
    page.getByRole("heading", { name: "Primary Hostinger", exact: true }),
  ).toHaveCount(0);
  await page.reload();
  await expect(
    page.getByRole("tab", { name: "Mailboxes", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("link", { name: "Back to inboxes", exact: true })
    .click();
  await expect(second).toBeFocused();
  await expect(page.getByRole("tab")).toHaveCount(0);
  await page
    .getByRole("link", { name: "Primary Hostinger", exact: true })
    .click();
  await expect(
    page.getByRole("article", { name: "Primary Hostinger", exact: true }),
  ).toBeVisible();
  await page.goBack();
  await expect(second).toBeVisible();
  await page.goForward();
  await expect(
    page.getByRole("article", { name: "Primary Hostinger", exact: true }),
  ).toBeVisible();
  expect(data.writes).toEqual([]);
});

test("unavailable connection links offer a way back without opening another connection", async ({
  page,
}) => {
  const data = await connectionLayout(page);
  await page.goto("/settings/connections?connection=missing");
  await expect(
    page.getByText(
      "This connection is no longer available. Select another connection.",
    ),
  ).toBeVisible();
  await expect(page.getByRole("tab")).toHaveCount(0);
  expect(data.reads()).toBe(0);
  await page
    .getByRole("link", { name: "Back to inboxes", exact: true })
    .click();
  await expect(
    page.getByRole("link", { name: "Primary Hostinger", exact: true }),
  ).toBeVisible();
});
