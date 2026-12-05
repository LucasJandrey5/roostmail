import { expect, test, type Page } from "@playwright/test";
import { mkdir } from "node:fs/promises";

async function capture(page: Page, name: string, project: string) {
  const directory = process.env.AUTH_CAPTURE_DIR;
  if (!directory) return;
  await mkdir(directory, { recursive: true });
  await page.evaluate(() => {
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    document.querySelectorAll(".table-scroll").forEach(element => { element.scrollLeft = 0; });
    window.scrollTo(0, 0);
  });
  expect(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth)).toBe(false);
  await page.screenshot({
    path: `${directory}/${name}-${project}.png`,
    fullPage: true,
    animations: "disabled",
  });
}

test.skip(
  process.env.AUTH_BROWSER_TESTS !== "true",
  "Run make test-browser-auth to use a disposable installation.",
);

test.setTimeout(90_000);

const administrator = "browser-admin@example.test";
const password = "A browser testing passphrase 630!";
const updatedPassword = "A changed browser passphrase 985!";

async function signInAdministrator(page: Page) {
  await page.goto("/");
  await expect(page.locator("main h1")).toBeVisible();
  const setup = page.getByRole("heading", {
    name: "Create your administrator account.",
  });
  if (await setup.isVisible()) {
    await page
      .getByLabel("Name", { exact: true })
      .fill("Browser Administrator");
    await page.getByLabel("Email", { exact: true }).fill(administrator);
    await page.getByLabel("Password", { exact: true }).fill(password);
    await page
      .getByRole("button", {
        name: "Create administrator account",
        exact: true,
      })
      .click();
    await expect(
      page
        .getByRole("link", { name: "Settings", exact: true })
        .or(page.getByRole("link", { name: "Go to sign in" })),
    ).toBeVisible();
    if (await page.getByRole("link", { name: "Go to sign in" }).isVisible()) {
      await page.getByRole("link", { name: "Go to sign in" }).click();
      await expect(
        page.getByRole("heading", { name: "Welcome back." }),
      ).toBeVisible();
    }
  }
  if (await page.getByRole("heading", { name: "Welcome back." }).isVisible()) {
    await page.getByLabel("Email", { exact: true }).fill(administrator);
    await page.getByLabel("Password", { exact: true }).fill(password);
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
  }
  await page.getByRole("link", { name: "Settings", exact: true }).click();
  await expect(
    page.getByRole("navigation", { name: "Workspace sections" }),
  ).toBeVisible();
}

test("administrator invites a member, passwords revoke sessions, and deactivation removes access", async ({
  page,
  browser,
}, info) => {
  await page.setViewportSize(
    info.project.name === "mobile"
      ? { width: 390, height: 844 }
      : { width: 1440, height: 1000 },
  );
  await page.emulateMedia({
    colorScheme: info.project.name === "mobile" ? "dark" : "light",
  });
  await signInAdministrator(page);
  let teamUnavailable = true;
  await page.route("**/api/v1/admin/users", async (route) => {
    if (teamUnavailable && route.request().method() === "GET") {
      await route.fulfill({ status: 503, json: { error: "Team unavailable. Try again." } });
    } else {
      await route.continue();
    }
  });
  await page.getByRole("button", { name: "Team", exact: true }).click();
  await expect(page.getByRole("main").getByRole("alert")).toBeVisible();
  await expect(page.getByRole("button", { name: "Try again", exact: true })).toBeVisible();
  await capture(page, "team-unavailable", info.project.name);
  teamUnavailable = false;
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await expect(page.getByRole("cell", { name: new RegExp(administrator) })).toBeVisible();
  await page.unroute("**/api/v1/admin/users");
  const email = `${info.project.name}-${Date.now()}@example.test`;
  await page.getByLabel("Email", { exact: true }).fill(email);
  await page
    .getByRole("button", { name: "Create invitation", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Invitation link ready" }),
  ).toBeVisible();
  const link = await page
    .getByLabel("Invitation link", { exact: true })
    .inputValue();
  expect(link).toContain("/invite#token=");

  const memberContext = await browser.newContext({
    baseURL: process.env.APP_URL,
    viewport: page.viewportSize(),
    colorScheme: info.project.name === "mobile" ? "dark" : "light",
  });
  const secondContext = await browser.newContext({
    baseURL: process.env.APP_URL,
    viewport: page.viewportSize(),
  });
  try {
    const member = await memberContext.newPage();
    await member.goto(link);
    await expect(member.getByLabel("Email", { exact: true })).toHaveValue(
      email,
    );
    expect(new URL(member.url()).hash).toBe("");
    await member.getByLabel("Name", { exact: true }).fill("Invited Member");
    await member.getByLabel("Password", { exact: true }).fill(password);
    await member
      .getByRole("button", { name: "Show password", exact: true })
      .click();
    await expect(
      member.getByLabel("Password", { exact: true }),
    ).toHaveAttribute("type", "text");
    await member
      .getByRole("button", { name: "Create your account", exact: true })
      .click();
    await member.getByRole("link", { name: "Settings", exact: true }).click();
    await expect(
      member.getByRole("navigation", { name: "Workspace sections" }),
    ).toBeVisible();
    await expect(
      member.getByRole("button", { name: "Team", exact: true }),
    ).toHaveCount(0);
    expect((await member.request.get("/api/v1/admin/users")).status()).toBe(
      403,
    );
    const cookies = await memberContext.cookies();
    expect(
      cookies.find((cookie) => cookie.name === "ti_session")?.httpOnly,
    ).toBe(true);
    expect(await member.evaluate(() => document.cookie)).not.toContain(
      "ti_session",
    );

    const second = await secondContext.newPage();
    await second.goto("/login");
    await second.getByLabel("Email", { exact: true }).fill(email);
    await second.getByLabel("Password", { exact: true }).fill(password);
    await second.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(
      second.getByRole("link", { name: "Settings", exact: true }),
    ).toBeVisible();

    await member
      .getByRole("button", { name: "Your account", exact: true })
      .click();
    await member.getByLabel("Current password", { exact: true }).fill(password);
    await member
      .getByLabel("New password", { exact: true })
      .fill(updatedPassword);
    await member
      .getByRole("button", { name: "Update password", exact: true })
      .click();
    await expect(member.getByRole("status")).toContainText("Password updated");
    await capture(member, "account", info.project.name);
    expect((await second.request.get("/api/v1/auth/me")).status()).toBe(401);

    await page.getByRole("button", { name: "Team", exact: true }).click();
    await page
      .getByRole("button", { name: "Refresh members", exact: true })
      .click();
    const row = page.getByRole("row").filter({ hasText: email });
    await expect(row).toBeVisible();
    await row.getByRole("button", { name: "Deactivate", exact: true }).click();
    await expect(row).toContainText("Inactive");
    await member.reload();
    await expect(
      member.getByRole("heading", { name: "Welcome back." }),
    ).toBeVisible();
    await member.getByLabel("Email", { exact: true }).fill(email);
    await member.getByLabel("Password", { exact: true }).fill(updatedPassword);
    await member.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(member.getByRole("main").getByRole("alert")).toContainText(
      "Email or password is incorrect",
    );
    await row.getByRole("button", { name: "Reactivate", exact: true }).click();
    await expect(row).toContainText("Active");
    const dismiss = page.getByRole("button", {
      name: "Dismiss invitation link",
    });
    if (await dismiss.isVisible()) await dismiss.click();
    await capture(page, "team", info.project.name);
  } finally {
    await memberContext.close();
    await secondContext.close();
  }
});

test("failed and rejected sign-ins appear in administrator audit and logout clears access", async ({
  page,
  browser,
}, info) => {
  await page.setViewportSize(
    info.project.name === "mobile"
      ? { width: 390, height: 844 }
      : { width: 1440, height: 1000 },
  );
  await page.emulateMedia({
    colorScheme: info.project.name === "mobile" ? "dark" : "light",
  });
  await signInAdministrator(page);
  const context = await browser.newContext({ baseURL: process.env.APP_URL });
  try {
    const visitor = await context.newPage();
    await visitor.goto("/login");
    const email = `unknown-${Date.now()}@example.test`;
    await visitor.getByLabel("Email", { exact: true }).fill(email);
    await visitor
      .getByLabel("Password", { exact: true })
      .fill("An incorrect testing password!");
    await visitor.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(visitor.getByRole("main").getByRole("alert")).toContainText(
      "Email or password is incorrect",
    );
    const rejected = await visitor.request.post("/api/v1/auth/login", {
      headers: { Origin: process.env.APP_URL! },
      data: { email, password: "wrong" },
    });
    expect(rejected.status()).toBe(403);
    await page
      .getByRole("button", { name: "Login history", exact: true })
      .click();
    await expect(
      page.getByRole("row").filter({ hasText: email }),
    ).toContainText("failure");
    await expect(page.getByRole("table")).toContainText("request rejected");
    await expect(page.getByRole("table")).not.toContainText(password);
    await capture(page, "audit", info.project.name);
    expect(
      (await page.request.get("/api/v1/auth/context")).headers()[
        "cache-control"
      ],
    ).toBe("no-store");
    await page
      .getByRole("button", { name: "Sign out", exact: true })
      .filter({ visible: true })
      .click();
    await expect(
      page.getByRole("heading", { name: "Welcome back." }),
    ).toBeVisible();
    await capture(page, "login", info.project.name);
    expect(
      (await page.request.get("/api/v1/admin/login-attempts")).status(),
    ).toBe(401);
    expect(
      (await page.context().cookies()).some(
        (cookie) => cookie.name === "ti_session",
      ),
    ).toBe(false);
  } finally {
    await context.close();
  }
});
