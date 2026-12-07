import { expect, test, type Page } from "@playwright/test";
import { fixture, capture, cid, a, now } from "./mail-fixture";

async function progressFixture(page: Page) {
  await fixture(page, { empty: true });
  let reads = 0;
  let responseStatus = 200;
  const progress = {
    phase: "running",
    coverage: "partial",
    stored_messages: 609,
    exceptions: 3,
    last_progress_at: now,
    last_history_check_at: null as string | null,
    retry_at: null as string | null,
    exception_retry_at: now,
    last_error_code: "provider_response",
    last_http_status: 503,
  };
  const box = {
    source_id: a,
    inbox_id: a,
    address: "contato@example.test",
    history: "running",
    receiving: "ready",
    sending: "ready",
    available: true,
    receiving_mode: "polling",
    callback_error: "hostinger_https_required",
    last_reconciled_at: new Date().toISOString(),
    processed: 574,
    total: 612,
    progress,
    capture: {
      pending_observations: 0,
      unavailable_observations: 0,
      saved_originals: 609,
      saved_bytes: 10000,
      pending_conversions: 0,
      failed_conversions: 0,
      storage_failures: 0,
      oldest_pending_at: null as string | null,
      catching_up: false,
    },
  };
  await page.route("**/api/v1/admin/connections**", (route) => {
    if (new URL(route.request().url()).pathname.endsWith("/hostinger")) {
      reads++;
      if (responseStatus !== 200)
        return route.fulfill({
          status: responseStatus,
          json: { code: "request_failed" },
        });
      return route.fulfill({
        json: {
          discovered_at: now,
          issues: [],
          poll_interval_seconds: 60,
          mailboxes: [box],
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
            fingerprint: "synthetic",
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
    progress,
    box,
    reads: () => reads,
    fail: (status: number) => {
      responseStatus = status;
    },
  };
}
async function open(page: Page) {
  await page.goto(`/settings?connection=${cid}`);
  const box = page.getByRole("article", {
    name: "contato@example.test",
    exact: true,
  });
  await expect(box).toBeVisible();
  return box;
}

test("history shows useful mail, current work, retry and stale status without losing disclosure", async ({
  page,
}) => {
  await page.clock.install();
  const data = await progressFixture(page);
  const box = await open(page);
  await expect(box.getByText("In progress", { exact: true })).toBeVisible();
  await expect(
    box.getByText("609 messages available", { exact: true }),
  ).toBeVisible();
  await expect(
    box.getByText("574 messages examined in this pass", { exact: true }),
  ).toBeVisible();
  await expect(box.getByText(/3 messages need attention/)).toBeVisible();
  const details = box.getByRole("button", { name: "Details", exact: true });
  await details.focus();
  await details.press("Enter");
  await expect(details).toHaveAttribute("aria-expanded", "true");
  data.progress.phase = "retrying";
  data.progress.retry_at = now;
  data.box.history = "pending";
  await page.clock.fastForward(5000);
  await expect(box.getByText("Retry scheduled", { exact: true })).toBeVisible();
  await expect(
    box.getByText(/We will try again automatically at/),
  ).toBeVisible();
  await expect(details).toHaveAttribute("aria-expanded", "true");
  await expect(
    page
      .getByRole("status")
      .filter({ hasText: /contato@example.test\. History: Retry scheduled/ }),
  ).toHaveCount(1);
  data.fail(503);
  await page.clock.fastForward(5000);
  await expect(
    page.getByText(/These statuses may be out of date/),
  ).toBeVisible();
  await expect(
    box.getByText("609 messages available", { exact: true }),
  ).toBeVisible();
  data.fail(200);
  data.progress.phase = "verifying";
  data.box.history = "running";
  await page.clock.fastForward(10_000);
  await expect(
    box.getByText("Checking history", { exact: true }),
  ).toBeVisible();
  await expect(page.getByText(/These statuses may be out of date/)).toHaveCount(
    0,
  );
  await capture(page, `history-progress-${test.info().project.name}`);
});

test("completed partial history polls slowly and suspends while hidden", async ({
  page,
}) => {
  await page.clock.install();
  const data = await progressFixture(page);
  data.progress.phase = "partial";
  data.box.history = "complete";
  const box = await open(page);
  await expect(
    box.getByText("Completed with exceptions", { exact: true }),
  ).toBeVisible();
  await expect(box.getByText("Ready", { exact: true })).toHaveCount(2);
  const before = data.reads();
  await page.clock.fastForward(5000);
  expect(data.reads()).toBe(before);
  await page.evaluate(() => {
    Object.defineProperty(document, "hidden", {
      configurable: true,
      value: true,
    });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await page.clock.fastForward(120_000);
  expect(data.reads()).toBe(before);
  await page.evaluate(() => {
    Object.defineProperty(document, "hidden", {
      configurable: true,
      value: false,
    });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await expect.poll(data.reads).toBe(before + 1);
  await page.clock.fastForward(5000);
  expect(data.reads()).toBe(before + 1);
  data.fail(403);
  await page.clock.fastForward(25_000);
  await expect(box).toHaveCount(0);
});

test("Portuguese dark history fits narrow screens and exposes readable diagnostics", async ({
  page,
}) => {
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      url: process.env.APP_URL ?? "http://127.0.0.1:3138",
    },
  ]);
  await page.addInitScript(() => {
    localStorage.setItem("roostmail-theme", "dark");
  });
  const data = await progressFixture(page);
  data.progress.phase = "partial";
  data.box.history = "complete";
  const box = await open(page);
  await expect(
    box.getByText("Concluído com pendências", { exact: true }),
  ).toBeVisible();
  await expect(
    box.getByText("609 mensagens disponíveis", { exact: true }),
  ).toBeVisible();
  await expect(box.getByText(/3 mensagens precisam de atenção/)).toBeVisible();
  await box.getByRole("button", { name: "Detalhes", exact: true }).click();
  await expect(
    box.getByText("Erro anterior do histórico", { exact: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await capture(page, `history-progress-pt-${test.info().project.name}`);
});

test("receiving catch-up remains distinct from a fresh check and conversion diagnostics", async ({
  page,
}) => {
  await page.clock.install();
  const data = await progressFixture(page);
  data.box.capture.catching_up = true;
  data.box.capture.pending_observations = 3;
  data.box.capture.pending_conversions = 3;
  data.box.capture.oldest_pending_at = now;
  data.progress.phase = "complete";
  const box = await open(page);
  await expect(box.getByText("Checking mail", { exact: true })).toBeVisible();
  await expect(
    box.getByText("Checking older arrivals; recent mail checks continue."),
  ).toBeVisible();
  await box.getByRole("button", { name: "Details", exact: true }).click();
  await expect(
    box.getByText("Pending conversions", { exact: true }),
  ).toBeVisible();
  await expect(
    box.getByText("Oldest pending capture", { exact: true }),
  ).toBeVisible();
  data.box.capture.catching_up = false;
  await page.clock.fastForward(5000);
  await expect(box.getByText("Checking mail", { exact: true })).toHaveCount(0);
  await expect(
    box.getByText("Pending conversions", { exact: true }),
  ).toBeVisible();
  await expect(page.locator("body")).toHaveJSProperty(
    "scrollWidth",
    await page.locator("body").evaluate((e) => e.clientWidth),
  );
});
