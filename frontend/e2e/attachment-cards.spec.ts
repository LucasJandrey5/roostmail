import { test, expect, type Page } from "@playwright/test";
import {
  a,
  firstThread,
  fixture,
  message,
  mockMessagePages,
  threadSummary,
  capture,
} from "./mail-fixture";

const mid = "60000000-0000-4000-8000-000000000001";
const aid = "70000000-0000-4000-8000-000000000001";
const preview = `/api/v1/inboxes/${a}/messages/${mid}/attachments/${aid}/preview`;
const url = `/?inbox=${a}&thread=${firstThread}`;
const png = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAUAAAACgCAIAAADywSLLAAADl0lEQVR4nO3cwY1QMQBDwS2HmiiC6rYNGuLEmUh7+D9ItmGmgijxu+bjFzDrI30A4D0BwzABwzABwzABwzABwzABwzABwzABwzABwzABwzABwzABwzABwzABwzABwzABwzABwzABwzABw7DbgL/1+Sv3AhMEDMMEDMMEDMMEDMMEfPoOz12u7jUBn9JLYNLl6l4T8Cm9BCZdru41AZ/SS2DS5epeE/ApvQQmXa7uNQGf0ktg0uXqXhPwKb0EJl2u7jUBn9JLYNLl6l4T8Cm9BCZdru41AZ/SS2DS5epeE/ApvQQmXa7uNQHDMAHDMAHDMAHDMAHDMAHDMAHDMAHDMAHDMAHDMAHDMAHDMAHDMAHDMAGfPkm7fMH/ioBP6fUi4AcEfEqvFwE/IOBTer0I+AEBn9LrRcAPCPiUXi8CfkDAp/R6EfADAoZhAoZhAoZhAoZhAoZhAoZhAoZhAoZhAoZhAoZhAoZhAoZhtwEDQQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYQKGYf/gv9AlfvCFn/xJwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91JHwI3SmfRK91InGTAQJGAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAYJmAY9hs09D+FTbB+5wAAAABJRU5ErkJggg==",
  "base64",
);

async function attachments(
  page: Page,
  filename = "sample.png",
  attachmentOnly = false,
) {
  await fixture(page, { member: true });
  await page.route("**/attachments/*/download-status", (route) =>
    route.fulfill({ json: { state: "unprepared", reason: "" } }),
  );
  let reads = 0;
  await page.route("**/read-state", (route) => {
    reads++;
    return route.fulfill({
      json: {
        thread: {
          ...threadSummary(),
          has_unread: false,
          unread_message_count: 0,
        },
        read_version: "2",
      },
    });
  });
  await mockMessagePages(page, (route) =>
    route.fulfill({
      json: {
        thread: {
          ...threadSummary(),
          has_unread: false,
          unread_message_count: 0,
        },
        read_version: "1",
        snapshot_token: "attachment-snapshot",
        items: [
          message({
            is_read: !attachmentOnly,
            ...(attachmentOnly ? { text: null, html: null } : {}),
            attachments: [
              {
                id: aid,
                filename,
                content_type: "image/png",
                size_bytes: 45133,
                content_id: null,
                preview_url: preview,
                download_url: preview.replace(/\/preview$/, "/download"),
              },
              {
                id: "70000000-0000-4000-8000-000000000002",
                filename: "report.pdf",
                download_url: `/api/v1/inboxes/${a}/messages/${mid}/attachments/70000000-0000-4000-8000-000000000002/download`,
                content_type: "application/pdf",
                size_bytes: 120000,
                content_id: null,
              },
            ],
          }),
        ],
      },
    }),
  );
  return () => reads;
}

test("compact attachment thumbnails open an authorized preview with keyboard focus and no read mutation", async ({
  page,
}) => {
  const reads = await attachments(page);
  let pending = true,
    fullRequests = 0;
  await page.route("**/attachments/*/preview*", (route) => {
    if (new URL(route.request().url()).searchParams.has("size")) {
      if (pending) {
        pending = false;
        return route.fulfill({ status: 202 });
      }
    } else fullRequests++;
    return route.fulfill({ contentType: "image/png", body: png });
  });
  await page.goto(url);
  const card = page.getByRole("button", {
    name: "Preview sample.png",
    exact: true,
  });
  await expect(card).toBeEnabled();
  await expect(card.locator("img")).toBeVisible();
  expect((await card.locator("..").boundingBox())?.width).toBe(180);
  expect(fullRequests).toBe(0);
  await page
    .getByRole("region", { name: "2 attachments", exact: true })
    .scrollIntoViewIfNeeded();
  await capture(page, `attachment-cards-${page.viewportSize()?.width}`);
  await card.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "sample.png", exact: true });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole("img")).toBeVisible();
  const bounds = await dialog.boundingBox();
  const viewport = page.viewportSize();
  expect(
    Math.abs(bounds!.x + bounds!.width / 2 - viewport!.width / 2),
  ).toBeLessThan(2);
  expect(
    Math.abs(bounds!.y + bounds!.height / 2 - viewport!.height / 2),
  ).toBeLessThan(2);
  await capture(page, `attachment-preview-${page.viewportSize()?.width}`);
  // Development Strict Mode may replay a mounted fetch; both start only on open.
  expect(fullRequests).toBeGreaterThanOrEqual(1);
  await page.keyboard.press("Tab");
  await expect(
    dialog.getByRole("button", { name: "Close preview" }),
  ).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(dialog).not.toBeVisible();
  await expect(card).toBeFocused();
  await card.click();
  await expect(dialog).toBeVisible();
  await dialog.getByRole("img").click();
  await expect(dialog).toBeVisible();
  await page.mouse.click(4, 4);
  await expect(dialog).not.toBeVisible();
  await expect(card).toBeFocused();
  await expect(page.getByText("report.pdf", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("button", {
      name: "report.pdf — preview unavailable",
      exact: true,
    }),
  ).toHaveCount(0);
  expect(reads()).toBe(0);
});

test("attachment preview failures retry and unavailable originals keep metadata", async ({
  page,
}) => {
  await attachments(page);
  let fail = true;
  await page.route("**/attachments/*/preview*", (route) => {
    if (fail) return route.fulfill({ status: 503 });
    return route.fulfill({ status: 204 });
  });
  await page.goto(url);
  const card = page.getByRole("button", {
    name: "Retry preview of sample.png",
    exact: true,
  });
  await expect(card).toBeEnabled();
  fail = false;
  await card.click();
  await expect(
    page.getByRole("button", {
      name: "sample.png — preview unavailable",
      exact: true,
    }),
  ).toBeDisabled();
  await expect(page.getByText("PNG · 44.1 KiB", { exact: true })).toBeVisible();
});

test("revoked attachment access clears private reading", async ({ page }) => {
  await attachments(page);
  await page.route("**/attachments/*/preview*", (route) =>
    route.fulfill({ status: 404 }),
  );
  const revoked = page.waitForResponse(
    (response) =>
      response.url().includes("/attachments/") && response.status() === 404,
  );
  await page.goto(url);
  await revoked;
  await expect(page.locator("[data-message]")).toHaveCount(0);
  await expect(page.getByRole("dialog")).toHaveCount(0);
});

test("viewing an attachment without a readable body leaves the message unread", async ({
  page,
}) => {
  const reads = await attachments(page, "sample.png", true);
  await page.route("**/attachments/*/preview*", (route) =>
    route.fulfill({ contentType: "image/png", body: png }),
  );
  await page.goto(url);
  const card = page.getByRole("button", {
    name: "Preview sample.png",
    exact: true,
  });
  await expect(card).toBeEnabled();
  await card.click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.getByRole("button", { name: "Close preview" }).click();
  await expect(card).toBeFocused();
  expect(reads()).toBe(0);
});

test("Portuguese dark compact attachments retain full names at 320px", async ({
  page,
}) => {
  await page.setViewportSize({ width: 320, height: 820 });
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      domain: "localhost",
      path: "/",
    },
  ]);
  await page.emulateMedia({ colorScheme: "dark" });
  const filename = "brand-guidelines-final-approved-version-december-2026.png";
  await attachments(page, filename);
  await page.route("**/attachments/*/preview*", (route) =>
    route.fulfill({ contentType: "image/png", body: png }),
  );
  await page.goto(url);
  const card = page.getByRole("button", {
    name: `Visualizar ${filename}`,
    exact: true,
  });
  await expect(card).toBeEnabled();
  await expect(card.locator("img")).toBeVisible();
  expect((await card.locator("..").boundingBox())?.width).toBe(180);
  await expect(card).toHaveAttribute("title", filename);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth,
    ),
  ).toBe(false);
  await page
    .getByRole("region", { name: "2 anexos", exact: true })
    .scrollIntoViewIfNeeded();
  await capture(page, "attachment-cards-mobile-dark");
  await card.click();
  await expect(
    page.getByRole("dialog", { name: filename, exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Fechar prévia" }).click();
  await expect(card).toBeFocused();
});

test("documents download exact originals while image previews remain independent", async ({
  page,
}) => {
  const reads = await attachments(page);
  let preparations = 0;
  const original = Buffer.from([0, 1, 255, 13, 10, 37, 80, 68, 70]);
  await page.route("**/attachments/*/preview*", (route) =>
    route.fulfill({ status: 204 }),
  );
  await page.route("**/attachments/*/download-status", (route) =>
    route.fulfill({ json: { state: "ready", reason: "" } }),
  );
  await page.route("**/attachments/*/download-requests", (route) => {
    preparations++;
    return route.fulfill({ json: { state: "ready", reason: "" } });
  });
  await page.route("**/attachments/*/download", (route) =>
    route.fulfill({
      contentType: "application/octet-stream",
      headers: { "Content-Disposition": 'attachment; filename="report.pdf"' },
      body: original,
    }),
  );
  await page.goto(url);
  const doc = page.getByRole("link", {
    name: "Download report.pdf",
    exact: true,
  });
  await expect(doc).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Download sample.png", exact: true }),
  ).toBeVisible();
  const downloadEvent = page.waitForEvent("download");
  await doc.click();
  const download = await downloadEvent;
  expect(download.suggestedFilename()).toBe("report.pdf");
  const stream = await download.createReadStream();
  const chunks: Buffer[] = [];
  for await (const chunk of stream!) chunks.push(Buffer.from(chunk));
  expect(Buffer.concat(chunks)).toEqual(original);
  expect(preparations).toBe(0);
  expect(reads()).toBe(0);
});

test("old document preparation polls once requested and offers bounded retry without changing the reader", async ({
  page,
}) => {
  const reads = await attachments(page);
  let prepared = false,
    attempts = 0,
    polls = 0;
  await page.route("**/attachments/*/preview*", (route) =>
    route.fulfill({ contentType: "image/png", body: png }),
  );
  await page.route("**/attachments/*/download-status", (route) =>
    route.fulfill({
      json: {
        state: prepared ? (++polls >= 2 ? "ready" : "pending") : "unprepared",
        reason: "",
      },
    }),
  );
  await page.route("**/attachments/*/download-requests", (route) => {
    attempts++;
    if (attempts === 1)
      return route.fulfill({
        json: { state: "retryable", reason: "retrieval_failed" },
      });
    prepared = true;
    return route.fulfill({
      status: 202,
      json: { state: "pending", reason: "" },
    });
  });
  await page.goto(url);
  const download = page.getByRole("button", {
    name: "Download report.pdf",
    exact: true,
  });
  await expect(download).toBeVisible();
  expect(attempts).toBe(0);
  await download.click();
  await expect(
    page.getByText("The file could not be prepared. Try again."),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Retry download of report.pdf", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "Download report.pdf", exact: true }),
  ).toBeDisabled();
  await expect(
    page.getByRole("link", { name: "Download report.pdf", exact: true }),
  ).toBeFocused();
  expect(attempts).toBe(2);
  expect(reads()).toBe(0);
  await capture(page, "attachment-downloads-ready");
});

test("download unavailability and rejected scoped references remain explicit", async ({
  page,
}) => {
  await attachments(page);
  await page.route("**/attachments/*/preview*", (route) =>
    route.fulfill({ status: 204 }),
  );
  await page.route("**/attachments/*/download-status", (route) =>
    route.fulfill({
      json: { state: "unavailable", reason: "original_unavailable" },
    }),
  );
  await page.goto(url);
  await expect(
    page.getByRole("button", { name: "Download report.pdf", exact: true }),
  ).toBeDisabled();
  await expect(
    page.getByText("The original file is no longer available."),
  ).toHaveCount(2);
  await expect(page.getByText("report.pdf", { exact: true })).toBeVisible();
});
