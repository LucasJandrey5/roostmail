import { test, expect, type Page } from "@playwright/test";
import { a, b, fixture, openMailNavigation } from "./mail-fixture";
import { DraftServer } from "./draft-fixture";
const body = (page: Page) => page.getByLabel("Message", { exact: true });
const files = (page: Page) =>
  page.getByRole("region", { name: "Message attachments", exact: true });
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
async function attach(
  page: Page,
  name = "notes.txt",
  buffer = Buffer.from("café\nline\x00"),
) {
  const chooser = page.waitForEvent("filechooser");
  const button = page.getByRole("button", {
    name: "Attach files",
    exact: true,
  });
  await expect(button).toHaveText("");
  await button.click();
  await (await chooser).setFiles({ name, mimeType: "text/plain", buffer });
}
async function saved(page: Page) {
  await expect(page.getByText("Draft saved", { exact: true })).toBeVisible();
}

test("attachments persist across reload, native download, sender copy and removal", async ({
  page,
}, info) => {
  const server = await setup(page);
  await body(page).fill("With an attachment");
  await attach(page, "café.txt");
  await expect(
    files(page).getByRole("link", { name: "café.txt", exact: true }),
  ).toBeVisible();
  await saved(page);
  const toolbar = await page
    .getByRole("toolbar", { name: "Message formatting", exact: true })
    .boundingBox();
  const section = await files(page).boundingBox();
  expect(toolbar!.y + toolbar!.height).toBeLessThanOrEqual(section!.y + 1);
  const original = [...server.rows.values()][0];
  expect(original.attachment_ids).toHaveLength(1);
  const downloadEvent = page.waitForEvent("download");
  await files(page)
    .getByRole("link", { name: "café.txt", exact: true })
    .click();
  const download = await downloadEvent;
  expect(download.suggestedFilename()).toBe("café.txt");
  await page.reload();
  await expect(
    files(page).getByRole("link", { name: "café.txt", exact: true }),
  ).toBeVisible();
  await files(page)
    .getByRole("link", { name: "café.txt", exact: true })
    .locator("../..")
    .scrollIntoViewIfNeeded();
  const readyFile = await files(page)
    .getByRole("link", { name: "café.txt", exact: true })
    .locator("../..")
    .boundingBox();
  const send = await page
    .getByRole("dialog", { name: "Compose email", exact: true })
    .locator("footer")
    .boundingBox();
  expect(readyFile!.y + readyFile!.height).toBeLessThanOrEqual(send!.y);
  await page.screenshot({
    path: info.outputPath("compose-attachments.png"),
    fullPage: true,
  });
  await page.getByLabel("From", { exact: true }).selectOption(b);
  await page
    .getByRole("button", { name: "Use this sender", exact: true })
    .click();
  await expect(page.getByLabel("From", { exact: true })).toHaveValue(b);
  await expect(
    files(page).getByRole("link", { name: "café.txt", exact: true }),
  ).toBeVisible();
  await files(page)
    .getByRole("button", { name: "Remove café.txt", exact: true })
    .click();
  await saved(page);
  expect(server.rows.get(original.id)?.attachment_ids).toHaveLength(1);
  expect(
    [...server.rows.values()].find((row) => row.inbox_id === b)?.attachment_ids,
  ).toHaveLength(0);
  expect(server.remoteIntents).toBe(0);
});

test("lost upload response retries the same identity while pending files block send and close", async ({
  page,
}) => {
  const server = await setup(page);
  server.interruptUploadOnce = true;
  await body(page).fill("Retry an attachment");
  await attach(page);
  await expect(
    files(page).getByText("Upload failed. Retry or remove the file.", {
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Send", exact: true }),
  ).toBeDisabled();
  await expect(
    page.getByRole("button", { name: "Save and close", exact: true }),
  ).toBeDisabled();
  await files(page)
    .getByRole("button", { name: "Retry uploading notes.txt", exact: true })
    .click();
  await expect(
    files(page).getByRole("link", { name: "notes.txt", exact: true }),
  ).toBeVisible();
  await saved(page);
  expect(server.uploadAttempts).toHaveLength(2);
  expect(new Set(server.uploadAttempts).size).toBe(1);
  expect(server.uploads.size).toBe(1);
  await expect(
    page.getByRole("button", { name: "Send", exact: true }),
  ).toBeEnabled();
});

test("uploads continue while minimized and cancel never attaches a late response", async ({
  page,
}) => {
  const server = await setup(page);
  server.delayUpload = 1800;
  await body(page).fill("Upload while minimized");
  await attach(page);
  await expect(
    files(page).getByRole("button", { name: "Remove notes.txt", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Minimize composer", exact: true })
    .click();
  await expect(
    page.getByRole("complementary", {
      name: "Minimized composer",
      exact: true,
    }),
  ).toBeVisible();
  await expect
    .poll(() => [...server.rows.values()][0]?.attachment_ids?.length)
    .toBe(1);
  await page
    .getByRole("button", { name: "Resume Compose", exact: true })
    .click();
  await attach(page, "cancel.bin", Buffer.from("cancel"));
  await expect(
    files(page).getByRole("button", { name: "Remove cancel.bin", exact: true }),
  ).toBeVisible();
  await files(page)
    .getByRole("button", { name: "Remove cancel.bin", exact: true })
    .click();
  await saved(page);
  expect([...server.rows.values()][0].attachment_ids).toHaveLength(1);
  await expect(
    files(page).getByRole("link", { name: "cancel.bin", exact: true }),
  ).toHaveCount(0);
});

test("client limits reject oversized files and attachment membership survives failed saving", async ({
  page,
}) => {
  const server = await setup(page);
  await body(page).fill("File limits");
  await saved(page);
  await attach(page, "oversize.bin", Buffer.alloc(5 * 1024 * 1024 + 1));
  await expect(files(page).getByRole("alert")).toContainText("at most 5 MiB");
  expect(server.uploadAttempts).toHaveLength(0);
  server.failSave = true;
  await attach(page, "saved-later.bin", Buffer.from("recovery"));
  await expect(
    page.getByRole("button", { name: "Retry saving", exact: true }),
  ).toBeVisible();
  await page.reload();
  await expect(
    files(page).getByRole("link", { name: "saved-later.bin", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Retry saving", exact: true }),
  ).toBeVisible();
  server.failSave = false;
  await page.getByRole("button", { name: "Retry saving", exact: true }).click();
  await saved(page);
  expect([...server.rows.values()][0].attachment_ids).toHaveLength(1);
});

test("revoked upload authority clears private files and still permits closing", async ({
  page,
}) => {
  const server = await setup(page);
  await body(page).fill("Revoke attachment access");
  await saved(page);
  server.denied = true;
  await attach(page, "private-name.bin", Buffer.from("private"));
  await expect(body(page)).toHaveCount(0);
  await expect(files(page)).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Save and close", exact: true }),
  ).toBeEnabled();
  expect(
    await page.evaluate(() =>
      Object.keys(sessionStorage).some((key) =>
        key.startsWith("roostmail-draft-recovery:"),
      ),
    ),
  ).toBe(false);
  await page
    .getByRole("button", { name: "Save and close", exact: true })
    .click();
  await expect(
    page.getByRole("dialog", { name: "Compose email", exact: true }),
  ).toHaveCount(0);
});
