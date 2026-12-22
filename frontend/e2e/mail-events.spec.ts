import { mockMessagePages } from "./mail-fixture";
import { test, expect, type Page } from "@playwright/test";
import {
  a,
  b,
  firstThread,
  fixture,
  message,
  threadSummary,
  chooseAccount,
  capture,
} from "./mail-fixture";

// Browser behavior is synthetic; Go integration tests exercise the real SSE
// wire, committed PostgreSQL notifications and live session/inbox authority.
async function streams(page: Page) {
  await page.addInitScript(() => {
    const sources: FakeSource[] = [];
    class FakeSource extends EventTarget {
      closed = false;
      onerror: (() => void) | null = null;
      constructor(public url: string) {
        super();
        sources.push(this);
      }
      close() {
        this.closed = true;
      }
    }
    Object.assign(window, {
      EventSource: FakeSource,
      __mailSources: sources,
      __mailEmit(kind: string, inbox: string) {
        sources
          .filter((source) => !source.closed && source.url.includes(inbox))
          .forEach((source) => {
            if (kind === "error") source.onerror?.();
            else source.dispatchEvent(new MessageEvent(kind, { data: "{}" }));
          });
      },
    });
  });
}
async function emit(page: Page, kind = "dirty", inbox = a) {
  await page.evaluate(
    ({ kind, inbox }) =>
      (
        window as typeof window & {
          __mailEmit: (kind: string, inbox: string) => void;
        }
      ).__mailEmit(kind, inbox),
    { kind, inbox },
  );
}
async function active(page: Page, inbox = a) {
  await expect
    .poll(() =>
      page.evaluate(
        (inbox) =>
          (
            window as typeof window & {
              __mailSources: { closed: boolean; url: string }[];
            }
          ).__mailSources.filter(
            (source) => !source.closed && source.url.includes(inbox),
          ).length,
        inbox,
      ),
    )
    .toBe(1);
}

test("push refreshes new local mail before the polling interval", async ({
  page,
}, info) => {
  await streams(page);
  await fixture(page, { member: true });
  let revision = 1;
  const subject = () =>
    revision === 1 ? "Existing message" : `Newly arrived message ${revision}`;
  await page.route("**/threads?*", (route) =>
    route.fulfill({
      json: {
        items: [
          {
            ...threadSummary(),
            subject: subject(),
          },
        ],
        list_revision: String(revision),
        history_state: "complete",
      },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  await expect(
    page.locator("button[data-thread]").filter({ hasText: /Existing message/ }),
  ).toBeVisible();
  await active(page);
  const measure = process.env.HOSTINGER_LATENCY_TESTS === "1";
  if (measure) test.setTimeout(240000);
  const samples: number[] = [];
  for (let i = 0; i < (measure ? 100 : 1); i++) {
    revision++;
    const start = performance.now();
    await emit(page);
    await expect(page.getByText(subject(), { exact: true }).first()).toBeVisible({
      timeout: 4000,
    });
    samples.push(Math.ceil(performance.now() - start));
  }
  if (measure) {
    samples.sort((a, b) => a - b);
    console.log("MAIL_HINT_TO_LIST_MS", info.project.name, {
      median: samples[49],
      p95: samples[94],
      max: samples[99],
    });
    expect(samples[94]).toBeLessThanOrEqual(2000);
  }
  await capture(page, `hostinger-push-${info.project.name}`);
});

test("push refreshes the split list while preserving the open reader", async ({
  page,
}) => {
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-mail-layout", "split"),
  );
  await streams(page);
  const f = await fixture(page, { member: true });
  await mockMessagePages(page, (route) =>
    route.fulfill({
      json: {
        inbox_id: a,
        thread_id: firstThread,
        items: [message({ is_read: true })],
        read_version: "1",
        snapshot_token: "fixture",
        thread: threadSummary(),
      },
    }),
  );
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  await expect(
    page.getByRole("heading", { name: "Delivery schedule for next week" }),
  ).toBeVisible();
  await active(page);
  await expect(
    page.getByText("Could you confirm the delivery dates for next week?", {
      exact: false,
    }),
  ).toBeVisible();
  const before = f.calls.filter((call) => call.endsWith("/threads")).length;
  await emit(page);
  // A status fetch provides an observable completion barrier for the hint.
  await expect
    .poll(() => f.calls.filter((call) => call.endsWith("/mail-status")).length)
    .toBeGreaterThan(1);
  await expect
    .poll(() => f.calls.filter((call) => call.endsWith("/threads")).length)
    .toBeGreaterThan(before);
  await expect(
    page.getByRole("heading", { name: "Delivery schedule for next week" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Back to conversations" }).click();
  await expect
    .poll(() => f.calls.filter((call) => call.endsWith("/threads")).length)
    .toBeGreaterThan(before);
});

test("revoked stream clears private mail and switching inbox closes the old stream", async ({
  page,
}) => {
  await streams(page);
  await fixture(page, { member: true });
  await page.goto(`/?inbox=${a}`);
  await active(page);
  await chooseAccount(page, b);
  await active(page, b);
  await emit(page, "unavailable", a);
  await expect(
    page.getByRole("button", { name: /Alex Morgan Billing question 1\b/ }),
  ).toBeVisible();
  await emit(page, "unavailable", b);
  await expect(
    page.getByRole("button", { name: /Alex Morgan Billing question 1\b/ }),
  ).not.toBeVisible();
  await expect(page.getByRole("main").getByRole("alert")).toBeVisible();
});

test("events coalesce in-flight local refreshes and preserve one follow-up", async ({
  page,
}) => {
  await streams(page);
  await fixture(page);
  let requests = 0;
  let holdRefresh = false;
  let entered: (() => void) | undefined;
  const waiting = new Promise<void>((resolve) => {
    entered = resolve;
  });
  let release: (() => void) | undefined;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/threads?*", async (route) => {
    requests++;
    if (holdRefresh && requests === 1) {
      entered?.();
      await held;
    }
    await route.fulfill({
      json: {
        items: [threadSummary()],
        list_revision: "1",
        history_state: "complete",
      },
    });
  });
  await page.goto(`/?inbox=${a}`);
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule/ }),
  ).toBeVisible();
  await active(page);
  requests = 0;
  holdRefresh = true;
  await emit(page);
  await waiting;
  for (let n = 0; n < 8; n++) await emit(page);
  expect(requests).toBe(1);
  release?.();
  await expect.poll(() => requests).toBe(2);
});

test("stream errors retain polling recovery", async ({ page }) => {
  await streams(page);
  const f = await fixture(page);
  await page.clock.install();
  await page.goto(`/?inbox=${a}`);
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule/ }),
  ).toBeVisible();
  await active(page);
  const initial = f.calls.filter((call) => call.endsWith("/threads")).length;
  await emit(page, "error");
  await expect
    .poll(() => f.calls.filter((call) => call.endsWith("/threads")).length)
    .toBeGreaterThan(initial);
  const before = f.calls.filter((call) => call.endsWith("/threads")).length;
  await page.clock.fastForward(15000);
  await expect
    .poll(() => f.calls.filter((call) => call.endsWith("/threads")).length)
    .toBeGreaterThan(before);
});

test("push preserves continuation and search snapshots", async ({ page }) => {
  await streams(page);
  const f = await fixture(page);
  let searchCalls = 0;
  await page.route("**/mail-search?*", (route) => {
    searchCalls++;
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
  await page.getByRole("button", { name: "Next page" }).click();
  await expect(
    page.locator("button[data-thread]").filter({ hasText: /Older conversation/ }),
  ).toBeVisible();
  await active(page);
  let statusCalls = f.calls.filter((call) =>
    call.endsWith("/mail-status"),
  ).length;
  const listCalls = f.calls.filter((call) => call.endsWith("/threads")).length;
  await emit(page);
  await expect
    .poll(() => f.calls.filter((call) => call.endsWith("/mail-status")).length)
    .toBeGreaterThan(statusCalls);
  expect(f.calls.filter((call) => call.endsWith("/threads")).length).toBe(
    listCalls,
  );
  await expect(
    page.locator("button[data-thread]").filter({ hasText: /Older conversation/ }),
  ).toBeVisible();
  await page.getByLabel("Search this inbox", { exact: true }).fill("contract");
  await page
    .getByRole("button", { name: "Search", exact: true })
    .last()
    .click();
  await expect(
    page.getByRole("heading", { name: "Search results" }),
  ).toBeVisible();
  await expect.poll(() => searchCalls).toBeGreaterThan(0);
  const before = searchCalls;
  statusCalls = f.calls.filter((call) => call.endsWith("/mail-status")).length;
  await emit(page);
  await expect
    .poll(() => f.calls.filter((call) => call.endsWith("/mail-status")).length)
    .toBeGreaterThan(statusCalls);
  expect(searchCalls).toBe(before);
});

test("hidden tabs close their stream and restore it on return", async ({
  page,
}) => {
  await streams(page);
  await fixture(page);
  await page.goto(`/?inbox=${a}`);
  await active(page);
  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      value: "hidden",
    });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await expect
    .poll(() =>
      page.evaluate(
        () =>
          (
            window as typeof window & { __mailSources: { closed: boolean }[] }
          ).__mailSources.filter((source) => !source.closed).length,
      ),
    )
    .toBe(0);
  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      value: "visible",
    });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await active(page);
  await page.evaluate(() => {
    const sources = (
      window as typeof window & {
        __mailSources: (EventTarget & { closed: boolean })[];
      }
    ).__mailSources;
    // A previously queued event can outlive close(); it must not affect the
    // stream opened when this same component became visible again.
    sources
      .find((source) => source.closed)
      ?.dispatchEvent(new MessageEvent("unavailable", { data: "{}" }));
  });
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule/ }),
  ).toBeVisible();
});
