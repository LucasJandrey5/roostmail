import { expect, test, type Page } from "@playwright/test";
import { fixture, capture, a, b, cid, now } from "./mail-fixture";

async function connections(page: Page, fail = false) {
  const data = await fixture(page);
  let failing = fail;
  await page.route("**/api/v1/admin/connections**", (route) => {
    if (failing)
      return route.fulfill({
        status: 503,
        json: { code: "unavailable", message: "Unavailable" },
      });
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/hostinger")) {
      const first = path.includes(cid);
      return route.fulfill({
        json: {
          discovered_at: now,
          issues: [],
          poll_interval_seconds: 60,
          mailboxes: [
            {
              source_id: first ? a : b,
              inbox_id: first ? a : b,
              address: first ? "support@example.test" : "billing@example.test",
              history: "complete",
              receiving: "ready",
              sending: "pending",
              available: true,
              receiving_mode: "polling",
              processed: 2,
              total: 2,
            },
          ],
        },
      });
    }
    return route.fulfill({
      json: {
        configured: true,
        items: [cid, b].map((id, index) => ({
          id,
          provider: "hostinger",
          name: index ? "Second connection" : "Primary connection",
          fingerprint: "synthetic123",
          generation: 1,
          status: "connected",
          last_checked_at: now,
          error_code: "",
          created_at: now,
        })),
      },
    });
  });
  return {
    ...data,
    recover: () => {
      failing = false;
    },
  };
}

test("settings shows connections and existing mailbox links open their own details", async ({
  page,
}) => {
  await connections(page);
  await page.goto("/settings?source=retained");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Connections",
  );
  await expect(
    page.getByRole("button", { name: /Customer support support@example.test/ }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("heading", { name: "Inboxes", exact: true }),
  ).toHaveCount(0);
  await capture(page, `connection-only-${test.info().project.name}`);
  for (const [id, inboxId, connection, address, title] of [
    [cid, a, "Primary connection", "support@example.test", "Customer support"],
    [b, b, "Second connection", "billing@example.test", "Billing"],
  ]) {
    await page.getByRole("link", { name: connection, exact: true }).click();
    const box = page.getByRole("article", { name: address, exact: true });
    const link = box.getByRole("link", { name: address, exact: true });
    await expect(link).toHaveAttribute(
      "href",
      `/settings?source=retained&connection=${id}&inbox=${inboxId}`,
    );
    await box.getByRole("button", { name: "Details", exact: true }).click();
    await expect(page).toHaveURL(`/settings?source=retained&connection=${id}`);
    await expect(
      box.getByRole("button", { name: "Details", exact: true }),
    ).toHaveAttribute("aria-expanded", "true");
    await capture(page, `mailbox-link-${id}-${test.info().project.name}`);
    await link.focus();
    await link.press("Enter");
    await expect(
      page.getByRole("heading", { name: title, exact: true }),
    ).toBeFocused();
    await expect(
      page.getByRole("button", { name: "Access", exact: true }),
    ).toBeVisible();
    await page
      .getByRole("button", { name: "Back to connection", exact: true })
      .click();
    await expect(
      page.getByRole("heading", { name: connection, exact: true }),
    ).toBeFocused();
    await expect(link).toBeVisible();
    await page
      .getByRole("link", { name: "Back to inboxes", exact: true })
      .click();
    await expect(
      page.getByRole("link", { name: connection, exact: true }),
    ).toBeFocused();
  }
});

test("connection loading failure offers retry without the duplicate inbox list", async ({
  page,
}) => {
  const data = await connections(page, true);
  await page.goto("/settings");
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(
    page.getByRole("button", { name: /Customer support support@example.test/ }),
  ).toHaveCount(0);
  data.recover();
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await expect(
    page.getByRole("link", { name: "Primary connection", exact: true }),
  ).toBeVisible();
});

test("members retain assigned inbox navigation without provider administration", async ({
  page,
}) => {
  const data = await fixture(page, { member: true });
  await page.goto(`/settings?connection=${cid}`);
  await expect(
    page.getByRole("heading", { name: "My inboxes.", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: /Customer support support@example.test/ }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Add connection", exact: true }),
  ).toHaveCount(0);
  expect(data.calls.some((call) => call.includes("/admin/connections"))).toBe(
    false,
  );
});

test("Portuguese dark mailbox links and details fit 320px", async ({
  page,
}) => {
  await connections(page);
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
  await page.setViewportSize({ width: 320, height: 740 });
  await page.goto(`/settings?connection=${cid}`);
  const link = page.getByRole("link", {
    name: "support@example.test",
    exact: true,
  });
  await expect(link).toBeVisible();
  await capture(page, `mailbox-link-pt-dark-${test.info().project.name}`);
  await link.click();
  await expect(
    page.getByRole("heading", { name: "Customer support", exact: true }),
  ).toBeFocused();
  await expect(
    page.getByRole("button", { name: "Voltar para conexão", exact: true }),
  ).toBeVisible();
  await capture(page, `mailbox-detail-pt-dark-${test.info().project.name}`);
});
