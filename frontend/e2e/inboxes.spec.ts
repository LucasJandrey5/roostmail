import { expect, test, type APIRequestContext } from "@playwright/test";
import { mkdir } from "node:fs/promises";

// This journey creates only synthetic data and must be explicitly pointed at a
// disposable stack. It never initializes the normal development installation.
test.skip(
  process.env.INBOX_E2E !== "1",
  "Use an isolated stack and INBOX_E2E=1.",
);

const adminEmail = "inbox-admin@example.test";
const password = "Local inbox testing passphrase 47!";

async function mutate(
  request: APIRequestContext,
  path: string,
  method: string,
  data: unknown = {},
) {
  const context = await request.get("/api/v1/auth/context");
  expect(context.ok()).toBeTruthy();
  const auth = await context.json();
  return request.fetch(`/api/v1${path}`, {
    method,
    data,
    headers: { Origin: process.env.APP_URL!, "X-CSRF-Token": auth.csrf_token },
  });
}

test("admin manages inboxes and member access is enforced through real sessions", async ({
  page,
  browser,
}, testInfo) => {
  test.setTimeout(120_000);
  const context = await page.request.get("/api/v1/auth/context");
  const status = await context.json();
  if (!status.initialized) {
    const setup = await mutate(page.request, "/setup/administrator", "POST", {
      name: "Inbox administrator",
      email: adminEmail,
      password,
    });
    expect([201, 409]).toContain(setup.status());
  }
  const login = await mutate(page.request, "/auth/login", "POST", {
    email: adminEmail,
    password,
  });
  expect(login.ok()).toBeTruthy();
  const suffix = `${testInfo.project.name}-${Date.now()}`;
  const memberName = `Member ${testInfo.project.name}`;
  const memberEmail = `${suffix}@example.test`;
  const invited = await mutate(page.request, "/admin/invitations", "POST", {
    email: memberEmail,
  });
  expect(invited.status()).toBe(201);
  const invitation = await invited.json();
  const memberContext = await browser.newContext({
    baseURL: process.env.APP_URL,
  });
  try {
    const accepted = await mutate(
      memberContext.request,
      "/auth/accept-invitation",
      "POST",
      { name: memberName, password, token: invitation.token },
    );
    expect(accepted.status()).toBe(201);
    const member = (await accepted.json()).user;
    await page.goto("/settings");
    await page.goto(
      `/settings?connection=${process.env.INBOX_E2E_CONNECTION_ID}`,
    );
    await page
      .getByRole("button", { name: "Create inbox", exact: true })
      .click();
    await expect(page.getByLabel("Inbox name")).toBeFocused();
    await page.getByLabel("Inbox name").fill(`Support ${suffix}`);
    await page
      .getByLabel("Email address", { exact: true })
      .fill(`support-${suffix}@example.test`);
    await page
      .getByRole("form", { name: "Create inbox" })
      .getByRole("button", { name: "Create inbox", exact: true })
      .click();
    await page.getByRole("link", { name: "Open inbox", exact: true }).click();
    await expect(
      page.getByRole("heading", { name: `Support ${suffix}` }),
    ).toBeFocused();
    const inboxID = new URL(page.url()).searchParams.get("inbox")!;
    const ownPath = `/api/v1/inboxes/${inboxID}`;
    expect((await memberContext.request.get(ownPath)).status()).toBe(404);
    expect(
      (await memberContext.request.get("/api/v1/admin/inboxes")).status(),
    ).toBe(403);
    await page.getByRole("button", { name: "Access", exact: true }).click();
    await page
      .getByLabel("Team member", { exact: true })
      .selectOption(member.id);
    await page.getByLabel("Access level", { exact: true }).selectOption("read");
    await page.getByRole("button", { name: "Grant access" }).click();
    await expect(page.getByRole("status")).toHaveText("Inbox access saved.");
    await expect(page.getByRole("status")).toBeFocused();

    const memberPage = await memberContext.newPage();
    await memberPage.goto("/settings");
    await expect(
      memberPage.getByRole("heading", { name: "My inboxes." }),
    ).toBeVisible();
    await expect(
      memberPage
        .getByRole("list", { name: "Inboxes", exact: true })
        .getByRole("button"),
    ).toHaveCount(1);
    await expect(
      memberPage.getByText("Read only", { exact: true }),
    ).toBeVisible();
    await memberPage
      .getByRole("button", { name: new RegExp(`Support ${suffix}`) })
      .click();
    await expect(memberPage.getByText("Your access: read only")).toBeVisible();
    await expect(
      memberPage.getByRole("heading", { name: `Support ${suffix}` }),
    ).toBeFocused();
    expect((await memberContext.request.get(ownPath)).status()).toBe(200);

    const screenshotDir = "../.impeccable/review/inboxes";
    await mkdir(screenshotDir, { recursive: true });
    await page.emulateMedia({ reducedMotion: "reduce" });
    if (testInfo.project.name === "desktop")
      await page.setViewportSize({ width: 1440, height: 1000 });
    else await page.setViewportSize({ width: 390, height: 844 });
    await page.screenshot({
      path: `${screenshotDir}/${testInfo.project.name}.png`,
      fullPage: true,
    });
    await page.getByRole("button", { name: "Dark theme", exact: true }).click();
    await expect(
      page.getByRole("button", { name: "Dark theme", exact: true }),
    ).toHaveAttribute("aria-pressed", "true");
    await page.screenshot({
      path: `${screenshotDir}/${testInfo.project.name}-dark.png`,
      fullPage: true,
    });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);

    await page
      .getByLabel(`Access for ${memberName}`, { exact: true })
      .selectOption("send");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(page.getByRole("status")).toHaveText("Inbox access saved.");
    await expect(page.getByRole("status")).toBeFocused();
    expect(
      (await (await memberContext.request.get(ownPath)).json()).can_send,
    ).toBe(true);

    await page.getByRole("button", { name: "Settings", exact: true }).click();
    await page.getByLabel("Inbox is active").uncheck();
    await page.getByRole("button", { name: "Save settings" }).click();
    await expect(page.getByRole("status")).toHaveText("Inbox settings saved.");
    expect((await memberContext.request.get(ownPath)).status()).toBe(404);
    expect((await page.request.get(ownPath)).status()).toBe(200);
    await page.getByLabel("Inbox is active").check();
    await page.getByRole("button", { name: "Save settings" }).click();
    await expect(page.getByRole("status")).toHaveText("Inbox settings saved.");
    expect((await memberContext.request.get(ownPath)).status()).toBe(200);

    await page.getByRole("button", { name: "Access", exact: true }).click();
    await page
      .getByRole("button", { name: `Remove access for ${memberName}` })
      .click();
    await expect(
      page.getByRole("button", { name: "Remove access", exact: true }),
    ).toBeFocused();
    await page.getByRole("button", { name: "Cancel", exact: true }).click();
    await expect(
      page.getByRole("button", { name: `Remove access for ${memberName}` }),
    ).toBeFocused();
    await page
      .getByRole("button", { name: `Remove access for ${memberName}` })
      .click();
    await page
      .getByRole("button", { name: "Remove access", exact: true })
      .click();
    await expect(page.getByRole("status")).toHaveText("Inbox access removed.");
    await expect(page.getByRole("status")).toBeFocused();
    expect((await memberContext.request.get(ownPath)).status()).toBe(404);
    await memberPage.reload();
    await expect(memberPage.getByRole("main").getByRole("alert")).toContainText(
      "This inbox is not available.",
    );
    await expect(
      memberPage.getByRole("heading", { name: `Support ${suffix}` }),
    ).toHaveCount(0);
    await memberPage.getByRole("button", { name: "All inboxes" }).click();
    await expect(
      memberPage.getByRole("heading", { name: "No inbox access yet." }),
    ).toBeVisible();

    await page.getByRole("button", { name: "All inboxes" }).click();
    await expect(
      page.getByRole("heading", { name: "Connections", exact: true }),
    ).toBeFocused();
    await page.goto(
      `/settings?connection=${process.env.INBOX_E2E_CONNECTION_ID}`,
    );
    await page
      .getByRole("button", { name: "Create inbox", exact: true })
      .click();
    await page.getByLabel("Inbox name").fill("Duplicate inbox");
    await page
      .getByLabel("Email address", { exact: true })
      .fill(`SUPPORT-${suffix}@example.test`);
    await page
      .getByRole("form", { name: "Create inbox" })
      .getByRole("button", { name: "Create inbox", exact: true })
      .click();
    await expect(page.getByRole("main").getByRole("alert")).toContainText(
      "This email address already belongs to an inbox.",
    );
    await expect(page.getByLabel("Inbox name")).toHaveValue("Duplicate inbox");
  } finally {
    await memberContext.close();
  }
});
