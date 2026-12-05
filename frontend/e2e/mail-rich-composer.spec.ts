import { test, expect, type Page } from "@playwright/test";
import { a, b, fixture, openMailNavigation } from "./mail-fixture";
import { DraftServer } from "./draft-fixture";

const body = (page: Page) =>
  page.getByRole("textbox", { name: "Message", exact: true });
async function setup(page: Page) {
  await fixture(page, { send: true });
  const server = new DraftServer();
  await server.attach(page);
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Compose", exact: true }).click();
  await expect(body(page)).toBeEditable();
  return server;
}
async function paste(page: Page, html: string, text = "") {
  await body(page).focus();
  await body(page).evaluate(
    (node, data) => {
      const clipboardData = new DataTransfer();
      clipboardData.setData("text/html", data.html);
      clipboardData.setData("text/plain", data.text);
      node.dispatchEvent(
        new ClipboardEvent("paste", {
          clipboardData,
          bubbles: true,
          cancelable: true,
        }),
      );
    },
    { html, text },
  );
}
async function saved(page: Page) {
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
}

test("rich paste survives saving, reload and sender copying with safe attributes", async ({
  page,
}, info) => {
  const server = await setup(page);
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await paste(
    page,
    '<p style="color:red"><strong>Bold café</strong> <em>Italic</em> <u>Underline</u> <a href="https://example.test/?a=1&amp;b=2" target="_blank" style="color:red" onclick="alert(1)">Link</a></p><ul><li>Bullet</li></ul><ol start="3" type="A"><li>Numbered</li></ol>',
  );
  await saved(page);
  const original = [...server.rows.values()][0];
  expect(original.body).toBe(
    "Bold café Italic Underline Link\n\n- Bullet\n\n3. Numbered",
  );
  expect(JSON.stringify(original.body_document)).not.toMatch(
    /onclick|color:red|_blank|"type":"A"/,
  );
  await page.reload();
  await expect(body(page).locator("strong")).toHaveText("Bold café");
  await expect(body(page).locator("em")).toHaveText("Italic");
  await expect(body(page).locator("u")).toHaveText("Underline");
  await expect(body(page).locator("a")).toHaveAttribute(
    "href",
    "https://example.test/?a=1&b=2",
  );
  await expect(body(page).locator("ul li")).toHaveText("Bullet");
  await expect(body(page).locator("ol")).toHaveAttribute("start", "3");
  await page.screenshot({
    path: info.outputPath("rich-composer.png"),
    fullPage: true,
  });
  await page.getByLabel("From", { exact: true }).selectOption(b);
  await page
    .getByRole("button", { name: "Use this sender", exact: true })
    .click();
  await expect(page.getByLabel("From", { exact: true })).toHaveValue(b);
  const copy = [...server.rows.values()].find((row) => row.inbox_id === b)!;
  expect(copy.body_document).toEqual(original.body_document);
  expect(server.remoteIntents).toBe(0);
  expect(errors).toEqual([]);
});

test("keyboard toolbar and nested link dialog retain selection without sending or minimizing", async ({
  page,
}) => {
  const server = await setup(page);
  await body(page).fill("Format this");
  await body(page).press("ControlOrMeta+a");
  await body(page).press("Alt+F10");
  await expect(
    page.getByRole("button", { name: "Bold", exact: true }),
  ).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(body(page).locator("strong")).toHaveText("Format this");
  await page.getByRole("button", { name: "Italic", exact: true }).click();
  await page.getByRole("button", { name: "Underline", exact: true }).click();
  await page.getByRole("button", { name: "Edit link", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Edit link", exact: true });
  await dialog
    .getByLabel("Link address", { exact: true })
    .fill("javascript:alert(1)");
  await dialog.getByRole("button", { name: "Apply", exact: true }).click();
  await expect(dialog.getByRole("alert")).toHaveText(
    "Enter an http, https or mailto address.",
  );
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(
    page.getByRole("dialog", { name: "Compose email", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Edit link", exact: true }),
  ).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(body(page)).toBeFocused();
  await page.getByRole("button", { name: "Edit link", exact: true }).click();
  await dialog
    .getByLabel("Link address", { exact: true })
    .fill("mailto:test@example.test");
  await dialog.getByRole("button", { name: "Apply", exact: true }).click();
  await expect(body(page).locator("a")).toHaveAttribute(
    "href",
    "mailto:test@example.test",
  );
  await saved(page);
  expect(server.sendAttempts).toHaveLength(0);
  expect([...server.rows.values()][0].body).toBe("Format this");
  await page.reload();
  await expect(
    body(page).locator("u em strong, strong em u, a u em strong").first(),
  ).toHaveText("Format this");
});

test("legacy plain drafts stay unchanged until an edit and then retain their line breaks", async ({
  page,
}) => {
  const server = await setup(page);
  await body(page).fill("Seed");
  await saved(page);
  const row = [...server.rows.values()][0];
  row.body = "Legacy <text>\nNext line\n\nSecond paragraph";
  row.body_document = null;
  const count = server.saves.length;
  await page.reload();
  await expect(body(page)).toContainText("Legacy <text>");
  await expect(body(page).locator("p")).toHaveCount(2);
  expect(server.saves).toHaveLength(count);
  await body(page).press("ControlOrMeta+End");
  await body(page).press("!");
  await saved(page);
  expect(server.rows.get(row.id)!.body).toBe(row.body + "!");
  expect(server.rows.get(row.id)!.body_document?.version).toBe(1);
});

test("oversized paste is rejected with feedback and empty body cannot submit", async ({
  page,
}) => {
  const server = await setup(page);
  await page.getByLabel("To", { exact: true }).fill("test@example.test");
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(
    page
      .getByRole("dialog", { name: "Compose email", exact: true })
      .getByRole("alert"),
  ).toContainText("Write a message before sending.");
  expect(server.sendAttempts).toHaveLength(0);
  await body(page).fill("Keep this");
  await saved(page);
  await paste(page, `<p>${"x".repeat(50000)}</p>`);
  await expect(
    page
      .getByRole("dialog", { name: "Compose email", exact: true })
      .getByRole("alert"),
  ).toContainText("exceeds the editor limit");
  await expect(body(page)).toHaveText("Keep this");
  expect([...server.rows.values()][0].body).toBe("Keep this");
  await body(page).press("ControlOrMeta+End");
  await body(page).press("!");
  await saved(page);
  await expect(
    page
      .getByRole("dialog", { name: "Compose email", exact: true })
      .getByRole("alert"),
  ).toHaveCount(0);
});

test("rich save and interrupted send reuse the immutable saved revision", async ({
  page,
}) => {
  const server = await setup(page);
  server.interruptSaveOnce = true;
  await paste(page, "<p><strong>One formatted send</strong></p>");
  await expect(
    page.getByRole("button", { name: "Retry saving", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Retry saving", exact: true }).click();
  await saved(page);
  expect(server.rows.size).toBe(1);
  server.interruptSendOnce = true;
  await page.getByLabel("To", { exact: true }).fill("test@example.test");
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Check submission", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Check submission", exact: true })
    .click();
  await expect(
    page.getByText(
      "Accepted by Hostinger. Recipient delivery is not confirmed.",
      {
        exact: true,
      },
    ),
  ).toBeVisible();
  expect(server.remoteIntents).toBe(1);
  expect(server.sendAttempts).toHaveLength(2);
  expect(
    [...server.rows.values()][0].body_document?.doc.content?.[0].content?.[0]
      .marks?.[0].type,
  ).toBe("bold");
  await expect(body(page)).toHaveCount(0);
});
