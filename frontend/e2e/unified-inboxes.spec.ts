import { expect, test, type Page } from "@playwright/test";
import { fixture, capture, cid, now } from "./mail-fixture";

async function unified(page: Page, fail = false) {
  const data = await fixture(page);
  let reads = 0;
  await page.route("**/api/v1/admin/connections", (route) => {
    reads++;
    return route.fulfill(
      fail
        ? {
            status: 503,
            json: { code: "unavailable", message: "Unavailable" },
          }
        : {
            json: {
              configured: true,
              items: [
                {
                  id: cid,
                  provider: "resend",
                  name: "Team notices",
                  fingerprint: "synthetic123",
                  generation: 1,
                  status: "connected",
                  last_checked_at: now,
                  error_code: "",
                  created_at: now,
                },
              ],
            },
          },
    );
  });
  return { ...data, reads: () => reads };
}

test("one settings entry contains connections and paged inboxes with independent detail navigation", async ({
  page,
}) => {
  const data = await unified(page);
  await page.goto("/settings?source=retained");
  const sections = page.getByRole("navigation", {
    name: "Workspace sections",
    exact: true,
  });
  await expect(
    sections.getByRole("button", { name: "Connections", exact: true }),
  ).toHaveCount(0);
  await expect(
    sections.getByRole("button", { name: "Inboxes", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Your inboxes.",
  );
  await expect(
    page.getByRole("link", { name: "Team notices", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: /Customer support support@example.test/ }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Create inbox", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Add connection", exact: true }),
  ).toBeVisible();
  await capture(page, `unified-inboxes-${test.info().project.name}`);
  await page
    .getByRole("button", { name: "Load more inboxes", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: /Operations operations@example.test/ }),
  ).toBeVisible();
  const reads = data.reads();
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect.poll(data.reads).toBeGreaterThan(reads);
  await page.getByRole("link", { name: "Team notices", exact: true }).click();
  await expect(page).toHaveURL(`/settings?source=retained&connection=${cid}`);
  await expect(
    page.getByRole("button", { name: "Create inbox", exact: true }),
  ).toHaveCount(0);
  await page
    .getByRole("link", { name: "Back to inboxes", exact: true })
    .click();
  await expect(
    page.getByRole("link", { name: "Team notices", exact: true }),
  ).toBeFocused();
  await expect(page).toHaveURL(`/settings?source=retained#connection-${cid}`);
});

test("connection failure leaves inbox access and retry usable", async ({
  page,
}) => {
  await unified(page, true);
  await page.goto("/settings");
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Try again", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: /Customer support support@example.test/ })
    .click();
  await expect(
    page.getByRole("heading", { name: "Customer support", exact: true }),
  ).toBeVisible();
});

test("members only see their assigned inboxes even with a connection deep link", async ({
  page,
}) => {
  const data = await fixture(page, { member: true });
  await page.goto(`/settings?connection=${cid}`);
  await expect(
    page.getByRole("heading", { name: "My inboxes.", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Add connection", exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("heading", { name: "Connections", exact: true }),
  ).toHaveCount(0);
  expect(data.calls.some((call) => call.includes("/admin/connections"))).toBe(
    false,
  );
});

test("unified Portuguese dark settings fit a 320px viewport", async ({
  page,
}) => {
  await unified(page);
  await page
    .context()
    .addCookies([
      {
        name: "roostmail-locale",
        value: "pt-BR",
        url: "http://localhost:3100",
      },
    ]);
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-theme", "dark"),
  );
  await page.setViewportSize({ width: 320, height: 740 });
  await page.goto("/settings");
  await expect(
    page.getByRole("heading", { name: "Suas caixas de entrada.", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Team notices", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: /Customer support support@example.test/ }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await capture(page, `unified-inboxes-pt-dark-${test.info().project.name}`);
});
