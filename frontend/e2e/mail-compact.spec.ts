import { test, expect } from "@playwright/test";
import {
  a,
  b,
  firstThread,
  fixture,
  message,
  threadSummary,
  headerPage,
  chooseAccount,
} from "./mail-fixture";

const id = (index: number) =>
  `60000000-0000-4000-8000-${String(index + 1).padStart(12, "0")}`;
const url = `/?inbox=${a}&thread=${firstThread}`;

async function compact(
  page: Parameters<typeof fixture>[0],
  count = 225,
  focus = 60,
) {
  await fixture(page, { member: true });
  const items = Array.from({ length: count }, (_, index) =>
    message({
      id: id(index),
      from: `Person ${index} <person${index}@example.test>`,
      is_read: index < focus,
      text: `Unique body ${index}`,
      occurred_at: new Date(Date.UTC(2026, 11, 1, 0, index)).toISOString(),
    }),
  );
  const headers: number[] = [],
    bodies: string[] = [],
    reads: string[] = [];
  let version = 1;
  await page.route("**/threads/*/message-headers?*", async (route) => {
    const request = new URL(route.request().url());
    const offset = request.searchParams.has("snapshot_token")
      ? Number(request.searchParams.get("offset"))
      : Math.floor(focus / 50) * 50;
    headers.push(offset);
    const response = headerPage(
      {
        thread: { ...threadSummary(), message_count: count },
        items,
        snapshot_token: "compact-snapshot",
        read_version: String(version),
      },
      new URL(`${request.origin}${request.pathname}?offset=${offset}`),
    );
    response.focus_id = request.searchParams.has("snapshot_token")
      ? ""
      : id(focus);
    return route.fulfill({ json: response });
  });
  await page.route("**/threads/*/messages/*?*", async (route) => {
    const request = new URL(route.request().url());
    expect(request.searchParams.get("snapshot_token")).toBe("compact-snapshot");
    const requested = request.pathname.split("/").at(-1)!;
    bodies.push(requested);
    return route.fulfill({ json: items.find((item) => item.id === requested) });
  });
  await page.route("**/threads/*/read-state", async (route) => {
    const input = route.request().postDataJSON();
    expect(input.expected_read_version).toBe(String(version));
    expect(input.snapshot_token).toBeUndefined();
    reads.push(...input.message_ids);
    version++;
    return route.fulfill({
      json: { thread: threadSummary(), read_version: String(version) },
    });
  });
  return { headers, bodies, reads, items };
}

test("compact chronology browses bounded header ranges and fetches only expanded bodies", async ({
  page,
}, info) => {
  const state = await compact(page);
  await page.goto(url);
  await expect(page.locator(`[data-body="${id(60)}"]`)).toBeVisible();
  await expect.poll(() => state.reads).toEqual([id(60)]);
  expect(state.headers[0]).toBe(50);
  expect([...new Set(state.bodies)]).toEqual([id(60)]);
  await expect(
    page.getByRole("button", { name: /Load (earlier|more) messages/ }),
  ).toHaveCount(0);
  const older = page.locator(`[data-message="${id(55)}"]`);
  await older.getByRole("button", { name: /Expand message/ }).click();
  await expect(
    older.getByText("Unique body 55", { exact: true }),
  ).toBeVisible();
  expect(state.bodies).toContain(id(55));
  expect(state.reads).not.toContain(id(55));
  // Jumping via ordinary scroll requests only the nearby metadata range.
  await page.locator('[data-header-range="0"]').scrollIntoViewIfNeeded();
  await expect(page.locator(`[data-message="${id(0)}"]`)).toBeAttached();
  expect(state.bodies).not.toContain(id(0));
  await page.locator('[data-header-range="200"]').scrollIntoViewIfNeeded();
  const latest = page.locator(`[data-message="${id(224)}"]`);
  await expect(latest).toBeAttached();
  await latest.locator("[data-body]").scrollIntoViewIfNeeded();
  await expect.poll(() => state.reads).toContain(id(224));
  expect(state.bodies).not.toContain(id(61));
  expect(await page.locator("[data-message]").count()).toBeLessThan(225);
  expect(await page.locator("iframe").count()).toBe(0);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: `/tmp/roostmail-compact-${info.project.name}-light.png`,
  });
  // Keyboard focus on an unmounted range reveals its headers without disappearing.
  const firstRange = page.locator('[data-header-range="0"]');
  await firstRange.focus();
  await expect(page.locator(`[data-message="${id(0)}"]`)).toBeAttached();
  await expect(firstRange).toBeFocused();
  await page.keyboard.press("Tab");
  expect(
    await firstRange.evaluate((element) =>
      element.contains(document.activeElement),
    ),
  ).toBe(true);
});

test("lazy bodies retry independently and obsolete body responses cannot reveal another inbox", async ({
  page,
}) => {
  const state = await compact(page, 8, 5);
  await page.goto(url);
  await expect(page.locator(`[data-body="${id(5)}"]`)).toBeVisible();
  const older = page.locator(`[data-message="${id(1)}"]`);
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  let attempts = 0;
  await page.route(`**/threads/*/messages/${id(1)}?*`, async (route) => {
    attempts++;
    if (attempts === 1)
      return route.fulfill({
        status: 503,
        json: { code: "service_unavailable", message: "Private failure" },
      });
    await held;
    await route.fulfill({ json: state.items[1] }).catch(() => {});
  });
  await older.getByRole("button", { name: /Expand message/ }).click();
  await older.getByRole("button", { name: "Try again", exact: true }).click();
  await expect.poll(() => attempts).toBe(2);
  await page.getByRole("button", { name: "Back to conversations" }).click();
  await chooseAccount(page, b);
  release();
  await expect(
    page.getByRole("button", { name: /Billing question 1 / }),
  ).toBeVisible();
  await expect(page.getByText("Unique body 1", { exact: true })).toHaveCount(0);
  expect(state.reads).not.toContain(id(1));
  expect(new URL(page.url()).searchParams.get("inbox")).toBe(b);
});

test("compact headers and quoted content fit Portuguese dark reading at 320px", async ({
  page,
}, info) => {
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      domain: "localhost",
      path: "/",
    },
  ]);
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-theme", "dark"),
  );
  await compact(page, 8, 5);
  await page.setViewportSize({ width: 320, height: 800 });
  await page.goto(url);
  await expect(page.locator(`[data-body="${id(5)}"]`)).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await expect(
    page.getByRole("button", { name: /Carregar mensagens anteriores/ }),
  ).toHaveCount(0);
  await page.screenshot({
    path: `/tmp/roostmail-compact-${info.project.name}-dark320.png`,
  });
});
