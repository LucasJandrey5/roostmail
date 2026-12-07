import { test, expect, type Page } from "@playwright/test";
import { a, b, c, fixture, now, firstThread } from "./mail-fixture";

async function setup(page: Page) {
  await fixture(page, { unreadCounts: { [a]: 3, [b]: 5 } });
  const boxes = [a, b, c].map((id, index) => ({
    id,
    name: ["Customer support", "Billing", "Operations"][index],
    address: [
      "support@example.test",
      "billing@example.test",
      "operations@example.test",
    ][index],
    active: true,
    can_send: true,
    created_at: now,
    updated_at: now,
    color: "neutral",
  }));
  let saved = boxes;
  let failSave = false;
  let failLoad = false;
  let denied = false;
  const saves: unknown[] = [];
  await page.route("**/api/v1/inboxes?*", list);
  await page.route("**/api/v1/inboxes", list);
  async function list(route: import("@playwright/test").Route) {
    if (failLoad)
      return route.fulfill({
        status: 503,
        json: { code: "service_unavailable", message: "Unavailable" },
      });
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
  await page.route("**/api/v1/inboxes/navigation", async (route) => {
    expect(route.request().method()).toBe("PUT");
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    saves.push(route.request().postDataJSON());
    if (denied)
      return route.fulfill({
        status: 404,
        json: { code: "inbox_not_found", message: "Unavailable" },
      });
    if (failSave)
      return route.fulfill({
        status: 503,
        json: { code: "service_unavailable", message: "Unavailable" },
      });
    const input = route.request().postDataJSON().items as {
      inbox_id: string;
      color: string;
    }[];
    saved = input.length
      ? input.map((item) => ({
          ...boxes.find((box) => box.id === item.inbox_id)!,
          color: item.color,
        }))
      : boxes;
    return route.fulfill({ status: 204 });
  });
  return {
    saves,
    failSave: (value: boolean) => {
      failSave = value;
    },
    failLoad: (value: boolean) => {
      failLoad = value;
    },
    deny: () => {
      denied = true;
    },
  };
}

async function open(page: Page, pt = false) {
  await page
    .getByRole("button", {
      name: pt ? "Preferências" : "Preferences",
      exact: true,
    })
    .click();
  await page
    .getByRole("button", {
      name: pt ? "Personalizar barra de caixas" : "Customize inbox bar",
    })
    .click();
  const dialog = page.getByRole("dialog", {
    name: pt ? "Sua barra de caixas" : "Your inbox bar",
  });
  await expect(dialog.locator("li")).toHaveCount(3);
  return dialog;
}

test("keyboard order and color persist across reload and include later pages", async ({
  page,
}, info) => {
  const state = await setup(page);
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  await expect(page.locator("[data-body]")).toBeVisible();
  await page.locator("[data-body]").evaluate((node) => {
    (node as HTMLElement).dataset.customizationMarker = "retained";
  });
  const dialog = await open(page);
  const handle = dialog.getByRole("button", {
    name: "Reorder Operations",
    exact: true,
  });
  await handle.focus();
  await page.keyboard.press("Space");
  await page.keyboard.press("Home");
  await page.keyboard.press("Space");
  await expect(dialog.locator("li").first()).toHaveAttribute(
    "data-inbox-row",
    c,
  );
  await dialog
    .getByRole("combobox", { name: "Color for Operations" })
    .selectOption("violet");
  await dialog
    .getByRole("combobox", { name: "Color for Customer support" })
    .selectOption("blue");
  await dialog.screenshot({ path: info.outputPath("editor.png") });
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog).not.toBeVisible();
  await expect(page.locator("[data-body]")).toHaveAttribute(
    "data-customization-marker",
    "retained",
  );
  expect(state.saves).toEqual([
    {
      items: [
        { inbox_id: c, color: "violet" },
        { inbox_id: a, color: "blue" },
        { inbox_id: b, color: "neutral" },
      ],
    },
  ]);
  if (info.project.name === "mobile") {
    await page.getByRole("button", { name: "Back to conversations" }).click();
    await page
      .getByRole("button", { name: "Open accounts and folders" })
      .click();
  }
  const rail = page.getByRole("navigation", { name: "Accounts" });
  await expect(
    rail.locator("button[data-nav-choice]").first(),
  ).toHaveAccessibleName(/Operations/);
  await expect(
    rail.locator('[aria-current="page"] [data-color="blue"]'),
  ).toBeVisible();
  await expect(
    rail.locator('[aria-current="page"] [data-unread-count="3"]'),
  ).toBeVisible();
  await page.reload();
  if (info.project.name === "mobile")
    await page
      .getByRole("button", { name: "Open accounts and folders" })
      .click();
  await expect(
    rail.locator("button[data-nav-choice]").first(),
  ).toHaveAccessibleName(/Operations/);
  await expect(
    rail.locator('button[data-nav-choice] [data-color="violet"]'),
  ).toBeVisible();
});

test("drag and drop reorders with a mouse or touch pointer without action buttons", async ({
  page,
}, info) => {
  await setup(page);
  await page.goto(`/?inbox=${a}`);
  const dialog = await open(page);
  const source = await dialog
    .getByRole("button", { name: "Reorder Operations" })
    .boundingBox();
  const target = await dialog
    .getByRole("button", { name: "Reorder Customer support" })
    .boundingBox();
  if (!source || !target) throw new Error("Missing drag handles");
  if (info.project.name === "mobile") {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchStart",
      touchPoints: [{ x: source.x + 22, y: source.y + 22 }],
    });
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchMove",
      touchPoints: [{ x: target.x + 22, y: target.y + 22 }],
    });
    await expect(dialog.locator("li").first()).toHaveAttribute(
      "data-inbox-row",
      c,
    );
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchEnd",
      touchPoints: [],
    });
  } else {
    await page.mouse.move(source.x + 22, source.y + 22);
    await page.mouse.down();
    await page.mouse.move(target.x + 22, target.y + 22, { steps: 12 });
    await expect(dialog.locator("li").first()).toHaveAttribute(
      "data-inbox-row",
      c,
    );
    await page.mouse.up();
  }
  await expect(
    dialog.getByRole("button", { name: /Move (up|down)/ }),
  ).toHaveCount(0);
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog).not.toBeVisible();
});

test("dragging a long list scrolls at its edge", async ({ page }, info) => {
  await setup(page);
  const boxes = Array.from({ length: 80 }, (_, index) => ({
    id: `40000000-0000-4000-8000-${String(index + 10).padStart(12, "0")}`,
    name: `Inbox ${index + 1}`,
    address: `box${index + 1}@example.test`,
    active: true,
    can_send: false,
    created_at: now,
    updated_at: now,
    color: "neutral",
  }));
  await page.route(/\/api\/v1\/inboxes(?:\?.*)?$/, (route) => {
    const cursor = new URL(route.request().url()).searchParams.get("cursor");
    const offset = cursor ? boxes.findIndex((box) => box.id === cursor) + 1 : 0;
    return route.fulfill({
      json: {
        items: boxes.slice(offset, offset + 50),
        ...(offset + 50 < boxes.length
          ? { next_cursor: boxes[offset + 49].id }
          : {}),
      },
    });
  });
  await page.goto(`/?inbox=${a}`);
  await page.getByRole("button", { name: "Preferences", exact: true }).click();
  await page.getByRole("button", { name: "Customize inbox bar" }).click();
  const dialog = page.getByRole("dialog", { name: "Your inbox bar" });
  await expect(dialog.locator("li")).toHaveCount(80);
  const source = await dialog
    .getByRole("button", { name: "Reorder Inbox 1", exact: true })
    .boundingBox();
  const bounds = await dialog
    .getByRole("list", { name: "Inbox order and colors" })
    .boundingBox();
  if (!source || !bounds) throw new Error("Missing scrollable list");
  if (info.project.name === "mobile") {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchStart",
      touchPoints: [{ x: source.x + 22, y: source.y + 22 }],
    });
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchMove",
      touchPoints: [{ x: source.x + 22, y: bounds.y + bounds.height - 8 }],
    });
    await expect
      .poll(() => dialog.locator("ol").evaluate((node) => node.scrollTop))
      .toBeGreaterThan(40);
    await cdp.send("Input.dispatchTouchEvent", {
      type: "touchEnd",
      touchPoints: [],
    });
  } else {
    await page.mouse.move(source.x + 22, source.y + 22);
    await page.mouse.down();
    await page.mouse.move(source.x + 22, bounds.y + bounds.height - 8, {
      steps: 8,
    });
    await expect
      .poll(() => dialog.locator("ol").evaluate((node) => node.scrollTop))
      .toBeGreaterThan(40);
    await page.mouse.up();
  }
  await dialog
    .getByRole("button", { name: "Cancel", exact: true })
    .last()
    .click();
  await expect(dialog).not.toBeVisible();
});

test("click-to-move, Escape undo and Cancel keep the saved rail intact", async ({
  page,
}) => {
  const state = await setup(page);
  await page.goto(`/?inbox=${a}`);
  const dialog = await open(page);
  await dialog.getByRole("button", { name: "Reorder Operations" }).click();
  await dialog
    .getByRole("button", { name: "Reorder Customer support" })
    .click();
  await expect(dialog.locator("li").first()).toHaveAttribute(
    "data-inbox-row",
    c,
  );
  const handle = dialog.getByRole("button", { name: "Reorder Operations" });
  await handle.focus();
  await page.keyboard.press("Space");
  await expect(handle).toHaveAttribute("aria-pressed", "true");
  await page.keyboard.press("End");
  await page.keyboard.press("Escape");
  await expect(dialog).toBeVisible();
  await expect(dialog.locator("li").first()).toHaveAttribute(
    "data-inbox-row",
    c,
  );
  await dialog
    .getByRole("combobox", { name: "Color for Operations" })
    .selectOption("green");
  await dialog
    .getByRole("button", { name: "Cancel", exact: true })
    .last()
    .click();
  await expect(dialog).not.toBeVisible();
  expect(state.saves).toHaveLength(0);
  await expect(
    page.getByRole("button", { name: "Preferences", exact: true }),
  ).toBeFocused();
});

test("failed save keeps edits for retry; restoring defaults is explicit", async ({
  page,
}) => {
  const state = await setup(page);
  await page.goto(`/?inbox=${a}`);
  let dialog = await open(page);
  await dialog
    .getByRole("combobox", { name: "Color for Operations" })
    .selectOption("rose");
  state.failSave(true);
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog.getByRole("alert")).toContainText("could not be saved");
  await expect(
    dialog.getByRole("combobox", { name: "Color for Operations" }),
  ).toHaveValue("rose");
  state.failSave(false);
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog).not.toBeVisible();
  dialog = await open(page);
  await dialog.getByRole("button", { name: "Restore defaults" }).click();
  await expect(
    dialog.getByRole("combobox", { name: "Color for Operations" }),
  ).toHaveValue("neutral");
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog).not.toBeVisible();
  expect(state.saves.at(-1)).toEqual({ items: [] });
});

test("load failure and revoked access block stale saves", async ({ page }) => {
  const state = await setup(page);
  await page.goto(`/?inbox=${a}`);
  await expect(
    page.getByRole("button", { name: "Preferences", exact: true }),
  ).toBeVisible();
  state.failLoad(true);
  await page.getByRole("button", { name: "Preferences", exact: true }).click();
  await page.getByRole("button", { name: "Customize inbox bar" }).click();
  const dialog = page.getByRole("dialog", { name: "Your inbox bar" });
  await expect(dialog.getByRole("alert")).toContainText("could not be loaded");
  await expect(
    dialog.getByRole("button", { name: "Save changes" }),
  ).toBeDisabled();
  state.failLoad(false);
  await dialog.getByRole("button", { name: "Reload inboxes" }).click();
  await expect(dialog.locator("li")).toHaveCount(3);
  await dialog
    .getByRole("combobox", { name: "Color for Operations" })
    .selectOption("orange");
  state.deny();
  await dialog.getByRole("button", { name: "Save changes" }).click();
  await expect(dialog.locator("li")).toHaveCount(0);
  await expect(dialog.getByRole("alert")).toContainText("access changed");
  await expect(
    dialog.getByRole("button", { name: "Save changes" }),
  ).toBeDisabled();
});

test("Portuguese dark appearance previews every color and fits narrow screens", async ({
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
  const dialog = await open(page, true);
  for (const color of [
    "neutral",
    "blue",
    "violet",
    "green",
    "amber",
    "rose",
    "teal",
    "orange",
    "slate",
  ]) {
    await dialog
      .getByRole("combobox", { name: "Cor de Operations" })
      .selectOption(color);
    await expect(
      dialog.locator(`[data-inbox-row="${c}"] [data-color="${color}"]`),
    ).toBeVisible();
    for (const theme of ["light", "dark"]) {
      await page.locator("html").evaluate((node, value) => {
        node.setAttribute("data-theme", value);
        node.style.colorScheme = value;
      }, theme);
      const ratio = await dialog
        .locator(`[data-inbox-row="${c}"] [data-color]`)
        .evaluate((node) => {
          const style = getComputedStyle(node);
          const luminance = (color: string) => {
            const values = color
              .match(/[\d.]+/g)!
              .slice(0, 3)
              .map(Number)
              .map((v) => {
                const n = v / 255;
                return n <= 0.04045 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4;
              });
            return values[0] * 0.2126 + values[1] * 0.7152 + values[2] * 0.0722;
          };
          const background = luminance(style.backgroundColor),
            foreground = luminance(style.color);
          return (
            (Math.max(background, foreground) + 0.05) /
            (Math.min(background, foreground) + 0.05)
          );
        });
      expect(ratio, `${color} in ${theme}`).toBeGreaterThanOrEqual(4.5);
    }
  }
  await dialog
    .getByRole("combobox", { name: "Cor de Operations" })
    .scrollIntoViewIfNeeded();
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth > window.innerWidth,
  );
  expect(overflow).toBe(false);
  await expect(
    dialog.getByRole("button", { name: "Salvar alterações" }),
  ).toBeInViewport();
  await dialog.screenshot({ path: info.outputPath("editor-pt-dark.png") });
});
