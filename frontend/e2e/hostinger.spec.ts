import { DraftServer } from "./draft-fixture";
import { mockMessagePages } from "./mail-fixture";
import { test, expect, type Page } from "@playwright/test";
import {
  fixture,
  openMailNavigation,
  capture,
  now,
  cid,
  a,
  firstThread,
  message,
  threadSummary,
} from "./mail-fixture";

async function hostingerMail(
  page: Page,
  { send = true, uncertain = false, interrupted = false } = {},
) {
  await fixture(page);
  await page.route("**/api/v1/inboxes/*/mail-status", (route) =>
    route.fulfill({
      json: {
        inbox_id: a,
        history_state: "partial",
        unread_threads: 2,
        folders: ["inbox", "sent", "archive", "spam", "trash"].map(
          (folder) => ({ folder, total_threads: 12, unread_threads: 2 }),
        ),
        capabilities: {
          can_change_own_read_state: true,
          can_send: send,
          can_manage_drafts: send,
        },
        connection: { state: "connected", error_code: "", updated_at: now },
        history: { state: "running", error_code: "", updated_at: now },
        receiving: { state: "ready", error_code: "", updated_at: now },
        sending: { state: "pending", error_code: "", updated_at: now },
        hostinger: {
          receiving_mode: "polling",
          poll_interval_seconds: 60,
          callback_error: "hostinger_https_required",
          last_reconciled_at: now,
          last_callback_at: null,
          processed: 237,
          total: 1000,
          passes: 0,
          sent_observed: 3,
        },
      },
    }),
  );
  const server = new DraftServer();
  server.outcome = uncertain ? "uncertain" : "accepted";
  server.interruptSendOnce = interrupted;
  await server.attach(page);
  return server.sendAttempts;
}

test("Hostinger setup needs only a Mail API token and shows discovery conflicts", async ({
  page,
}, info) => {
  await fixture(page, { empty: true });
  let saved = false;
  const writes: unknown[] = [];
  await page.route("**/api/v1/admin/connections**", (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/hostinger"))
      return route.fulfill({
        json: {
          discovered_at: now,
          issues: [
            { address: "conflict@example.test", code: "provider_conflict" },
          ],
          mailboxes: [
            {
              source_id: a,
              inbox_id: a,
              address: "support@example.test",
              history: "running",
              receiving: "ready",
              sending: "pending",
              available: true,
              receiving_mode: "polling",
              callback_error: "hostinger_https_required",
              last_reconciled_at: now,
              processed: 237,
              total: 1000,
            },
          ],
          poll_interval_seconds: 60,
        },
      });
    if (route.request().method() === "POST") {
      const body = route.request().postDataJSON();
      expect(body.provider).toBe("hostinger");
      expect(body.name).toBe("");
      writes.push(body);
      saved = true;
      return route.fulfill({
        json: {
          id: cid,
          provider: "hostinger",
          name: "Hostinger",
          fingerprint: "synthetic123",
          generation: 1,
          status: "connected",
          last_checked_at: now,
          error_code: "",
          created_at: now,
        },
      });
    }
    return route.fulfill({
      json: {
        configured: true,
        items: saved
          ? [
              {
                id: cid,
                provider: "hostinger",
                name: "Hostinger",
                fingerprint: "synthetic123",
                generation: 1,
                status: "connected",
                last_checked_at: now,
                error_code: "",
                created_at: now,
              },
            ]
          : [],
      },
    });
  });
  await page.goto("/settings/connections");
  await page.getByRole("button", { name: "Add connection" }).click();
  await expect(
    page.getByRole("combobox", { name: "Provider", exact: true }),
  ).toHaveValue("hostinger");
  await page
    .getByLabel("Hostinger Mail API token", { exact: true })
    .fill("synthetic-mail-token");
  await page
    .getByRole("button", { name: "Save credentials", exact: true })
    .click();
  await expect(
    page.getByText("Hostinger connected.", { exact: false }),
  ).toBeVisible();
  await page.getByRole("link", { name: "Hostinger", exact: true }).click();
  await expect(
    page.getByText("conflict@example.test:", { exact: false }),
  ).toBeVisible();
  const card = page.getByRole("article", { name: "Hostinger", exact: true });
  await expect(
    card.getByRole("tab", { name: "Mailboxes", exact: true }),
  ).toHaveAttribute("aria-selected", "true");
  await expect(card.getByText("Not verified", { exact: true })).toBeVisible();
  await expect(card.getByText("synthetic123", { exact: true })).toBeHidden();
  await card.getByRole("tab", { name: "Diagnostics", exact: true }).click();
  const diagnostics = card.getByRole("tabpanel", {
    name: "Diagnostics",
    exact: true,
  });
  await expect(diagnostics.getByText("237", { exact: true })).toBeVisible();
  await expect(
    diagnostics.getByText("Automatic polling every 60 seconds", {
      exact: true,
    }),
  ).toBeVisible();
  await card.getByRole("tab", { name: "Mailboxes", exact: true }).click();
  expect(writes).toHaveLength(1);
  expect(
    await page.evaluate(() =>
      JSON.stringify({ ...localStorage, ...sessionStorage }),
    ),
  ).not.toContain("synthetic-mail-token");
  expect(await page.locator('input[type="password"]').count()).toBe(0);
  await capture(page, `hostinger-settings-${info.project.name}`);
});
test("compose submits once with private BCC and reports provider acceptance", async ({
  page,
}, info) => {
  const intents = await hostingerMail(page);
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Compose", exact: true }).click();
  await page.getByLabel("To", { exact: true }).fill("recipient@example.test");
  await page.getByRole("button", { name: "Bcc", exact: true }).click();
  await page.getByLabel("Bcc", { exact: true }).fill("private@example.test");
  await page.getByLabel("Subject", { exact: true }).fill("Hello");
  await page
    .getByLabel("Message", { exact: true })
    .fill("A plain-text message");
  await capture(page, `hostinger-compose-${info.project.name}`);
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(
    page.getByText("Accepted by Hostinger.", { exact: false }),
  ).toBeVisible();
  expect(intents).toHaveLength(1);
  expect(intents[0].bcc).toEqual(["private@example.test"]);
  expect(
    await page.evaluate(() =>
      JSON.stringify({ ...localStorage, ...sessionStorage }),
    ),
  ).not.toContain("private@example.test");
});
test("interrupted submission reuses its immutable request and uncertainty cannot retry", async ({
  page,
}) => {
  const intents = await hostingerMail(page, {
    uncertain: true,
    interrupted: true,
  });
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Compose", exact: true }).click();
  await page.getByLabel("To", { exact: true }).fill("recipient@example.test");
  await page.getByLabel("Message", { exact: true }).fill("Body");
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Check submission" }),
  ).toBeVisible();
  await expect(page.getByLabel("Message", { exact: true })).toBeDisabled();
  await page.getByRole("button", { name: "Check submission" }).click();
  await expect(
    page.getByText("The send outcome is uncertain.", { exact: false }),
  ).toBeVisible();
  expect(intents).toHaveLength(2);
  expect(intents[0]).toEqual(intents[1]);
  await expect(
    page.getByRole("button", { name: "Send", exact: true }),
  ).toHaveCount(0);
});
test("reply uses the authorized local message reference", async ({ page }) => {
  const intents = await hostingerMail(page);
  await page.goto(`/?inbox=${a}`);
  await page
    .locator("button[data-thread]")
    .filter({ hasText: /Delivery schedule for next week/ })
    .getByText("Alex Morgan", { exact: true })
    .click();
  await page.getByRole("button", { name: "Reply", exact: true }).click();
  await expect(page.getByLabel("To", { exact: true })).not.toHaveValue("");
  await page.getByLabel("Message", { exact: true }).fill("Reply body");
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(
    page.getByText("Accepted by Hostinger.", { exact: false }),
  ).toBeVisible();
  expect(intents[0].reply_message_id).toBeTruthy();
});
test("reply selects actual mailboxes from quoted names and keeps one subject prefix", async ({
  page,
}, info) => {
  const intents = await hostingerMail(page);
  let current = message();
  await mockMessagePages(page, (route) =>
    route.fulfill({
      json: {
        thread: threadSummary(),
        items: [current],
        read_version: "1",
        snapshot_token: "reply-formatting",
      },
    }),
  );
  for (const [replyTo, expected] of [
    [[], ["actual@example.test"]],
    [
      [
        '"Reply <different@example.test>" <reply@example.test>',
        "second@example.test",
      ],
      ["reply@example.test", "second@example.test"],
    ],
  ] as const) {
    current = message({
      from: '"Support <different@example.test>" <actual@example.test>',
      reply_to: [...replyTo],
      subject: "RE: Re: Delivery schedule",
    });
    await page.goto(`/?inbox=${a}&thread=${firstThread}`);
    await page.getByRole("button", { name: "Reply", exact: true }).click();
    await expect(page.getByLabel("To", { exact: true })).toHaveValue(
      expected.join(", "),
    );
    await expect(page.getByLabel("Subject", { exact: true })).toHaveValue(
      "Re: Delivery schedule",
    );
    if (expected[0] === "actual@example.test")
      await capture(page, `reply-address-${info.project.name}`);
    await page
      .getByLabel("Message", { exact: true })
      .fill("Synthetic reply body");
    await page.getByRole("button", { name: "Send", exact: true }).click();
    await expect(
      page.getByText("Accepted by Hostinger.", { exact: false }),
    ).toBeVisible();
    expect(intents.at(-1)?.to).toEqual([...expected]);
    expect(intents.at(-1)?.subject).toBe("Re: Delivery schedule");
  }
});

test("read-only mailboxes expose no compose or reply controls", async ({
  page,
}) => {
  await hostingerMail(page, { send: false });
  await page.goto(`/?inbox=${a}`);
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule for next week/ }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Compose", exact: true }),
  ).toHaveCount(0);
  await page
    .locator("button[data-thread]")
    .filter({ hasText: /Delivery schedule for next week/ })
    .getByText("Alex Morgan", { exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Reply", exact: true }),
  ).toHaveCount(0);
});

test("Portuguese dark composition fits 320px with working send feedback", async ({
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
  await page.setViewportSize({ width: 320, height: 800 });
  await hostingerMail(page);
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Escrever", exact: true }).click();
  await page.getByLabel("Para", { exact: true }).fill("recipient@example.test");
  await page.getByLabel("Mensagem", { exact: true }).fill("Mensagem de teste");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await capture(page, `hostinger-compose-pt-dark-${info.project.name}`);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(
    page.getByText("Aceita pela Hostinger.", { exact: false }),
  ).toBeVisible();
});

test("automatic refresh clears private mail after inbox access is revoked", async ({
  page,
}) => {
  await page.clock.install();
  await hostingerMail(page);
  let revoked = false;
  await page.route("**/api/v1/inboxes/*/mail-status", (route) =>
    revoked
      ? route.fulfill({
          status: 404,
          json: { code: "mail_not_found", message: "Not found" },
        })
      : route.fallback(),
  );
  await page.goto(`/?inbox=${a}`);
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule for next week/ }),
  ).toBeVisible();
  revoked = true;
  await page.clock.fastForward(16000);
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule for next week/ }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Compose", exact: true }),
  ).toHaveCount(0);
});
