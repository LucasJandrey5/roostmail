import { test, expect, type Page } from "@playwright/test";
import {
  a,
  b,
  c,
  firstThread,
  fixture,
  openMailNavigation,
  chooseAccount,
  chooseFolder,
} from "./mail-fixture";
import { DraftServer } from "./draft-fixture";

const windowUI = (page: Page) =>
  page.getByRole("dialog", { name: "Compose email", exact: true });
const message = (page: Page) => page.getByLabel("Message", { exact: true });
async function setup(page: Page) {
  await fixture(page, { send: true });
  const server = new DraftServer();
  await server.attach(page);
  return server;
}
async function compose(page: Page) {
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Compose", exact: true }).click();
  await expect(message(page)).toBeEditable();
}
const minimize = (page: Page) =>
  page.getByRole("button", { name: "Minimize composer", exact: true }).click();
const resume = (page: Page) =>
  page.getByRole("button", { name: /^Resume / }).click();

test("window minimizes without unmounting and continues saving", async ({
  page,
}, info) => {
  const server = await setup(page);
  const runtimeErrors: string[] = [];
  page.on("pageerror", (error) => runtimeErrors.push(error.message));
  await compose(page);
  await message(page).fill("Autosave continues while minimized");
  const id = new URL(page.url()).searchParams.get("draft");
  await minimize(page);
  await expect(windowUI(page)).toBeHidden();
  await expect(
    page.getByRole("complementary", { name: "Minimized composer" }),
  ).toContainText("Draft saved");
  expect(server.rows.get(id!)?.body).toBe("Autosave continues while minimized");
  await page.screenshot({
    path: info.outputPath("composer-minimized.png"),
    fullPage: true,
  });
  await resume(page);
  await expect(message(page)).toHaveText("Autosave continues while minimized");
  await expect(message(page)).toBeFocused();
  expect(server.remoteIntents).toBe(0);
  expect(runtimeErrors).toEqual([]);
});

test("expanded/mobile focus stays inside and Escape restores a minimized window", async ({
  page,
}, info) => {
  await setup(page);
  await compose(page);
  await message(page).fill("Persistent window content");
  const mobile = info.project.name === "mobile";
  if (!mobile) {
    await expect(windowUI(page)).not.toHaveAttribute("aria-modal", "true");
    await expect(
      page.getByRole("button", { name: "Refresh", exact: true }),
    ).toBeVisible();
    await page
      .getByRole("button", { name: "Expand composer", exact: true })
      .click();
  }
  await expect(windowUI(page)).toHaveAttribute("aria-modal", "true");
  await page
    .getByRole("button", { name: "Discard draft", exact: true })
    .focus();
  await page.keyboard.press("Tab");
  expect(
    await page.evaluate(
      () =>
        document.activeElement?.closest(
          'dialog[aria-label="Compose email"]',
        ) !== null,
    ),
  ).toBe(true);
  await message(page).focus();
  await message(page).evaluate((node) => {
    const text = node.querySelector("p")!.firstChild!;
    const range = document.createRange();
    range.setStart(text, 4);
    range.setEnd(text, 10);
    window.getSelection()!.removeAllRanges();
    window.getSelection()!.addRange(range);
  });
  await page.keyboard.press("Escape");
  await expect(windowUI(page)).toBeHidden();
  await resume(page);
  await expect(message(page)).toHaveText("Persistent window content");
  expect(
    await message(page).evaluate(() => {
      const selection = window.getSelection()!;
      return [selection.anchorOffset, selection.focusOffset];
    }),
  ).toEqual([4, 10]);
  await expect(windowUI(page)).toHaveAttribute("aria-modal", "true");
  await page.screenshot({
    path: info.outputPath("composer-expanded.png"),
    fullPage: true,
  });
  if (!mobile) {
    await page
      .getByRole("button", { name: "Restore composer size", exact: true })
      .click();
    await expect(windowUI(page)).not.toHaveAttribute("aria-modal", "true");
  }
});

test("failed close keeps content and a minimized failure reopens for recovery", async ({
  page,
}) => {
  const server = await setup(page);
  server.failSave = true;
  await compose(page);
  await message(page).fill("Do not lose unsaved content");
  await page
    .getByRole("button", { name: "Save and close", exact: true })
    .click();
  await expect(windowUI(page)).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Retry saving", exact: true }),
  ).toBeVisible();
  await minimize(page);
  await page
    .getByRole("button", { name: "Save and close", exact: true })
    .click();
  await expect(windowUI(page)).toBeVisible();
  await expect(message(page)).toHaveText("Do not lose unsaved content");
  server.failSave = false;
  await page.getByRole("button", { name: "Retry saving", exact: true }).click();
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  await page
    .getByRole("button", { name: "Save and close", exact: true })
    .click();
  await expect(windowUI(page)).toHaveCount(0);
});

test("navigation and reload retain the draft's sender scope", async ({
  page,
}) => {
  const server = await setup(page);
  await compose(page);
  await message(page).fill("Inbox A draft");
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  const draft = new URL(page.url()).searchParams.get("draft");
  await minimize(page);
  await chooseFolder(page, "Archive");
  await chooseAccount(page, b);
  expect(new URL(page.url()).searchParams.get("draft_inbox")).toBe(a);
  expect(new URL(page.url()).searchParams.get("draft")).toBe(draft);
  expect(new URL(page.url()).searchParams.get("inbox")).toBe(b);
  await resume(page);
  await expect(message(page)).toHaveText("Inbox A draft");
  await expect(page.getByLabel("From", { exact: true })).toHaveValue(a);
  await page.reload();
  await expect(message(page)).toHaveText("Inbox A draft");
  expect(server.rows.get(draft!)?.inbox_id).toBe(a);
});

test("sender copying preserves the original and recovers a lost copy response once", async ({
  page,
}, info) => {
  const server = await setup(page);
  await compose(page);
  await message(page).fill("Copied across sender inboxes");
  await page.getByRole("button", { name: "Bcc", exact: true }).click();
  await page.getByLabel("Bcc", { exact: true }).fill("private@example.test");
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  await page.getByLabel("From", { exact: true }).selectOption(b);
  const dialog = page.getByRole("dialog", {
    name: "Change sender?",
    exact: true,
  });
  await expect(
    dialog.getByRole("button", { name: "Cancel", exact: true }),
  ).toBeFocused();
  await page.screenshot({
    path: info.outputPath("sender-confirmation.png"),
    fullPage: true,
  });
  await page.keyboard.press("Escape");
  await expect(page.getByLabel("From", { exact: true })).toHaveValue(a);
  await page.getByLabel("From", { exact: true }).selectOption(b);
  server.interruptSaveOnce = true;
  await dialog
    .getByRole("button", { name: "Use this sender", exact: true })
    .click();
  await expect(dialog.getByRole("alert")).toBeVisible();
  await dialog
    .getByRole("button", { name: "Use this sender", exact: true })
    .click();
  await expect(dialog).toBeHidden();
  await expect(page.getByLabel("From", { exact: true })).toHaveValue(b);
  await expect(message(page)).toHaveText("Copied across sender inboxes");
  expect(server.rows.size).toBe(2);
  expect(
    [...server.rows.values()].every(
      (row) =>
        row.body === "Copied across sender inboxes" &&
        row.bcc_input === "private@example.test",
    ),
  ).toBe(true);
  expect(server.remoteIntents).toBe(0);
});

test("denied sender copy keeps the original draft and replies keep their inbox", async ({
  page,
}) => {
  const server = await setup(page);
  await compose(page);
  await message(page).fill("Preserve source on target denial");
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
  await page.route(`**/api/v1/inboxes/${b}/drafts/*`, (route) =>
    route.request().method() === "PUT"
      ? route.fulfill({
          status: 403,
          json: { code: "forbidden", message: "Forbidden" },
        })
      : route.fallback(),
  );
  await page.getByLabel("From", { exact: true }).selectOption(b);
  const dialog = page.getByRole("dialog", {
    name: "Change sender?",
    exact: true,
  });
  await dialog
    .getByRole("button", { name: "Use this sender", exact: true })
    .click();
  await expect(dialog.getByRole("alert")).toBeVisible();
  await dialog.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(message(page)).toHaveText("Preserve source on target denial");
  expect(server.rows.size).toBe(1);
  await page
    .getByRole("button", { name: "Save and close", exact: true })
    .click();
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  await page.getByRole("button", { name: "Reply", exact: true }).click();
  await expect(page.getByLabel("From", { exact: true })).toBeDisabled();
  await expect(
    page.getByText("Replies use the inbox that received the original message."),
  ).toBeVisible();
});

test("revoking the open inbox while minimized clears its private recovery", async ({
  page,
}) => {
  await setup(page);
  await page.clock.install();
  await compose(page);
  await message(page).fill("Revoked private input");
  await page.clock.runFor(1100);
  await minimize(page);
  await page.route(`**/api/v1/inboxes/${a}/mail-status`, (route) =>
    route.fulfill({
      status: 403,
      json: { code: "forbidden", message: "Forbidden" },
    }),
  );
  await page.clock.runFor(15100);
  await expect(
    page.getByRole("complementary", { name: "Minimized composer" }),
  ).toContainText("Draft access is no longer available.");
  expect(
    await page.evaluate(() => JSON.stringify({ ...sessionStorage })),
  ).not.toContain("Revoked private input");
  await resume(page);
  await expect(message(page)).toHaveCount(0);
});

test("responsive window keeps footer separate and fits the visual viewport", async ({
  page,
  context,
}, info) => {
  await setup(page);
  const mobile = info.project.name === "mobile";
  if (mobile) {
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
  }
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page
    .getByRole("button", { name: mobile ? "Escrever" : "Compose", exact: true })
    .click();
  const text = page.getByLabel(mobile ? "Mensagem" : "Message", {
    exact: true,
  });
  await text.fill("Synthetic message body for responsive validation.");
  await page
    .getByLabel(mobile ? "Assunto" : "Subject", { exact: true })
    .fill("A long draft subject that stays on one header line while editing");
  const dialog = page.getByRole("dialog", {
    name: mobile ? "Compor email" : "Compose email",
    exact: true,
  });
  await expect(dialog).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: info.outputPath("composer-responsive.png"),
    fullPage: true,
  });
  if (mobile) {
    const min = page.getByRole("button", {
      name: "Minimizar composição",
      exact: true,
    });
    const rect = await min.boundingBox();
    expect(rect!.width).toBeGreaterThanOrEqual(44);
    expect(rect!.height).toBeGreaterThanOrEqual(44);
    await page.evaluate(() => {
      Object.defineProperty(visualViewport!, "height", {
        configurable: true,
        value: 380,
      });
      visualViewport!.dispatchEvent(new Event("resize"));
    });
    expect((await dialog.boundingBox())!.height).toBeLessThanOrEqual(381);
    const footer = dialog.locator("footer");
    const footerBox = (await footer.boundingBox())!;
    expect(footerBox.y + footerBox.height).toBeLessThanOrEqual(381);
    await expect(text).toHaveText(
      "Synthetic message body for responsive validation.",
    );
    await page.evaluate(() => {
      delete (visualViewport as unknown as { height?: number }).height;
      visualViewport!.dispatchEvent(new Event("resize"));
    });
  }
});

test("sender selection excludes inactive and read-only inboxes", async ({
  page,
}) => {
  await setup(page);
  await page.route("**/api/v1/inboxes", (route) =>
    route.fulfill({
      json: {
        items: [
          {
            id: a,
            name: "Allowed",
            address: "allowed@example.test",
            active: true,
            can_send: true,
          },
          {
            id: b,
            name: "Read only",
            address: "reader@example.test",
            active: true,
            can_send: false,
          },
          {
            id: c,
            name: "Inactive",
            address: "inactive@example.test",
            active: false,
            can_send: true,
          },
        ],
      },
    }),
  );
  await compose(page);
  await expect(
    page.getByLabel("From", { exact: true }).locator("option"),
  ).toHaveCount(1);
  await expect(page.getByLabel("From", { exact: true })).toHaveValue(a);
});

test("access denied during initial loading still permits closing", async ({
  page,
}) => {
  await setup(page);
  let release: () => void = () => {};
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  let finished: () => void = () => {};
  const complete = new Promise<void>((resolve) => {
    finished = resolve;
  });
  await page.route(`**/api/v1/inboxes/${a}/drafts/${c}`, async (route) => {
    await gate;
    await route.fulfill({
      status: 403,
      json: { code: "forbidden", message: "Forbidden" },
    });
    finished();
  });
  await page.route(`**/api/v1/inboxes/${a}/mail-status`, (route) =>
    route.fulfill({
      status: 403,
      json: { code: "forbidden", message: "Forbidden" },
    }),
  );
  await page.goto(`/?inbox=${b}&draft=${c}&draft_inbox=${a}`);
  await expect(windowUI(page).getByRole("alert").first()).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Save and close", exact: true }),
  ).toBeEnabled();
  await page
    .getByRole("button", { name: "Save and close", exact: true })
    .click();
  await expect(windowUI(page)).toHaveCount(0);
  release();
  await complete;
});

test("the background draft list refreshes after saving and closing", async ({
  page,
}) => {
  await setup(page);
  await page.goto(`/?inbox=${a}&drafts=1`);
  await expect(page.getByText("No drafts in this inbox.")).toBeVisible();
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Compose", exact: true }).click();
  await page
    .getByLabel("Subject", { exact: true })
    .fill("New draft from the list");
  await message(page).fill("Resume without reloading the page");
  await page
    .getByRole("button", { name: "Save and close", exact: true })
    .click();
  await page.getByRole("button", { name: /New draft from the list/ }).click();
  await expect(message(page)).toHaveText("Resume without reloading the page");
});
