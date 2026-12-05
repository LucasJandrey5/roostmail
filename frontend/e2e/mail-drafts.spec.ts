import { test, expect, type Page } from "@playwright/test";
import { a, b, fixture, openMailNavigation } from "./mail-fixture";
import { DraftServer } from "./draft-fixture";

async function setup(page: Page, server = new DraftServer()) {
  await fixture(page, { send: true });
  await server.attach(page);
  return server;
}
async function compose(page: Page) {
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Compose", exact: true }).click();
  await expect(page.getByLabel("Message", { exact: true })).toBeEditable();
}
async function drafts(page: Page) {
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Drafts", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Drafts", exact: true }),
  ).toBeVisible();
}
const body = (page: Page) => page.getByLabel("Message", { exact: true });

test("autosave incomplete recipients, reload, close and resume within one inbox", async ({
  page,
}, info) => {
  const server = await setup(page);
  await compose(page);
  await page.getByLabel("To", { exact: true }).fill("incomplete;");
  await page.getByRole("button", { name: "Bcc", exact: true }).click();
  await page.getByLabel("Bcc", { exact: true }).fill("private@example.test");
  await page.getByLabel("Subject", { exact: true }).fill("Persistent draft");
  await body(page).fill("Saved body");
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  const id = [...server.rows.keys()][0];
  await page.reload();
  await expect(body(page)).toHaveText("Saved body");
  await page
    .getByRole("button", { name: "Save and close", exact: true })
    .click();
  await drafts(page);
  await page.screenshot({
    path: info.outputPath("draft-list.png"),
    fullPage: true,
  });
  await page.getByRole("button", { name: /Persistent draft/ }).click();
  await expect(body(page)).toHaveText("Saved body");
  await expect(page.getByLabel("Bcc", { exact: true })).toHaveValue(
    "private@example.test",
  );
  expect(new URL(page.url()).searchParams.get("draft")).toBe(id);
  await page.goto(`/?inbox=${b}&drafts=1`);
  await expect(page.getByText("No drafts in this inbox.")).toBeVisible();
  expect(server.remoteIntents).toBe(0);
});

test("failed saves survive reload and reuse the immutable pending operation", async ({
  page,
}) => {
  const server = await setup(page);
  server.failSave = true;
  await compose(page);
  await body(page).fill("Unsaved network recovery");
  await expect.poll(() => server.saves.length).toBeGreaterThan(0);
  await expect(
    page.getByText("The draft could not be saved.", { exact: false }),
  ).toBeVisible();
  const first = server.saves[0];
  await page.reload();
  await expect(body(page)).toHaveText("Unsaved network recovery");
  await expect(
    page.getByRole("button", { name: "Retry saving", exact: true }),
  ).toBeVisible();
  server.failSave = false;
  await page.getByRole("button", { name: "Retry saving", exact: true }).click();
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  expect(
    server.saves.every((row) => row.mutation_id === first.mutation_id),
  ).toBe(true);
  expect([...server.rows.values()][0].body).toBe("Unsaved network recovery");
});

test("edits made during an interrupted save are preserved after operation recovery", async ({
  page,
}) => {
  const server = await setup(page);
  server.delaySave = 800;
  server.interruptSaveOnce = true;
  await compose(page);
  await body(page).fill("First snapshot");
  await expect.poll(() => server.saves.length).toBeGreaterThan(0);
  await body(page).fill("Latest keystrokes");
  await expect
    .poll(() => [...server.rows.values()][0]?.body)
    .toBe("Latest keystrokes");
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  await page
    .getByRole("button", { name: "Save and close", exact: true })
    .click();
  await expect(body(page)).toHaveCount(0);
  expect(
    server.saves
      .filter((row) => row.version === "0")
      .every((row) => row.body === "First snapshot"),
  ).toBe(true);
});

test("another tab cannot overwrite a draft and can save its edits as a new draft", async ({
  page,
  context,
}) => {
  const server = await setup(page);
  await compose(page);
  await body(page).fill("Original body");
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  const other = await context.newPage();
  await setup(other, server);
  await other.goto(page.url());
  await expect(body(other)).toHaveText("Original body");
  await body(page).fill("Tab A revision");
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  await body(other).fill("Tab B revision");
  await expect(
    other.getByText("This draft changed in another tab.", { exact: false }),
  ).toBeVisible();
  expect([...server.rows.values()][0].body).toBe("Tab A revision");
  await other
    .getByRole("button", { name: "Save as a new draft", exact: true })
    .click();
  await expect(body(other)).toHaveText("Tab B revision");
  expect([...server.rows.values()].map((row) => row.body).sort()).toEqual([
    "Tab A revision",
    "Tab B revision",
  ]);
  await other.close();
});

test("discard is confirmed, preserves cancel focus and does not recreate the draft", async ({
  page,
}) => {
  const server = await setup(page);
  await compose(page);
  await body(page).fill("Discard candidate");
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  await page
    .getByRole("button", { name: "Discard draft", exact: true })
    .click();
  const dialog = page.getByRole("dialog", { name: "Discard this draft?" });
  await expect(
    dialog.getByRole("button", { name: "Cancel", exact: true }),
  ).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(body(page)).toHaveText("Discard candidate");
  await page
    .getByRole("button", { name: "Discard draft", exact: true })
    .click();
  await dialog
    .getByRole("button", { name: "Discard draft", exact: true })
    .click();
  await drafts(page);
  await expect(page.getByText("No drafts in this inbox.")).toBeVisible();
  expect([...server.rows.values()][0].discarded).toBe(true);
});

test("reload recovers an uncertain submission without creating another send", async ({
  page,
}) => {
  const server = await setup(page);
  server.interruptSendOnce = true;
  server.outcome = "uncertain";
  await compose(page);
  await page.getByLabel("To", { exact: true }).fill("recipient@example.test");
  await body(page).fill("Immutable send revision");
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Check submission", exact: true }),
  ).toBeVisible();
  await page.reload();
  await expect(
    page.getByText("The send outcome is uncertain.", { exact: false }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Send", exact: true }),
  ).toHaveCount(0);
  expect(server.remoteIntents).toBe(1);
  await page
    .getByRole("button", { name: "Save and close", exact: true })
    .click();
  await drafts(page);
  await page.getByRole("button", { name: /Submission recorded/ }).click();
  await expect(
    page.getByText("The send outcome is uncertain.", { exact: false }),
  ).toBeVisible();
  expect(server.remoteIntents).toBe(1);
});

test("revocation clears private input and read-only users have no draft controls", async ({
  page,
}) => {
  const server = await setup(page);
  await compose(page);
  server.denied = true;
  await body(page).fill("Private revoked content");
  await expect(body(page)).toHaveCount(0);
  expect(
    await page.evaluate(() => JSON.stringify({ ...sessionStorage })),
  ).not.toContain("Private revoked content");
  await fixture(page, { member: true });
  await page.goto(`/?inbox=${a}&drafts=1`);
  await openMailNavigation(page);
  await expect(
    page.getByRole("button", { name: "Compose", exact: true }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Drafts", exact: true }),
  ).toHaveCount(0);
});

test("provider downtime allows draft saves and Portuguese dark mobile layout", async ({
  page,
  context,
}, info) => {
  await setup(page);
  await context.addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      url: process.env.APP_URL ?? "http://127.0.0.1:3138",
    },
  ]);
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-theme", "dark"),
  );
  await page.route("**/api/v1/inboxes/*/mail-status", (route) =>
    route.fulfill({
      json: {
        inbox_id: a,
        history_state: "complete",
        unread_threads: 0,
        folders: ["inbox", "sent", "archive", "spam", "trash"].map(
          (folder) => ({ folder, total_threads: 0, unread_threads: 0 }),
        ),
        capabilities: {
          can_change_own_read_state: true,
          can_send: false,
          can_manage_drafts: true,
        },
        connection: { state: "disconnected", error_code: "", updated_at: null },
        history: { state: "complete", error_code: "", updated_at: null },
        receiving: { state: "paused", error_code: "", updated_at: null },
        sending: { state: "paused", error_code: "", updated_at: null },
      },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Escrever", exact: true }).click();
  await page
    .getByLabel("Assunto", { exact: true })
    .fill("Rascunho independente da conexão");
  await page
    .getByLabel("Mensagem", { exact: true })
    .fill(
      "Conteúdo sintético preservado enquanto o provedor está desconectado.",
    );
  await expect(page.getByText("Rascunho salvo", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Enviar", exact: true }),
  ).toBeDisabled();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: info.outputPath("draft-offline-pt-dark.png"),
    fullPage: true,
  });
});

test("blocked browser recovery still permits durable saves", async ({
  page,
}) => {
  const server = await setup(page);
  await page.addInitScript(() => {
    const original = Storage.prototype.setItem;
    Storage.prototype.setItem = function (key, value) {
      if (key.startsWith("roostmail-draft-recovery:"))
        throw new DOMException("Blocked", "SecurityError");
      return original.call(this, key, value);
    };
  });
  await compose(page);
  await body(page).fill("Server persistence without recovery storage");
  await expect(
    page.getByText("This browser cannot keep a recovery copy.", {
      exact: false,
    }),
  ).toBeVisible();
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  await page.reload();
  await expect(body(page)).toHaveText(
    "Server persistence without recovery storage",
  );
  expect(server.rows.size).toBe(1);
});

test("initial load failure retries before exposing editable content", async ({
  page,
}) => {
  await setup(page);
  let failed = true;
  await page.route("**/api/v1/inboxes/*/drafts/**", async (route) => {
    if (route.request().method() === "GET" && failed)
      return route.fulfill({
        status: 503,
        json: { code: "service_unavailable", message: "Unavailable" },
      });
    return route.fallback();
  });
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Compose", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Retry saving", exact: true }),
  ).toBeVisible();
  await expect(body(page)).toHaveCount(0);
  failed = false;
  await page.getByRole("button", { name: "Retry saving", exact: true }).click();
  await expect(body(page)).toBeEditable();
});

test("a changed authenticated account cannot save the previous user's input", async ({
  page,
}) => {
  const server = await setup(page);
  await compose(page);
  await page.route("**/api/v1/auth/context", async (route) => {
    return route.fulfill({
      json: {
        initialized: true,
        user: {
          id: b,
          name: "Other fixture",
          email: "other@example.test",
          role: "admin",
          active: true,
          created_at: "2026-12-03T10:00:00Z",
        },
        csrf_token: "fixture-csrf",
        mfa: {
          required: false,
          enrolled: false,
          state: "ready",
          recovery_codes_remaining: 0,
        },
      },
    });
  });
  await body(page).fill("Previous account private buffer");
  await expect(body(page)).toHaveCount(0);
  expect(server.saves).toHaveLength(0);
  expect(
    await page.evaluate(() => JSON.stringify({ ...sessionStorage })),
  ).not.toContain("Previous account private buffer");
});
