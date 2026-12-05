import { mockMessagePages } from "./mail-fixture";
import { test, expect, type Page } from "@playwright/test";
import {
  a,
  b,
  firstThread,
  fixture,
  message,
  threadSummary,
  chooseAccount,
  capture,
} from "./mail-fixture";

const id = "60000000-0000-4000-8000-000000000001";
const url = `/?inbox=${a}&thread=${firstThread}`;
const avatarPath = `/api/v1/inboxes/${a}/messages/${id}/sender-avatar`;
const png = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLbtAAAAABJRU5ErkJggg==",
  "base64",
);

async function avatars(
  page: Page,
  options: { src?: string; sender?: string; member?: boolean } = {},
) {
  await fixture(page, { member: options.member });
  await page.route("**/mail-status", (route) =>
    route.fulfill({
      json: {
        inbox_id: new URL(route.request().url()).pathname.split("/")[4],
        history_state: "complete",
        folders: ["inbox", "sent", "archive", "spam", "trash"].map(
          (folder) => ({ folder, total_threads: 1, unread_threads: 0 }),
        ),
        capabilities: {
          can_change_own_read_state: true,
          can_change_shared_state: !options.member,
          can_send: !options.member,
        },
        connection: { state: "connected", error_code: "", updated_at: null },
        history: { state: "complete", error_code: "", updated_at: null },
        receiving: { state: "ready", error_code: "", updated_at: null },
        sending: { state: "ready", error_code: "", updated_at: null },
      },
    }),
  );
  await mockMessagePages(page, async (route) => {
    const inbox = new URL(route.request().url()).pathname.split("/")[4];
    await route.fulfill({
      json: {
        thread: {
          ...threadSummary(inbox),
          has_unread: false,
          unread_message_count: 0,
        },
        items: [
          message({
            inbox_id: inbox,
            from: options.sender ?? "Alex Morgan <alex@example.org>",
            is_read: true,
            ...(options.src ? { sender_avatar_url: options.src } : {}),
          }),
        ],
        read_version: "0",
        snapshot_token: "avatar-snapshot",
      },
    });
  });
}

test("initials stay stable during lookup and a local logo replaces them", async ({
  page,
}) => {
  await avatars(page, { src: avatarPath });
  let release!: () => void;
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  let requests = 0;
  await page.route("**/sender-avatar", async (route) => {
    requests++;
    if (requests === 1)
      return route.fulfill({ status: 202, headers: { "Retry-After": "2" } });
    await hold;
    return route.fulfill({ contentType: "image/png", body: png });
  });
  const remote: string[] = [];
  page.on("request", (request) => {
    if (
      !request.url().startsWith("http://localhost") &&
      !request.url().startsWith("http://127.0.0.1")
    )
      remote.push(request.url());
  });
  await page.goto(url, { waitUntil: "domcontentloaded" });
  const avatar = page.locator(
    "[data-sender-avatar]:not([data-list-sender-avatar])",
  );
  await expect(avatar).toHaveText("AM");
  const box = await avatar.boundingBox();
  release();
  const image = avatar.locator("img");
  await expect(image).toBeVisible();
  await expect(image).toHaveAttribute("src", /^blob:/);
  await expect
    .poll(() =>
      image.evaluate((element: HTMLImageElement) => element.naturalWidth),
    )
    .toBeGreaterThan(0);
  expect(await avatar.boundingBox()).toEqual(box);
  expect(remote).toEqual([]);
  await expect(
    page.getByRole("button", { name: "Reply", exact: true }),
  ).toBeVisible();
});

test("missing, failed and personal images retain useful initials", async ({
  page,
}) => {
  await avatars(page, {
    src: avatarPath,
    sender: '"João Silva" <joao@example.org>',
    member: true,
  });
  await page.route("**/sender-avatar", (route) =>
    route.fulfill({ status: 204 }),
  );
  await page.goto(url, { waitUntil: "domcontentloaded" });
  await expect(
    page.locator("[data-sender-avatar]:not([data-list-sender-avatar])"),
  ).toHaveText("JS");
  await expect(
    page.getByRole("button", { name: "Reply", exact: true }),
  ).toHaveCount(0);
  await page.route("**/sender-avatar", (route) =>
    route.fulfill({ status: 503 }),
  );
  await page.reload({ waitUntil: "domcontentloaded" });
  await expect(
    page.locator("[data-sender-avatar]:not([data-list-sender-avatar])"),
  ).toHaveText("JS");
  await page.goto("about:blank");
  await avatars(page, { sender: "jose.silva@gmail.com", member: true });
  let requests = 0;
  await page.route("**/sender-avatar", (route) => {
    requests++;
    return route.fulfill({ status: 204 });
  });
  await page.goto(url, { waitUntil: "domcontentloaded" });
  await expect(
    page.locator("[data-sender-avatar]:not([data-list-sender-avatar])"),
  ).toHaveText("JO");
  expect(requests).toBe(0);
});

test("revoked avatar access clears private reading and obsolete images cannot return", async ({
  page,
}) => {
  await avatars(page, { src: avatarPath });
  await page.route("**/sender-avatar", (route) =>
    route.fulfill({ status: 404 }),
  );
  const revoked = page.waitForResponse(
    (response) =>
      response.url().endsWith("/sender-avatar") && response.status() === 404,
  );
  await page.goto(url, { waitUntil: "domcontentloaded" });
  await revoked;
  await expect(page.locator("[data-message]")).toHaveCount(0);
  await avatars(page, { src: avatarPath });
  let release!: () => void;
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/sender-avatar", async (route) => {
    await hold;
    await route
      .fulfill({ contentType: "image/png", body: png })
      .catch(() => {});
  });
  await page.goto(url, { waitUntil: "domcontentloaded" });
  await expect(
    page.locator("[data-sender-avatar]:not([data-list-sender-avatar])"),
  ).toHaveText("AM");
  await page
    .getByRole("button", { name: "Back to conversations", exact: true })
    .click();
  await chooseAccount(page, b);
  release();
  await expect(
    page.locator("[data-sender-avatar]:not([data-list-sender-avatar]) img"),
  ).toHaveCount(0);
  await expect(page).toHaveURL(new RegExp(b));
});

test("only a same-origin reference for this exact message is accepted", async ({
  page,
}) => {
  await avatars(page, { src: "https://external.example.org/logo.png" });
  let external = false;
  await page.route("https://external.example.org/**", (route) => {
    external = true;
    return route.abort();
  });
  await page.goto(url, { waitUntil: "domcontentloaded" });
  await expect(page.locator("[data-message]")).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Try again", exact: true }),
  ).toBeVisible();
  expect(external).toBe(false);
});

test("header fits desktop and narrow Portuguese layouts in both themes", async ({
  page,
}, info) => {
  await avatars(page, {
    src: avatarPath,
    sender:
      "Equipe de Atendimento Internacional <atendimento.internacional@example.org>",
  });
  await page.route("**/sender-avatar", (route) =>
    route.fulfill({ contentType: "image/png", body: png }),
  );
  await page.setViewportSize(
    info.project.name === "mobile"
      ? { width: 320, height: 800 }
      : { width: 1440, height: 1000 },
  );
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      domain: "localhost",
      path: "/",
    },
  ]);
  for (const theme of ["light", "dark"]) {
    await page.addInitScript(
      (value) => localStorage.setItem("roostmail-theme", value),
      theme,
    );
    await page.goto(url, { waitUntil: "domcontentloaded" });
    await page.evaluate(
      (value) => (document.documentElement.dataset.theme = value),
      theme,
    );
    await expect(
      page.locator("[data-sender-avatar]:not([data-list-sender-avatar]) img"),
    ).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Responder", exact: true }),
    ).toBeVisible();
    await expect(page.locator("[data-message] h3")).toContainText(
      "Equipe de Atendimento",
    );
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    await capture(page, `sender-avatar-${info.project.name}-${theme}`);
  }
});
