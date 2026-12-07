import { test, expect } from "@playwright/test";
import { a, fixture, now } from "./mail-fixture";

const item = {
  id: "60000000-0000-4000-8000-000000000001",
  inbox_id: a,
  subject: "Unusual message",
  from: "Sender <sender@example.test>",
  occurred_at: now,
  size_bytes: 29000000,
  state: "unavailable",
  reason: "message_too_large",
};

test("retains failed observations and removes them after committed recovery", async ({
  page,
}) => {
  await page.clock.install();
  await fixture(page, { member: true });
  let recovered = false;
  await page.route("**/mail-capture?*", (route) =>
    route.fulfill({
      json: {
        items: recovered ? [] : [item],
        total: recovered ? 0 : 1,
        revision: recovered ? "2" : "1",
      },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  const pending = page.getByRole("region", {
    name: "Mail awaiting content",
    exact: true,
  });
  await expect(pending.getByText(item.subject)).toBeVisible();
  await pending.locator("summary").focus();
  await page.keyboard.press("Enter");
  await expect(
    pending.getByText(/original exceeds the supported size/),
  ).toBeVisible();
  recovered = true;
  await page.clock.fastForward(16000);
  await expect(pending).toHaveCount(0);
  await expect(
    page.getByText("Delivery schedule for next week", { exact: true }).first(),
  ).toBeVisible();
});

test("capture pages recover from stale state and clear denied private content", async ({
  page,
}) => {
  await page.clock.install();
  await fixture(page, { member: true });
  let denied = false;
  await page.route("**/mail-capture?*", (route) => {
    if (denied)
      return route.fulfill({
        status: 403,
        json: { code: "forbidden", message: "Forbidden" },
      });
    if (new URL(route.request().url()).searchParams.has("cursor"))
      return route.fulfill({
        status: 409,
        json: { code: "mail_cursor_stale", message: "Changed" },
      });
    return route.fulfill({
      json: {
        items: [item],
        total: 26,
        revision: "1",
        next_cursor: "capture-next",
      },
    });
  });
  await page.goto(`/?inbox=${a}`);
  const pending = page.getByRole("region", {
    name: "Mail awaiting content",
    exact: true,
  });
  await pending.getByRole("button", { name: "Next", exact: true }).click();
  await expect(
    page.getByText(
      "The pending emails changed. Refresh to see their current state.",
    ),
  ).toBeVisible();
  await page.getByRole("button", { name: "Refresh pending emails" }).click();
  await expect(pending.getByText(item.subject)).toBeVisible();
  denied = true;
  await page.clock.fastForward(16000);
  await expect(page.getByText(item.subject)).toHaveCount(0);
});

test("Portuguese dark narrow pending content wraps and exposes a retained disappearance", async ({
  page,
}, info) => {
  await page
    .context()
    .addCookies([
      {
        name: "roostmail-locale",
        value: "pt-BR",
        url: info.project.use.baseURL as string,
      },
    ]);
  await page.emulateMedia({ colorScheme: "dark" });
  await page.setViewportSize({
    width: info.project.name === "mobile" ? 320 : 1440,
    height: 900,
  });
  await fixture(page, { member: true });
  await page.route("**/mail-capture?*", (route) =>
    route.fulfill({
      json: {
        items: [
          {
            ...item,
            subject:
              "Email com assunto longo e conteúdo ainda indisponível ".repeat(
                4,
              ),
            from: null,
            reason: "source_disappeared",
          },
        ],
        total: 1,
        revision: "1",
      },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  const pending = page.getByRole("region", {
    name: "Emails aguardando conteúdo",
    exact: true,
  });
  await pending.locator("summary").click();
  await expect(
    pending.getByText(/original foi removido do provedor/),
  ).toBeVisible();
  await expect
    .poll(() =>
      page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    )
    .toBe(true);
  await page.screenshot({ path: `/scratch/capture-${info.project.name}.png` });
});
