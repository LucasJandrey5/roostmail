import { test, expect } from "@playwright/test";
import {
  a,
  b,
  capture,
  fixture,
  openListOptions,
  refreshMailList,
} from "./mail-fixture";

const base = {
  scope: "10000000-0000-4000-8000-000000000002",
  revision: "4",
  completed: "4",
  checked_at: "2026-12-22T13:00:00Z",
  retry_at: null,
  state: "idle",
};

test("explicit refresh coalesces clicks and waits for its own empty Inbox check", async ({
  page,
  isMobile,
  baseURL,
}) => {
  if (isMobile) {
    await page
      .context()
      .addCookies([
        { name: "roostmail-locale", value: "pt-BR", url: baseURL! },
      ]);
    await page.addInitScript(() =>
      localStorage.setItem("roostmail-theme", "dark"),
    );
    await page.setViewportSize({ width: 320, height: 740 });
  }
  let checks = 0,
    complete = false;
  const delayed = {
    ...base,
    revision: "5",
    state: "delayed",
    retry_at: "2026-12-22T13:02:00Z",
  };
  await fixture(page, {
    member: true,
    checkStatus: () => ({
      inbox_check: complete
        ? { ...base, revision: "5", completed: "5" }
        : checks
          ? delayed
          : base,
      capture: { pending_conversions: complete ? 1 : 0 },
    }),
  });
  await page.route("**/threads?*", (route) =>
    route.fulfill({
      json: {
        items: [],
        total_threads: 0,
        list_revision: "1",
        history_state: "complete",
      },
    }),
  );
  await page.route("**/mail-refresh", (route) => {
    expect(route.request().method()).toBe("POST");
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    checks++;
    return route.fulfill({ status: 202, json: delayed });
  });
  await page.goto(`/?inbox=${a}`);
  await expect(page.locator("[data-list-heading]")).toHaveCount(1);
  expect(checks).toBe(0);
  await refreshMailList(page);
  const notice = page.locator("[data-inbox-check]");
  await expect(notice).toContainText(
    isMobile ? "A Hostinger limitou" : "Hostinger is limiting",
  );
  await capture(page, isMobile ? "refresh-mobile" : "refresh-desktop");
  await openListOptions(page);
  await expect(
    page.getByRole("button", {
      name: isMobile ? "Atualizar" : "Refresh",
      exact: true,
    }),
  ).toBeDisabled();
  if (isMobile) await page.keyboard.press("Escape");
  complete = true;
  await expect(notice).toContainText(
    isMobile ? "verificada" : "Inbox checked",
    { timeout: 10000 },
  );
  await expect(notice).toContainText(
    isMobile ? "processadas" : "being processed",
  );
  expect(checks).toBe(1);
});

test("a failed check keeps local mail and navigation clears the feedback", async ({
  page,
}) => {
  await fixture(page, { checkStatus: () => ({ inbox_check: base }) });
  await page.route("**/mail-refresh", (route) =>
    route.fulfill({
      status: 503,
      json: { code: "service_unavailable", message: "Offline" },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  await refreshMailList(page);
  await expect(page.locator("[data-inbox-check]")).toContainText(
    "Could not check",
  );
  await expect(page.locator("[data-thread-row]").first()).toBeVisible();
  await page.goto(`/?inbox=${b}`);
  await expect(page.locator("[data-thread-row]").first()).toBeVisible();
  await expect(page.locator("[data-inbox-check]")).toHaveCount(0);
});

test("an earlier completion cannot finish a fresh check and a rotated mailbox cannot confirm it", async ({
  page,
}) => {
  const queued = { ...base, revision: "6", completed: "5", state: "queued" };
  let current = base;
  await fixture(page, { checkStatus: () => ({ inbox_check: current }) });
  await page.route("**/mail-refresh", (route) => {
    current = queued;
    return route.fulfill({ status: 202, json: queued });
  });
  await page.goto(`/?inbox=${a}`);
  await refreshMailList(page);
  const notice = page.locator("[data-inbox-check]");
  await expect(notice).toContainText("queued");
  current = { ...queued, scope: b, completed: "6", state: "idle" };
  await expect(notice).toContainText("Could not check");
  await expect(notice).not.toContainText("Inbox checked");
});

test("Refresh inside a search stays local on a connected mailbox", async ({
  page,
}) => {
  await fixture(page, { checkStatus: () => ({ inbox_check: base }) });
  let checks = 0;
  let searches = 0;
  await page.route("**/mail-refresh", (route) => {
    checks++;
    return route.fulfill({ status: 202, json: base });
  });
  await page.route("**/mail-search?*", (route) => {
    searches++;
    return route.fulfill({
      json: {
        items: [],
        history_state: "complete",
        pending_messages: 0,
        failed_messages: 0,
        backend: "postgresql",
      },
    });
  });
  await page.goto(`/?inbox=${a}`);
  await page.getByLabel("Search this inbox", { exact: true }).fill("contract");
  await page
    .getByRole("button", { name: "Search", exact: true })
    .last()
    .click();
  await expect(
    page.getByRole("heading", { name: "Search results" }),
  ).toBeVisible();
  await expect.poll(() => searches).toBeGreaterThan(0);
  const before = searches;
  await refreshMailList(page);
  await expect.poll(() => searches).toBeGreaterThan(before);
  await expect(page.locator("[data-inbox-check]")).toHaveCount(0);
  expect(checks).toBe(0);
});
