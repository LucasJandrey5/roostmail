import {
  test,
  expect,
  type Page,
  type Locator,
  type Route,
} from "@playwright/test";
import { a, b, c, fixture, now, firstThread } from "./mail-fixture";

async function setup(page: Page, member = false) {
  const base = await fixture(page, {
    member,
    unreadCounts: { [a]: 3, [b]: 5 },
  });
  const boxes = [a, b, c].map((id, index) => ({
    id,
    name: ["Customer support", "Billing", "Operations"][index],
    address: [
      "support@example.test",
      "billing@example.test",
      "operations@example.test",
    ][index],
    active: true,
    can_send: !member,
    color: index === 2 ? "violet" : "neutral",
    created_at: now,
    updated_at: now,
  }));
  let saved = boxes;
  let failure = false;
  const saves: { items: { inbox_id: string; color: string }[] }[] = [];
  async function list(route: Route) {
    const cursor = new URL(route.request().url()).searchParams.get("cursor");
    const index = cursor ? saved.findIndex((box) => box.id === cursor) + 1 : 0;
    return route.fulfill({
      json: {
        items: saved.slice(index, index + 2),
        ...(index + 2 < saved.length
          ? { next_cursor: saved[index + 1].id }
          : {}),
      },
    });
  }
  await page.route("**/api/v1/inboxes", list);
  await page.route("**/api/v1/inboxes?*", list);
  await page.route("**/api/v1/inboxes/navigation", async (route) => {
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    const input = route.request().postDataJSON();
    saves.push(input);
    if (failure)
      return route.fulfill({
        status: 503,
        json: { code: "service_unavailable", message: "Unavailable" },
      });
    saved = input.items.map((item: { inbox_id: string; color: string }) => ({
      ...boxes.find((box) => box.id === item.inbox_id)!,
      color: item.color,
    }));
    return route.fulfill({ status: 204 });
  });
  return {
    ...base,
    saves,
    fail: (value: boolean) => {
      failure = value;
    },
  };
}

async function rail(page: Page, mobile: boolean, pt = false) {
  if (mobile)
    await page
      .getByRole("button", {
        name: pt ? "Abrir contas e pastas" : "Open accounts and folders",
      })
      .click();
  const rail = page.getByRole("navigation", {
    name: pt ? "Contas" : "Accounts",
    exact: true,
  });
  await expect(rail.locator("[data-inbox-id]")).toHaveCount(2);
  return rail;
}

async function openColors(
  page: Page,
  rail: Locator,
  mobile: boolean,
  name = "Customer support",
  pt = false,
) {
  const circle = rail.locator(`[data-inbox-id="${a}"]`);
  if (mobile) {
    const bounds = await circle.boundingBox();
    if (!bounds) throw new Error("Circle missing");
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchStart",
      touchPoints: [
        { x: bounds.x + bounds.width / 2, y: bounds.y + bounds.height / 2 },
      ],
    });
    await expect(
      page.getByRole("button", {
        name: `${pt ? "Personalizar" : "Customize"} ${name}`,
        exact: true,
      }),
    ).toBeVisible();
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchEnd",
      touchPoints: [],
    });
  } else await circle.hover();
  const trigger = page.getByRole("button", {
    name: `${pt ? "Personalizar" : "Customize"} ${name}`,
    exact: true,
  });
  await expect(trigger).toBeVisible();
  await trigger.click();
  const picker = page.getByRole("dialog", {
    name: `${pt ? "Personalizar" : "Customize"} ${name}`,
    exact: true,
  });
  await expect(picker).toBeVisible();
  return picker;
}

test("drag the actual sidebar circles; persist without navigating or losing unread badges", async ({
  page,
}, info) => {
  const state = await setup(page);
  const mobile = info.project.name === "mobile";
  await page.goto(`/?inbox=${a}${mobile ? "" : `&thread=${firstThread}`}`);
  if (!mobile) {
    await expect(page.locator("[data-body]")).toBeVisible();
    await page
      .locator("[data-body]")
      .evaluate((node) => ((node as HTMLElement).dataset.retained = "yes"));
  }
  const sidebar = await rail(page, mobile);
  const url = page.url();
  const source = await sidebar.locator(`[data-inbox-id="${b}"]`).boundingBox();
  const target = await sidebar.locator(`[data-inbox-id="${a}"]`).boundingBox();
  if (!source || !target) throw new Error("Circles missing");
  if (mobile) {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchStart",
      touchPoints: [
        { x: source.x + source.width / 2, y: source.y + source.height / 2 },
      ],
    });
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchMove",
      touchPoints: [
        { x: target.x + target.width / 2, y: target.y + target.height / 2 },
      ],
    });
    await expect(sidebar.locator("[data-inbox-id]").first()).toHaveAttribute(
      "data-inbox-id",
      b,
    );
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchEnd",
      touchPoints: [],
    });
  } else {
    await page.mouse.move(
      source.x + source.width / 2,
      source.y + source.height / 2,
    );
    await page.mouse.down();
    await page.mouse.move(
      target.x + target.width / 2,
      target.y + target.height / 2,
      { steps: 10 },
    );
    await expect(sidebar.locator("[data-inbox-id]").first()).toHaveAttribute(
      "data-inbox-id",
      b,
    );
    await page.mouse.up();
  }
  await expect.poll(() => state.saves.length).toBe(1);
  await expect(sidebar).toHaveAttribute("aria-busy", "false");
  expect(state.saves[0].items).toEqual([
    { inbox_id: b, color: "neutral" },
    { inbox_id: a, color: "neutral" },
    { inbox_id: c, color: "violet" },
  ]);
  expect(page.url()).toBe(url);
  await expect(
    sidebar.locator(`[data-inbox-id="${a}"] [data-unread-count="3"]`),
  ).toBeVisible();
  if (!mobile)
    await expect(page.locator("[data-body]")).toHaveAttribute(
      "data-retained",
      "yes",
    );
  await page
    .getByRole("button", { name: "More accounts", exact: true })
    .click();
  await expect(
    sidebar.locator(`[data-inbox-id="${c}"] [data-color="violet"]`),
  ).toBeVisible();
  await page.reload();
  const reloaded = await rail(page, mobile);
  await expect(reloaded.locator("[data-inbox-id]").first()).toHaveAttribute(
    "data-inbox-id",
    b,
  );
});

test("hover or hold exposes the color button next to the circle; selection saves automatically", async ({
  page,
}, info) => {
  const state = await setup(page, true);
  const mobile = info.project.name === "mobile";
  await page.goto(`/?inbox=${a}`);
  const sidebar = await rail(page, mobile);
  await expect(
    page.getByRole("button", {
      name: "Customize Customer support",
      exact: true,
    }),
  ).not.toBeVisible();
  const picker = await openColors(page, sidebar, mobile);
  await expect(picker.getByRole("button")).toHaveCount(9);
  await page.screenshot({ path: info.outputPath("sidebar-palette.png") });
  await picker.getByRole("button", { name: "Blue", exact: true }).click();
  await expect(
    sidebar.locator(`[data-inbox-id="${a}"] [data-color="blue"]`),
  ).toBeVisible();
  await expect.poll(() => state.saves.length).toBe(1);
  expect(state.saves[0].items.at(-1)).toEqual({ inbox_id: c, color: "violet" });
  await expect(sidebar.locator(`[data-inbox-id="${a}"]`)).toHaveAttribute(
    "aria-current",
    "page",
  );
  await page.reload();
  const reloaded = await rail(page, mobile);
  await expect(
    reloaded.locator(`[data-inbox-id="${a}"] [data-color="blue"]`),
  ).toBeVisible();
});

test("keyboard reorder and position selection offer alternatives without dots or arrow buttons", async ({
  page,
}, info) => {
  const state = await setup(page);
  const mobile = info.project.name === "mobile";
  await page.goto(`/?inbox=${a}`);
  const sidebar = await rail(page, mobile);
  const circle = sidebar.locator(`[data-inbox-id="${a}"]`);
  await circle.focus();
  await page.keyboard.press("Alt+ArrowDown");
  await expect(sidebar.locator("[data-inbox-id]").first()).toHaveAttribute(
    "data-inbox-id",
    b,
  );
  await expect(sidebar).toHaveAttribute("aria-busy", "false");
  await expect(circle).toBeFocused();
  const picker = await openColors(page, sidebar, mobile);
  await picker
    .getByRole("combobox", { name: "Position in the sidebar" })
    .selectOption(b);
  await expect(sidebar.locator("[data-inbox-id]").first()).toHaveAttribute(
    "data-inbox-id",
    a,
  );
  await expect.poll(() => state.saves.length).toBe(2);
  await expect(sidebar.locator("svg.lucide-grip-vertical")).toHaveCount(0);
});

test("failed inline save restores the circle and can retry without changing inbox", async ({
  page,
}, info) => {
  const state = await setup(page);
  const mobile = info.project.name === "mobile";
  await page.goto(`/?inbox=${a}`);
  const sidebar = await rail(page, mobile);
  const url = page.url();
  const picker = await openColors(page, sidebar, mobile);
  state.fail(true);
  await picker.getByRole("button", { name: "Green", exact: true }).click();
  const failure = page
    .getByRole("alert")
    .filter({ hasText: "could not be saved" });
  await expect(failure).toBeVisible();
  await expect(
    sidebar.locator(`[data-inbox-id="${a}"] [data-color="neutral"]`),
  ).toBeVisible();
  state.fail(false);
  await failure.getByRole("button", { name: "Try again" }).click();
  await expect(
    sidebar.locator(`[data-inbox-id="${a}"] [data-color="green"]`),
  ).toBeVisible();
  await expect(failure).not.toBeVisible();
  expect(page.url()).toBe(url);
});

test("Escape cancels a sidebar drag before saving", async ({ page }, info) => {
  test.skip(
    info.project.name === "mobile",
    "Desktop keyboard cancellation; touch drag is covered separately.",
  );
  const state = await setup(page);
  await page.goto(`/?inbox=${a}`);
  const sidebar = await rail(page, false);
  const first = await sidebar.locator(`[data-inbox-id="${a}"]`).boundingBox();
  const second = await sidebar.locator(`[data-inbox-id="${b}"]`).boundingBox();
  if (!first || !second) throw new Error("Circles missing");
  await page.mouse.move(second.x + 22, second.y + 22);
  await page.mouse.down();
  await page.mouse.move(first.x + 22, first.y + 22, { steps: 10 });
  await expect(sidebar.locator("[data-inbox-id]").first()).toHaveAttribute(
    "data-inbox-id",
    b,
  );
  await page.keyboard.press("Escape");
  await page.mouse.up();
  await expect(sidebar.locator("[data-inbox-id]").first()).toHaveAttribute(
    "data-inbox-id",
    a,
  );
  expect(state.saves).toHaveLength(0);
});

test("Portuguese dark sidebar palette fits the viewport", async ({
  page,
}, info) => {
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
  await setup(page);
  await page.goto(`/?inbox=${a}`);
  const sidebar = await rail(page, info.project.name === "mobile", true);
  const picker = await openColors(
    page,
    sidebar,
    info.project.name === "mobile",
    "Customer support",
    true,
  );
  await expect(picker).toBeInViewport();
  await expect(
    picker.getByRole("button", { name: "Cinza-azulado", exact: true }),
  ).toBeInViewport();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth,
    ),
  ).toBe(false);
  await page.screenshot({
    path: info.outputPath("sidebar-palette-pt-dark.png"),
  });
});
