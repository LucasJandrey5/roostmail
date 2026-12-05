import { expect, test } from "@playwright/test";

test("shows real foundation health and a responsive setup screen", async ({
  page,
}) => {
  await page.goto("/status");
  await expect(
    page.getByRole("heading", { name: "Set up your workspace." }),
  ).toBeVisible();
  await expect(page.getByRole("status")).toHaveText("All services connected", {
    timeout: 60_000,
  });
  await expect(page.locator("[data-service]")).toHaveCount(4);
  await expect(
    page.getByRole("button", { name: "Check connections" }),
  ).toBeEnabled();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
});

test("shows an unavailable dependency and recovers when checked again", async ({
  page,
}) => {
  await page.route("**/api/v1/health/ready", async (route) => {
    await route.fulfill({
      status: 503,
      contentType: "application/json",
      body: JSON.stringify({
        status: "unavailable",
        checks: { postgresql: "ok", redis: "unavailable", worker: "ok" },
      }),
    });
  });
  await page.goto("/status");
  await expect(page.getByRole("status")).toHaveText(
    "A connection needs attention",
  );
  await expect(page.locator('[data-service="redis"]')).toContainText(
    "Unavailable",
  );
  await expect(page.locator('[data-service="postgresql"]')).toContainText(
    "Connected",
  );
  await page.unroute("**/api/v1/health/ready");
  await page.getByRole("button", { name: "Check connections" }).click();
  await expect(page.getByRole("status")).toHaveText("All services connected");
});

test("handles an unreachable API without claiming a successful connection", async ({
  page,
}) => {
  await page.route("**/api/v1/health/ready", (route) => route.abort());
  await page.goto("/status");
  await expect(page.getByRole("main").getByRole("alert")).toBeVisible();
  await expect(page.getByRole("status")).toHaveText(
    "A connection needs attention",
  );
  await expect(page.locator('[data-service="application"]')).toContainText(
    "Unavailable",
  );
});

test("follows system appearance and keeps an explicit theme after reload", async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/status");
  const light = page.getByRole("button", { name: "Light theme" });
  const dark = page.getByRole("button", { name: "Dark theme" });
  await expect(dark).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("body")).toHaveCSS(
    "background-color",
    "rgb(23, 23, 23)",
  );
  await light.click();
  await expect(light).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("body")).toHaveCSS(
    "background-color",
    "rgb(247, 247, 247)",
  );
  await page.reload();
  await expect(light).toHaveAttribute("aria-pressed", "true");
  await dark.focus();
  await page.keyboard.press("Space");
  await expect(dark).toHaveAttribute("aria-pressed", "true");
  await page.emulateMedia({ colorScheme: "light" });
  await expect(page.locator("body")).toHaveCSS(
    "background-color",
    "rgb(23, 23, 23)",
  );
});

test("switches appearance when browser storage is unavailable", async ({
  page,
}) => {
  await page.addInitScript(() => {
    for (const method of ["getItem", "setItem"]) {
      Object.defineProperty(Storage.prototype, method, {
        value: () => {
          throw new Error("Storage is unavailable");
        },
      });
    }
  });
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/status");
  await expect(
    page.getByRole("button", { name: "Light theme" }),
  ).toHaveAttribute("aria-pressed", "true");
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(
    page.getByRole("button", { name: "Dark theme" }),
  ).toHaveAttribute("aria-pressed", "true");
  await page.getByRole("button", { name: "Light theme" }).click();
  await expect(page.locator("body")).toHaveCSS(
    "background-color",
    "rgb(247, 247, 247)",
  );
  await expect(page.getByRole("status")).toHaveText("All services connected");
});
