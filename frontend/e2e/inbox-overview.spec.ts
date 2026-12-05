import { test, expect, type Page } from "@playwright/test";
import type { components } from "../src/lib/api/schema";
import { fixture, a, now, capture } from "./mail-fixture";

type Status = components["schemas"]["MailStatus"];
function connected(): Status {
  return {
    inbox_id: a,
    history_state: "partial",
    unread_threads: 2,
    total_messages: 1037,
    unread_messages: 9,
    received_messages: 1000,
    sent_messages: 37,
    folders: ["inbox", "sent", "archive", "spam", "trash"].map((folder) => ({
      folder: folder as components["schemas"]["MailFolder"],
      total_threads: 12,
      unread_threads: 2,
    })),
    capabilities: { can_change_own_read_state: true, can_send: true },
    connection: { state: "connected", error_code: "", updated_at: now },
    history: { state: "running", error_code: "", updated_at: now },
    receiving: { state: "ready", error_code: "", updated_at: now },
    sending: { state: "pending", error_code: "", updated_at: now },
    hostinger: {
      receiving_mode: "polling",
      poll_interval_seconds: 60,
      callback_error: "hostinger_https_required",
      last_reconciled_at: now,
      last_callback_at: null,
      processed: 237,
      total: 1000,
      passes: 0,
      sent_observed: 37,
    },
  };
}
async function mock(page: Page, member = false) {
  await fixture(page, { member });
  let status = connected(),
    failure = 0,
    calls = 0;
  await page.route("**/api/v1/inboxes/*/mail-status", (route) => {
    calls++;
    return failure
      ? route.fulfill({
          status: failure,
          json: {
            code: failure === 404 ? "mail_not_found" : "service_unavailable",
            message: "Unavailable",
          },
        })
      : route.fulfill({ json: status });
  });
  return {
    status: (value: Status) => (status = value),
    fail: (value: number) => (failure = value),
    calls: () => calls,
  };
}

test("connected overview shows independent lanes, real message totals, folders and access", async ({
  page,
}, info) => {
  await mock(page);
  await page.goto(`/settings?inbox=${a}`);
  await expect(
    page.getByRole("heading", { name: "Email connected", exact: true }),
  ).toBeVisible();
  const operations = page.getByRole("region", {
    name: "Receiving and sending",
  });
  await expect(operations.getByText("Ready", { exact: true })).toBeVisible();
  await expect(
    operations.getByText("Not verified yet; checked on your first send"),
  ).toBeVisible();
  const messages = page.getByRole("region", { name: "Messages", exact: true });
  await expect(messages.locator("dd")).toHaveText([
    "1,037",
    "9",
    "1,000",
    "37",
  ]);
  await expect(messages.getByRole("row")).toHaveCount(6);
  await expect(
    page.getByText("Part of the history is available.", { exact: false }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Ready for email connection." }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "Manage access" }).click();
  await expect(
    page.getByRole("heading", { name: "Who has access" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Overview", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Email connected" }),
  ).toBeVisible();
  await capture(page, `inbox-overview-${info.project.name}-light`);
});

test("connected credentials coexist with failed receiving and sending", async ({
  page,
}, info) => {
  const f = await mock(page);
  const status = connected();
  status.receiving = {
    state: "failed",
    error_code: "hostinger_token_invalid",
    updated_at: now,
  };
  status.sending = { state: "failed", error_code: "", updated_at: now };
  f.status(status);
  await page.goto(`/settings?inbox=${a}`);
  await expect(
    page.getByRole("heading", { name: "Email connected" }),
  ).toBeVisible();
  const operations = page.getByRole("region", {
    name: "Receiving and sending",
  });
  await expect(operations.getByText("Failed", { exact: true })).toHaveCount(2);
  await expect(operations.locator('[data-tone="error"]')).toHaveCount(2);
  await capture(page, `inbox-overview-${info.project.name}-failure`);
  await page.getByRole("link", { name: "Open mailbox" }).click();
  await expect(page).toHaveURL(new RegExp(`/\\?inbox=${a}$`));
});

test("failed refresh clears stale counts and a retry restores current status", async ({
  page,
}) => {
  const f = await mock(page);
  await page.goto(`/settings?inbox=${a}`);
  await expect(
    page.getByRole("heading", { name: "Email connected" }),
  ).toBeVisible();
  f.fail(404);
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Status unavailable" }),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Status unavailable", exact: true }),
  ).toHaveAttribute("data-tone", "error");
  await expect(
    page.getByRole("region", { name: "Messages", exact: true }),
  ).toHaveCount(0);
  await expect(page.getByRole("main").getByRole("alert")).toBeVisible();
  f.fail(0);
  const next = connected();
  next.total_messages = 1038;
  next.received_messages = 1001;
  f.status(next);
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(
    page
      .getByRole("region", { name: "Messages", exact: true })
      .locator("dd")
      .first(),
  ).toHaveText("1,038");
  await page.clock.install();
  await page.clock.fastForward(30_000);
  await expect.poll(() => f.calls()).toBeGreaterThanOrEqual(4);
});

test("unbound and inactive inboxes never imply working email", async ({
  page,
}) => {
  const f = await mock(page);
  const status = connected();
  delete status.hostinger;
  for (const stage of [
    "connection",
    "history",
    "receiving",
    "sending",
  ] as const)
    status[stage] = { state: "unbound", error_code: "", updated_at: null };
  status.total_messages = 0;
  status.unread_messages = 0;
  status.received_messages = 0;
  status.sent_messages = 0;
  status.history_state = "none";
  f.status(status);
  await page.goto(`/settings?inbox=${a}`);
  await expect(
    page.getByRole("heading", { name: "No connection", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Messages", exact: true }).locator("dd"),
  ).toHaveText(["0", "0", "0", "0"]);
  // Override only the local summary, preserving the status request route.
  await page.route(`**/api/v1/inboxes/${a}`, (route) =>
    route.fulfill({
      json: {
        id: a,
        name: "Customer support",
        address: "support@example.test",
        active: false,
        can_send: false,
        created_at: now,
        updated_at: now,
      },
    }),
  );
  f.status(connected());
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "This inbox is inactive." }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Email connected" }),
  ).toHaveCount(0);
});

test("Portuguese dark overview fits 320px and retains read-only boundaries", async ({
  page,
}, info) => {
  await mock(page, true);
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      url: "http://localhost:3100",
    },
  ]);
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-theme", "dark"),
  );
  if (info.project.name === "mobile")
    await page.setViewportSize({ width: 320, height: 740 });
  await page.goto(`/settings?inbox=${a}`);
  await expect(
    page.getByRole("heading", { name: "Email conectado", exact: true }),
  ).toBeVisible();
  await expect(
    page
      .getByRole("region", { name: "Acesso", exact: true })
      .getByText("Seu acesso: somente leitura"),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Gerenciar acesso" }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("navigation", { name: "Seções da caixa de entrada" }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("region", { name: "Mensagens", exact: true }).locator("dd"),
  ).toHaveText(["1.037", "9", "1.000", "37"]);
  const fits = await page.getByRole("table").evaluate((table) => {
    const bounds = table.getBoundingClientRect();
    const section = table.closest("section")!.getBoundingClientRect();
    return bounds.left >= section.left && bounds.right <= section.right;
  });
  expect(fits).toBe(true);
  await capture(page, `inbox-overview-${info.project.name}-pt-dark`);
});
