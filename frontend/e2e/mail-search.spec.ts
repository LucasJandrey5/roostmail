import { mockMessagePages } from "./mail-fixture";
import { test, expect } from "@playwright/test";
import {
  fixture,
  a,
  b,
  threadSummary,
  message,
  now,
  chooseAccount,
  openPreferences,
} from "./mail-fixture";
import { mkdir } from "node:fs/promises";
const target = "60000000-0000-4000-8000-000000000012";

test("search preserves query, scopes filters and opens the matching message", async ({
  page,
}, info) => {
  const shell = await fixture(page, { member: true });
  const requests: URL[] = [];
  const bodies: URL[] = [];
  await page.route("**/mail-search?*", async (route) => {
    const url = new URL(route.request().url());
    requests.push(url);
    await route.fulfill({
      json: {
        items:
          url.searchParams.get("q") === "missing"
            ? []
            : [
                {
                  thread: threadSummary(),
                  message_id: target,
                  subject: "Cobrança do contrato",
                  sender: "Billing <billing@example.test>",
                  occurred_at: now,
                  excerpt: "Orçamento do fornecedor para o contrato.",
                  match: "corrected",
                },
              ],
        history_state: "complete",
        pending_messages: 2,
        failed_messages: 1,
        partial_messages: 1,
        backend: "postgresql",
      },
    });
  });
  await mockMessagePages(page, async (route) => {
    const url = new URL(route.request().url());
    bodies.push(url);
    const earlier = url.searchParams.get("cursor") === "earlier";
    await route.fulfill({
      json: {
        thread: threadSummary(),
        items: [
          message({
            id: "60000000-0000-4000-8000-000000000011",
            text: "Earlier message",
            is_read: true,
          }),
          message({
            id: earlier ? "60000000-0000-4000-8000-000000000011" : target,
            text: earlier ? "Earlier message" : null,
            html: earlier
              ? null
              : '<p>New contribution</p><div class="gmail_quote">Matching message</div>',
            subject: "Cobrança do contrato",
          }),
        ],
        snapshot_token: "search-snapshot",
        read_version: "1",
        ...(earlier ? {} : { previous_cursor: "earlier" }),
      },
    });
  });
  await page.goto(`/?view=mail&inbox=${a}`);
  await page.getByLabel("Search this inbox", { exact: true }).fill("contrto");
  await page
    .getByRole("button", { name: "Search", exact: true })
    .last()
    .click();
  await expect(
    page.getByRole("heading", { name: "Search results" }),
  ).toBeVisible();
  await expect(
    page.getByText("2 messages are still being indexed."),
  ).toBeVisible();
  await expect(page.getByText(/1 message has partially searchable content/)).toBeVisible();
  expect(new URL(page.url()).searchParams.has("q")).toBe(false);
  expect(shell.calls.some((c) => c.startsWith("PATCH"))).toBe(false);
  await page
    .getByRole("button", { name: "Search filters", exact: true })
    .click();
  await page
    .getByLabel("From address", { exact: true })
    .fill("billing@example.test");
  await page.getByLabel("With attachments").check();
  await page
    .getByRole("button", { name: "Search", exact: true })
    .last()
    .click();
  await expect
    .poll(() => requests.at(-1)?.searchParams.get("from"))
    .toBe("billing@example.test");
  expect(requests.at(-1)?.searchParams.get("attachments")).toBe("true");
  await page
    .getByRole("button", { name: "Search filters", exact: true })
    .click();
  await mkdir("../.impeccable/review/mail-search-compact", { recursive: true });
  await page.screenshot({
    path: `../.impeccable/review/mail-search-compact/${info.project.name}.png`,
  });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.keyboard.press("Escape");
  await expect(
    page.getByRole("button", { name: "Search filters", exact: true }),
  ).toBeFocused();
  await page
    .locator("[data-thread]")
    .filter({ hasText: "Cobrança do contrato" })
    .click();
  await expect(
    page.frameLocator("iframe").getByText("Matching message", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Hide quoted content" }),
  ).toBeVisible();
  expect(bodies[0].searchParams.get("anchor_message_id")).toBe(target);
  expect(bodies[0].searchParams.has("start")).toBe(false);
  await expect(
    page.getByRole("button", { name: "Load earlier messages" }),
  ).toHaveCount(0);
  const earlierMessage = page.locator(
    '[data-message="60000000-0000-4000-8000-000000000011"]',
  );
  await expect(earlierMessage.locator("[data-body]")).toHaveCount(0);
  await earlierMessage
    .getByRole("button", { name: /Expand message from/ })
    .click();
  await expect(earlierMessage.locator("[data-body]")).toBeVisible();
  await page.getByRole("button", { name: "Back to conversations" }).click();
  await expect(
    page.getByLabel("Search this inbox", { exact: true }),
  ).toHaveValue("contrto");
  await expect(
    page.locator("[data-thread]").filter({ hasText: "Cobrança do contrato" }),
  ).toBeFocused();
  await page.getByRole("button", { name: "Clear", exact: true }).click();
  await expect(
    page.getByLabel("Search this inbox", { exact: true }),
  ).toHaveValue("");
  await page.getByLabel("Search this inbox", { exact: true }).fill("missing");
  await page
    .getByRole("button", { name: "Search", exact: true })
    .last()
    .click();
  await expect(
    page.getByRole("heading", { name: "No matching messages" }),
  ).toBeVisible();
  await chooseAccount(page, b);
  await expect(
    page.getByLabel("Search this inbox", { exact: true }),
  ).toHaveValue("");
});

test("search rejects foreign results and clears private state on access denial", async ({
  page,
}) => {
  await fixture(page);
  let denied = false;
  await page.route("**/mail-search?*", (route) =>
    route.fulfill(
      denied
        ? {
            status: 404,
            json: { code: "mail_not_found", message: "Unavailable" },
          }
        : {
            json: {
              items: [
                {
                  thread: threadSummary(b),
                  message_id: target,
                  subject: "Foreign private content",
                  sender: null,
                  occurred_at: now,
                  excerpt: "Secret",
                  match: "exact",
                },
              ],
              history_state: "complete",
              pending_messages: 0,
              failed_messages: 0,
              backend: "postgresql",
            },
          },
    ),
  );
  await page.goto(`/?view=mail&inbox=${a}`);
  await page.getByLabel("Search this inbox", { exact: true }).fill("contract");
  await page
    .getByRole("button", { name: "Search", exact: true })
    .last()
    .click();
  await expect(
    page.getByRole("button", { name: "Try again", exact: true }),
  ).toBeVisible();
  await expect(page.getByText("Foreign private content")).toHaveCount(0);
  denied = true;
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await expect(
    page.getByLabel("Search this inbox", { exact: true }),
  ).toHaveCount(0);
});

test("Portuguese search filters remain usable in dark mode at 320px", async ({
  page,
}, info) => {
  await fixture(page);
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      url: "http://localhost:3100",
    },
  ]);
  let request: URL | undefined;
  await page.route("**/mail-search?*", (route) => {
    request = new URL(route.request().url());
    return route.fulfill({
      json: {
        items: [],
        history_state: "partial",
        pending_messages: 0,
        failed_messages: 0,
        backend: "postgresql",
      },
    });
  });
  await page.goto(`/?view=mail&inbox=${a}`);
  await openPreferences(page);
  await page.getByRole("switch", { name: "Tema escuro", exact: true }).click();
  await page.keyboard.press("Escape");
  await page.setViewportSize({ width: 320, height: 780 });
  await page
    .getByRole("button", { name: "Filtros de busca", exact: true })
    .click();
  await expect(
    page.getByLabel("Endereço do remetente", { exact: true }),
  ).toHaveCSS("border-top-style", "solid");
  await page.getByLabel("A partir de", { exact: true }).fill("2026-12-01");
  await page.getByLabel("Até a data", { exact: true }).fill("2026-12-03");
  await page
    .getByRole("combobox", { name: "Pasta", exact: true })
    .selectOption("archive");
  await page
    .getByRole("button", { name: "Buscar", exact: true })
    .last()
    .click();
  await expect.poll(() => request?.searchParams.get("folder")).toBe("archive");
  expect(request?.searchParams.get("after")).toContain("2026-12-01");
  expect(request?.searchParams.get("before")).toContain("2026-12-04");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page
    .getByRole("button", { name: "Filtros de busca", exact: true })
    .click();
  const panel = page.getByRole("group", {
    name: "Filtros de busca",
    exact: true,
  });
  const bounds = await panel.boundingBox();
  expect(bounds!.x).toBeGreaterThanOrEqual(0);
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(320);
  expect(await panel.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(
    true,
  );
  await mkdir("../.impeccable/review/mail-search-compact", { recursive: true });
  await page.screenshot({
    path: `../.impeccable/review/mail-search-compact/${info.project.name}-pt-dark.png`,
  });
});

test("compact filters preserve drafts, dismiss accessibly, and reveal invalid fields", async ({
  page,
}, info) => {
  await fixture(page);
  await page.goto(`/?view=mail&inbox=${a}`);
  const toggle = page.getByRole("button", {
    name: "Search filters",
    exact: true,
  });
  const panel = page.getByRole("group", {
    name: "Search filters",
    exact: true,
  });
  const query = page.getByLabel("Search this inbox", { exact: true });
  const search = page.getByRole("search");
  const before = await search.boundingBox();
  await mkdir("../.impeccable/review/mail-search-compact", { recursive: true });
  await page.screenshot({
    path: `../.impeccable/review/mail-search-compact/${info.project.name}-closed.png`,
  });
  await toggle.focus();
  await page.keyboard.press("Enter");
  await expect(panel).toBeVisible();
  expect((await search.boundingBox())!.height).toBe(before!.height);
  await page.keyboard.press("Tab");
  const sender = page.getByLabel("From address", { exact: true });
  await expect(sender).toBeFocused();
  await sender.fill("draft@example.test");
  await page.keyboard.press("Escape");
  await expect(panel).not.toBeVisible();
  await expect(toggle).toBeFocused();
  await toggle.click();
  await expect(sender).toHaveValue("draft@example.test");
  await query.click();
  await expect(panel).not.toBeVisible();
  await toggle.click();
  await sender.fill("invalid");
  await page.keyboard.press("Escape");
  await query.press("Enter");
  await expect(panel).toBeVisible();
  await expect(sender).toBeFocused();
  await sender.fill("valid@example.test");
  await page
    .getByRole("combobox", { name: "Order by", exact: true })
    .selectOption("newest");
  await page.getByLabel("Unread messages", { exact: true }).check();
  await page
    .getByRole("button", { name: "Search", exact: true })
    .last()
    .focus();
  await page.keyboard.press("Tab");
  await expect(panel).not.toBeVisible();
});
