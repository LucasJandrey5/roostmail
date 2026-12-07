import { expect, test, type Page } from "@playwright/test";
import { fixture, capture, now, cid } from "./mail-fixture";

async function connections(
  page: Page,
  { empty = false, fail = false, member = false } = {},
) {
  await fixture(page, { empty: true, member });
  let items = empty
    ? []
    : [
        {
          id: cid,
          provider: "resend",
          name: "Notice sender",
          fingerprint: "synthetic123",
          generation: 1,
          status: "connected",
          last_checked_at: now,
          error_code: "",
          created_at: now,
        },
      ];
  const writes: unknown[] = [];
  await page.route("**/api/v1/admin/connections**", async (route) => {
    const request = route.request(),
      path = new URL(request.url()).pathname;
    if (request.method() === "GET")
      return route.fulfill({ json: { items, configured: true } });
    expect(request.headers()["x-csrf-token"]).toBe("fixture-csrf");
    const body = request.postDataJSON();
    writes.push(body);
    if (path.endsWith("/check")) return route.fulfill({ status: 204 });
    if (path.endsWith("/disconnect")) {
      expect(body.password).toBe("synthetic password");
      items = items.map((i) => ({
        ...i,
        status: "disconnected",
        fingerprint: "",
      }));
      return route.fulfill({ status: 204 });
    }
    if (fail)
      return route.fulfill({
        status: 400,
        json: {
          code: "provider_credentials",
          message: "Provider details must not be displayed",
        },
      });
    expect(body.provider).toBe("resend");
    items = [
      {
        ...items[0],
        id: cid,
        provider: "resend",
        name: body.name,
        fingerprint: "synthetic123",
        generation: 1,
        status: "connected",
        last_checked_at: now,
        error_code: "",
        created_at: now,
      },
    ];
    return route.fulfill({ json: items[0] });
  });
  return writes;
}
test("connections retain Resend notice credential management", async ({
  page,
}, info) => {
  const writes = await connections(page, { empty: true });
  await page.goto("/settings/connections");
  await expect(
    page.getByRole("heading", { name: "Connections", exact: true }),
  ).toBeVisible();
  await expect(page.getByText("No credentials saved.")).toBeVisible();
  await expect(
    page.getByRole("button", { name: /Import|Create inbox|Sync history/ }),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "Add connection" }).click();
  await page
    .getByRole("combobox", { name: "Provider", exact: true })
    .selectOption("resend");
  await page.getByLabel("Connection name").fill("Notice sender");
  await page
    .getByLabel("Resend API key", { exact: true })
    .fill("re_synthetic_browser_key");
  await page
    .getByRole("button", { name: "Save credentials", exact: true })
    .click();
  await expect(page.getByRole("status")).toContainText("Credentials saved");
  await expect(
    page.getByRole("heading", { name: "Notice sender" }),
  ).toBeVisible();
  expect(writes).toHaveLength(1);
  expect(
    await page.evaluate(() =>
      JSON.stringify({ ...localStorage, ...sessionStorage }),
    ),
  ).not.toContain("re_synthetic_browser_key");
  await capture(page, `connection-foundation-${info.project.name}`);
});
test("failed credential saves clear the key and expose localized recovery", async ({
  page,
}) => {
  await connections(page, { empty: true, fail: true });
  await page.goto("/settings/connections");
  await page.getByRole("button", { name: "Add connection" }).click();
  await page
    .getByRole("combobox", { name: "Provider", exact: true })
    .selectOption("resend");
  await page.getByLabel("Connection name").fill("Rejected");
  await page
    .getByLabel("Resend API key", { exact: true })
    .fill("re_synthetic_browser_key");
  await page
    .getByRole("button", { name: "Save credentials", exact: true })
    .click();
  await expect(page.getByRole("main").getByRole("alert")).toBeVisible();
  await expect(page.getByLabel("Resend API key", { exact: true })).toHaveValue(
    "",
  );
  await expect(
    page.getByText("Provider details must not be displayed"),
  ).toHaveCount(0);
});
test("replacement and disconnect keep current-password confirmation", async ({
  page,
}) => {
  const writes = await connections(page);
  await page.goto("/settings/connections");
  await page.getByRole("link", { name: "Notice sender", exact: true }).click();
  await page.getByRole("button", { name: "Manage", exact: true }).click();
  await page
    .getByLabel("Replacement API key (optional)")
    .fill("re_synthetic_replacement_key");
  await expect(
    page.getByLabel("Current password", { exact: false }),
  ).toHaveAttribute("required", "");
  await page
    .getByLabel("Current password", { exact: false })
    .fill("synthetic password");
  await page
    .getByRole("button", { name: "Save credentials", exact: true })
    .click();
  await expect(page.getByRole("status")).toContainText("Credentials saved");
  await page.getByRole("button", { name: "Manage", exact: true }).click();
  await page.getByRole("button", { name: "Disconnect", exact: true }).click();
  await expect(
    page.getByLabel("Current password", { exact: false }),
  ).toBeFocused();
  await page
    .getByLabel("Current password", { exact: false })
    .fill("synthetic password");
  await page.getByRole("button", { name: "Disconnect", exact: true }).click();
  await expect(page.getByRole("status")).toContainText(
    "Credentials disconnected",
  );
  expect(writes).toHaveLength(2);
});
test("Portuguese dark connection settings fit a narrow viewport", async ({
  page,
}, info) => {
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
  await page.setViewportSize({ width: 320, height: 800 });
  await connections(page);
  await page.goto("/settings/connections");
  await expect(
    page.getByRole("heading", { name: "Conexões", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Avisos de acesso", exact: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await capture(page, `connection-foundation-pt-dark-${info.project.name}`);
});
