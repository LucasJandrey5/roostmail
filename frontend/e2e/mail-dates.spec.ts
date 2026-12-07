import { test, expect, type Page } from "@playwright/test";
import {
  a,
  firstThread,
  fixture,
  threadSummary,
  capture,
} from "./mail-fixture";

test.use({ timezoneId: "America/Sao_Paulo" });
const second = "50000000-0000-4000-8000-000000000002";
const third = "50000000-0000-4000-8000-000000000003";
const dates = [
  "2026-12-05T17:30:00Z",
  "2026-12-04T17:30:00Z",
  "2025-12-05T17:30:00Z",
];
const rowTime = (page: Page, id = firstThread) =>
  page.locator(`[data-thread-row="${id}"] time`);

async function dateFixture(page: Page, format = "en-US") {
  const state = await fixture(page);
  let saved = format;
  let failure = false;
  let failLoad = false;
  let release: (() => void) | undefined;
  await page.route("**/auth/preferences", async (route) => {
    if (route.request().method() === "PUT") {
      expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
      if (failure) {
        await new Promise<void>((resolve) => {
          release = resolve;
        });
        return route.fulfill({
          status: 503,
          json: { code: "service_unavailable", message: "Unavailable" },
        });
      }
      saved = route.request().postDataJSON().regional_format;
    } else if (failLoad) {
      return route.fulfill({
        status: 503,
        json: { code: "service_unavailable", message: "Unavailable" },
      });
    }
    return route.fulfill({ json: { regional_format: saved } });
  });
  await page.route("**/threads?*", (route) =>
    route.fulfill({
      json: {
        items: [firstThread, second, third].map((id, index) => ({
          ...threadSummary(a, id),
          last_activity_at: dates[index],
        })),
        total_threads: 3,
        list_revision: "1",
        history_state: "complete",
      },
    }),
  );
  return {
    ...state,
    failSave: () => {
      failure = true;
    },
    waiting: () => release !== undefined,
    release: () => release?.(),
    failLoad: (value: boolean) => {
      failLoad = value;
    },
  };
}

async function freeze(page: Page, time = "2026-12-05T18:00:00Z") {
  await page.clock.install({ time: new Date(time) });
  await page.clock.pauseAt(new Date(new Date(time).getTime() + 1000));
}

async function preferences(page: Page, portuguese = false) {
  await page
    .getByRole("button", {
      name: portuguese ? "Preferências" : "Preferences",
      exact: true,
    })
    .click();
  return page.getByRole("combobox", {
    name: portuguese ? "Formato regional" : "Regional format",
    exact: true,
  });
}

test("regional choice applies immediately, persists after reload and preserves row actions", async ({
  page,
}, info) => {
  await freeze(page);
  const state = await dateFixture(page);
  await page.goto(`/?inbox=${a}`);
  await expect(rowTime(page)).toHaveText("2:30 PM");
  await expect(rowTime(page, second)).toHaveText("12/04");
  await expect(rowTime(page, third)).toHaveText("12/05/2025");
  const select = await preferences(page);
  await expect(select).toBeEnabled();
  await select.selectOption("pt-BR");
  await expect(rowTime(page)).toHaveText("14:30");
  await expect(rowTime(page, second)).toHaveText("04/12");
  await expect(rowTime(page, third)).toHaveText("05/12/2025");
  await expect(select).toBeEnabled();
  await page.reload();
  await expect(rowTime(page)).toHaveText("14:30");
  await page.mouse.move(0, 0);
  await capture(page, `regional-dates-${info.project.name}`);
  const row = page.locator(`[data-thread-row="${firstThread}"]`);
  const before = await row.boundingBox();
  if (info.project.name === "desktop") {
    await row.hover();
    await expect(rowTime(page)).toHaveCSS("opacity", "0");
    await expect(row.getByRole("group")).toHaveCSS("opacity", "1");
  } else {
    await row.locator("[data-thread]").focus();
    await expect(rowTime(page)).toHaveCSS("opacity", "1");
    await expect(row.getByRole("group")).toHaveCount(0);
  }
  expect((await row.boundingBox())?.height).toBe(before?.height);
  expect(
    state.calls.some((call) => /\/message-(headers|content)/.test(call)),
  ).toBe(false);
  await page.mouse.move(0, 0);
  await page.evaluate(() => (document.activeElement as HTMLElement)?.blur());
  await preferences(page);
  await capture(page, `regional-format-${info.project.name}`);
});

test("Portuguese interface keeps the saved US format", async ({
  page,
}, info) => {
  await freeze(page);
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      url: process.env.APP_URL ?? "http://localhost:3100",
    },
  ]);
  await dateFixture(page);
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-theme", "dark"),
  );
  if (info.project.name === "mobile")
    await page.setViewportSize({ width: 320, height: 740 });
  await page.goto(`/?inbox=${a}`);
  await expect(rowTime(page)).toHaveText("2:30 PM");
  const select = await preferences(page, true);
  await expect(select).toHaveValue("en-US");
  await select.selectOption("pt-BR");
  await expect(rowTime(page)).toHaveText("14:30");
  await expect(page.locator("html")).toHaveAttribute("lang", "pt-BR");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await capture(page, `regional-format-pt-dark-${info.project.name}`);
});

test("failed saves restore the persisted format and failed loads can retry", async ({
  page,
}) => {
  await freeze(page);
  const state = await dateFixture(page);
  state.failLoad(true);
  await page.goto(`/?inbox=${a}`);
  const select = await preferences(page);
  await expect(
    page.locator(".regional-format").getByRole("alert"),
  ).toContainText("Could not load your regional format");
  await expect(select).toBeDisabled();
  state.failLoad(false);
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  await expect(select).toBeEnabled();
  state.failSave();
  await select.selectOption("pt-BR");
  await expect(rowTime(page)).toHaveText("14:30");
  await expect(select).toBeDisabled();
  // Wait for the PUT handler before releasing its deliberately failed response.
  await expect.poll(state.waiting).toBe(true);
  state.release();
  await expect(
    page.locator(".regional-format").getByRole("alert"),
  ).toContainText("Your previous format was restored");
  await expect(select).toHaveValue("en-US");
  await expect(rowTime(page)).toHaveText("2:30 PM");
});

test("local midnight and New Year update mounted rows without navigation or refetch", async ({
  page,
}) => {
  await freeze(page, "2026-12-31T23:59:58-03:00");
  const state = await dateFixture(page, "pt-BR");
  await page.route("**/threads?*", (route) =>
    route.fulfill({
      json: {
        items: [
          {
            ...threadSummary(a),
            last_activity_at: "2026-12-31T23:30:00-03:00",
          },
        ],
        total_threads: 1,
        list_revision: "1",
        history_state: "complete",
      },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  await expect(rowTime(page)).toHaveText("23:30");
  const url = page.url();
  const calls = state.calls.length;
  await page.clock.runFor(1500);
  await expect(rowTime(page)).toHaveText("31/12/2026");
  expect(page.url()).toBe(url);
  expect(state.calls.length).toBe(calls);
});

test("an ordinary local midnight switches time to day/month", async ({
  page,
}) => {
  await freeze(page, "2026-12-05T23:59:58-03:00");
  await dateFixture(page, "pt-BR");
  await page.goto(`/?inbox=${a}`);
  await expect(rowTime(page)).toHaveText("14:30");
  await page.clock.runFor(1500);
  await expect(rowTime(page)).toHaveText("05/12");
});

test("returning focus recomputes dates after a suspended clock", async ({
  page,
}) => {
  await freeze(page);
  await dateFixture(page, "pt-BR");
  await page.goto(`/?inbox=${a}`);
  await expect(rowTime(page)).toHaveText("14:30");
  await page.clock.setSystemTime(new Date("2027-01-01T12:00:00Z"));
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(rowTime(page)).toHaveText("05/12/2026");
  await page.clock.setSystemTime(new Date("2026-12-06T12:00:00Z"));
  await page.evaluate(() =>
    document.dispatchEvent(new Event("visibilitychange")),
  );
  await expect(rowTime(page)).toHaveText("05/12");
});

test("an account change during CSRF lookup cannot save the previous user's preference", async ({
  page,
}) => {
  await freeze(page);
  await dateFixture(page);
  await page.goto(`/?inbox=${a}`);
  const select = await preferences(page);
  await expect(select).toBeEnabled();
  let writes = 0;
  page.on("request", (request) => {
    if (
      request.url().endsWith("/auth/preferences") &&
      request.method() === "PUT"
    )
      writes++;
  });
  await page.route("**/auth/context", (route) =>
    route.fulfill({
      json: {
        initialized: true,
        user: {
          id: "40000000-0000-4000-8000-000000000002",
          name: "Another user",
          email: "other@example.test",
          role: "member",
          active: true,
          created_at: dates[0],
        },
        csrf_token: "fixture-csrf",
        mfa: { state: "ready", enabled: false, required: false },
      },
    }),
  );
  await select.selectOption("pt-BR");
  await expect(
    page.locator(".regional-format").getByRole("alert"),
  ).toContainText("Your previous format was restored");
  await expect(select).toHaveValue("en-US");
  expect(writes).toBe(0);
});
