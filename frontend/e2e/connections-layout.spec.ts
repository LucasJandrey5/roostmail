import { expect, test, type Page } from "@playwright/test";
import { fixture, capture, now, cid, a, b } from "./mail-fixture";

async function connectionLayout(
  page: Page,
  options: {
    status?: "connected" | "unavailable" | "restricted" | "disconnected";
    provider?: "hostinger" | "resend";
    checkedAt?: string | null;
  } = {},
) {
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
            provider: options.provider ?? "hostinger",
            name: "Primary Hostinger",
            fingerprint: "primary123",
            generation: 1,
            status: options.status ?? "connected",
            last_checked_at:
              options.checkedAt === undefined ? now : options.checkedAt,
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
    if (name === "Credenciais") {
      await capture(page, `credentials-pt-dark-${info.project.name}`);
    }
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

test("credential verification keeps pending, success and retry feedback beside the action", async ({
  page,
}) => {
  await connectionLayout(page);
  let release: () => void = () => {};
  let fail = false;
  let checks = 0;
  await page.route(
    `**/api/v1/admin/connections/${cid}/check`,
    async (route) => {
      checks++;
      if (checks === 1)
        await new Promise<void>((resolve) => {
          release = resolve;
        });
      await route.fulfill(
        fail
          ? {
              status: 503,
              json: { code: "provider_unavailable", message: "Unavailable" },
            }
          : { status: 204 },
      );
    },
  );
  await page.goto(`/settings?connection=${cid}`);
  await page.getByRole("tab", { name: "Credentials", exact: true }).click();
  const panel = page.getByRole("tabpanel", {
    name: "Credentials",
    exact: true,
  });
  await expect(
    panel.getByText("Last verification", { exact: true }),
  ).toBeVisible();
  await expect(panel.locator("time")).toHaveAttribute("datetime", now);
  const check = panel.getByRole("button", {
    name: "Check credentials",
    exact: true,
  });
  await check.click();
  const busy = panel.getByRole("button", { name: "Checking…", exact: true });
  await expect(busy).toBeDisabled();
  await expect(busy).toHaveAttribute("aria-busy", "true");
  expect(checks).toBe(1);
  await page.getByRole("tab", { name: "Mailboxes", exact: true }).click();
  release();
  await expect(
    page.getByRole("status").filter({ hasText: "Credentials checked." }),
  ).toBeVisible();
  await expect(
    page.getByRole("status").filter({ hasText: "Credentials checked." }),
  ).toBeFocused();
  await page.getByRole("tab", { name: "Credentials", exact: true }).click();
  await expect(panel.getByRole("status")).toHaveText("Credentials checked.");
  await capture(page, `credentials-success-${test.info().project.name}`);
  fail = true;
  await check.click();
  await expect(panel.getByRole("alert")).toBeVisible();
  await expect(panel.getByRole("status")).toHaveCount(0);
  await expect(check).toBeEnabled();
  fail = false;
  await check.click();
  await expect(panel.getByRole("status")).toBeFocused();
  await expect(panel.getByRole("alert")).toHaveCount(0);
  expect(checks).toBe(3);
  await panel
    .getByRole("button", { name: "Check credentials", exact: true })
    .focus();
  await expect(check).toBeFocused();
});

test("credential states and missing verification stay explicit for saved providers", async ({
  page,
}) => {
  for (const status of ["unavailable", "restricted", "disconnected"] as const) {
    await connectionLayout(page, {
      status,
      checkedAt: null,
      provider: "resend",
    });
    await page.goto(`/settings?connection=${cid}`);
    await expect(
      page.getByRole("heading", {
        level: 4,
        name: {
          unavailable: "Unavailable",
          restricted: "Access restricted",
          disconnected: "Disconnected",
        }[status],
        exact: true,
      }),
    ).toBeVisible();
    await expect(
      page.getByText("Not checked yet", { exact: true }),
    ).toBeVisible();
    const check = page.getByRole("button", {
      name: "Check credentials",
      exact: true,
    });
    if (status === "disconnected") await expect(check).toHaveCount(0);
    else await expect(check).toBeEnabled();
  }
});

test("credential settings expose edit and password-confirmed disconnect without writes on cancel", async ({
  page,
}) => {
  const data = await connectionLayout(page);
  await page.goto(`/settings?connection=${cid}`);
  await page.getByRole("tab", { name: "Credentials", exact: true }).click();
  const panel = page.getByRole("tabpanel", {
    name: "Credentials",
    exact: true,
  });
  const edit = panel.getByRole("button", {
    name: "Edit credentials",
    exact: true,
  });
  await edit.click();
  await expect(panel.getByLabel("Connection name")).toBeFocused();
  await panel.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(edit).toBeFocused();
  const disconnect = panel.getByRole("button", {
    name: "Disconnect",
    exact: true,
  });
  await disconnect.click();
  await expect(
    panel.getByRole("heading", { name: "Disconnect credentials", exact: true }),
  ).toBeVisible();
  const password = panel.getByLabel(
    "Current password (required to replace a key or disconnect)",
  );
  await expect(password).toBeFocused();
  await expect(password).toHaveAttribute("required", "");
  await expect(
    page.getByRole("tab", { name: "Mailboxes", exact: true }),
  ).toBeDisabled();
  await panel.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(disconnect).toBeFocused();
  expect(data.writes).toHaveLength(0);
});
