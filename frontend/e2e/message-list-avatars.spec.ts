import { test, expect, type Page } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import {
  a,
  b,
  firstThread,
  fixture,
  threadSummary,
  now,
  chooseAccount,
  openPreferences,
} from "./mail-fixture";

const messageID = (n: number) =>
  `60000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const threadID = (n: number) =>
  `50000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
const png = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLbtAAAAABJRU5ErkJggg==",
  "base64",
);
const rows = (count: number) =>
  Array.from({ length: count }, (_, i) => ({
    ...threadSummary(a, threadID(i + 1)),
    latest_message_id: messageID(i + 1),
    latest_sender:
      i === 0
        ? "Mail Delivery System <mail-daemon@bounce.mail.example.org>"
        : `Alex Morgan <alex${i}@example.org>`,
    favorite_message_id: messageID(99),
  }));

async function list(page: Page, count = 4) {
  const shell = await fixture(page);
  await page.route("**/threads?*", (route) => {
    const inbox = new URL(route.request().url()).pathname.split("/")[4];
    return route.fulfill({
      json: {
        items: inbox === a ? rows(count) : [threadSummary(inbox)],
        list_revision: "1",
        total_threads: inbox === a ? count : 1,
      },
    });
  });
  return shell;
}

test("lateral logos keep row geometry and never load message bodies", async ({
  page,
}) => {
  const shell = await list(page);
  let release!: () => void;
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  const requests: string[] = [];
  await page.route("**/sender-avatar", async (route) => {
    requests.push(route.request().url());
    await hold;
    await route.fulfill({ contentType: "image/png", body: png });
  });
  await page.goto(`/?inbox=${a}`);
  const row = page.locator(`[data-thread="${firstThread}"]`);
  const avatar = row.locator("[data-list-sender-avatar]");
  await expect(avatar).toHaveText("MS");
  const before = await row.boundingBox();
  expect((await avatar.boundingBox())?.width).toBe(28);
  expect(await avatar.getAttribute("aria-hidden")).toBe("true");
  release();
  await expect(avatar.locator("img")).toHaveAttribute("src", /^blob:/);
  expect(await row.boundingBox()).toEqual(before);
  expect(
    requests.some((url) =>
      url.endsWith(`/messages/${messageID(1)}/sender-avatar`),
    ),
  ).toBeTruthy();
  expect(requests.some((url) => url.includes(messageID(99)))).toBeFalsy();
  expect(
    shell.calls.some((call) => /\/(messages|message-headers)/.test(call)),
  ).toBeFalsy();
  const entry = row.locator("..");
  await entry.getByRole("checkbox").check();
  await expect(row).not.toHaveAttribute("aria-current", "true");
});

test("visible list requests are bounded and scrolling loads the next senders", async ({
  page,
}) => {
  await list(page, 50);
  const seen = new Set<string>();
  let active = 0,
    peak = 0;
  let release!: () => void;
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/sender-avatar", async (route) => {
    seen.add(route.request().url());
    active++;
    peak = Math.max(peak, active);
    await hold;
    active--;
    await route.fulfill({ status: 204 }).catch(() => {});
  });
  await page.goto(`/?inbox=${a}`);
  await expect.poll(() => seen.size).toBe(4);
  expect(peak).toBeLessThanOrEqual(4);
  expect([...seen].some((url) => url.includes(messageID(50)))).toBeFalsy();
  release();
  const last = page.locator(`[data-thread="${threadID(50)}"]`);
  await last.scrollIntoViewIfNeeded();
  await expect
    .poll(() => [...seen].some((url) => url.includes(messageID(50))))
    .toBeTruthy();
  expect(peak).toBeLessThanOrEqual(4);
});

test("missing or malformed message IDs retain initials without requests", async ({
  page,
}) => {
  await fixture(page);
  await page.route("**/threads?*", (route) =>
    route.fulfill({
      json: {
        items: [
          threadSummary(),
          {
            ...threadSummary(a, threadID(2)),
            latest_message_id: "https://external.example.org/avatar",
          },
        ],
        list_revision: "1",
      },
    }),
  );
  const requests: string[] = [];
  page.on("request", (request) => {
    if (
      request.url().includes("sender-avatar") ||
      request.url().includes("external.example.org")
    )
      requests.push(request.url());
  });
  await page.goto(`/?inbox=${a}`);
  await expect(page.locator("[data-list-sender-avatar]")).toHaveCount(2);
  await expect(page.locator("[data-list-sender-avatar]").first()).toHaveText(
    "AM",
  );
  expect(requests).toEqual([]);
});

test("search avatars use the matched message and sender", async ({ page }) => {
  await list(page);
  const requested: string[] = [];
  await page.route("**/sender-avatar", (route) => {
    requested.push(route.request().url());
    return route.fulfill({ status: 204 });
  });
  await page.route("**/mail-search?*", (route) =>
    route.fulfill({
      json: {
        items: [
          {
            thread: rows(1)[0],
            message_id: messageID(12),
            subject: "Invoice",
            sender: "Billing Team <billing@example.org>",
            occurred_at: now,
            excerpt: "Invoice details",
            match: "exact",
          },
        ],
        history_state: "complete",
        pending_messages: 0,
        failed_messages: 0,
        backend: "postgresql",
      },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  await expect.poll(() => requested.length).toBe(4);
  requested.length = 0;
  await page
    .getByRole("searchbox", { name: "Search this inbox", exact: true })
    .fill("Invoice");
  await page
    .getByRole("searchbox", { name: "Search this inbox", exact: true })
    .press("Enter");
  await expect(page.locator("[data-list-sender-avatar]")).toHaveText("BT");
  await expect.poll(() => requested.length).toBeGreaterThan(0);
  expect(
    requested.every((url) =>
      url.endsWith(`/messages/${messageID(12)}/sender-avatar`),
    ),
  ).toBeTruthy();
});

test("denied logo access clears the private list", async ({ page }) => {
  await list(page);
  await page.route("**/sender-avatar", (route) =>
    route.fulfill({ status: 404 }),
  );
  await page.goto(`/?inbox=${a}`);
  await expect(page.locator("[data-thread]")).toHaveCount(0);
});

test("switching accounts cancels queued and obsolete images", async ({
  page,
}) => {
  await list(page, 20);
  let release!: () => void;
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  let calls = 0;
  await page.route("**/sender-avatar", async (route) => {
    calls++;
    await hold;
    await route
      .fulfill({ contentType: "image/png", body: png })
      .catch(() => {});
  });
  await page.goto(`/?inbox=${a}`);
  await expect.poll(() => calls).toBeGreaterThan(0);
  await chooseAccount(page, b);
  release();
  await expect(page).toHaveURL(new RegExp(b));
  await expect(page.locator("[data-list-sender-avatar] img")).toHaveCount(0);
});

test("lateral list stays compact in both layouts, themes and locales", async ({
  page,
}, info) => {
  await list(page);
  await page.route("**/sender-avatar", (route) =>
    route.fulfill({ contentType: "image/png", body: png }),
  );
  const mobile = info.project.name === "mobile";
  await page.setViewportSize(
    mobile ? { width: 320, height: 844 } : { width: 1440, height: 900 },
  );
  for (const locale of ["en", "pt-BR"]) {
    await page.context().addCookies([
      {
        name: "roostmail-locale",
        value: locale,
        url: "http://localhost:3100",
      },
    ]);
    await page.goto(`/?inbox=${a}`);
    for (const theme of ["light", "dark"]) {
      await openPreferences(page);
      await page
        .getByRole("switch", {
          name: locale === "en" ? "Dark theme" : "Tema escuro",
          exact: true,
        })
        .setChecked(theme === "dark");
      await page.keyboard.press("Escape");
      const avatar = page.locator("[data-list-sender-avatar]").first();
      await expect(avatar.locator("img")).toBeVisible();
      const row = page.locator("[data-thread]").first();
      expect(Math.round((await row.boundingBox())!.height)).toBeLessThanOrEqual(
        mobile ? 76 : 44,
      );
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBeTruthy();
      await mkdir("../.cache/list-avatar-implementation/captures", {
        recursive: true,
      });
      await page.screenshot({
        path: `../.cache/list-avatar-implementation/captures/${info.project.name}-${locale}-${theme}.png`,
      });
    }
  }
  if (!mobile) {
    await page.evaluate(() => {
      localStorage.setItem("roostmail-mail-layout", "split");
    });
    await page.reload();
    await expect(page.locator('[data-layout="split"]')).toBeVisible();
    expect(
      Math.round(
        (await page.locator("[data-thread]").first().boundingBox())!.height,
      ),
    ).toBeLessThanOrEqual(76);
    await page.screenshot({
      path: "../.cache/list-avatar-implementation/captures/split-desktop.png",
    });
    await page.setViewportSize({ width: 1100, height: 900 });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBeTruthy();
    const row = page.locator("[data-thread]").first();
    const bounds = await row.evaluate((el) => ({
      width: el.clientWidth,
      scroll: el.scrollWidth,
    }));
    expect(bounds.scroll).toBeLessThanOrEqual(bounds.width);
  }
});
