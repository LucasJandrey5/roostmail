import {
  expect,
  test,
  type Page,
  type APIRequestContext,
} from "@playwright/test";
import { createHmac } from "node:crypto";
import { mkdir } from "node:fs/promises";
import english from "../messages/en.json";
import portuguese from "../messages/pt-BR.json";

test.skip(
  process.env.TOTP_E2E !== "true",
  "Use make test-totp for an isolated installation.",
);
test.setTimeout(120_000);
test.use({ locale: "en-US" });
const email = "totp-browser-admin@example.test";
const password = "A private authenticator testing passphrase 739!";

// Independent fixture algorithm. The app never supplies a test-only code API.
function code(secret: string) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = "";
  for (const c of secret)
    bits += alphabet.indexOf(c).toString(2).padStart(5, "0");
  const bytes = Buffer.from(
    bits.match(/.{8}/g)!.map((byte) => parseInt(byte, 2)),
  );
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const hash = createHmac("sha1", bytes).update(counter).digest();
  const offset = hash[hash.length - 1] & 15;
  return ((hash.readUInt32BE(offset) & 0x7fffffff) % 1000000)
    .toString()
    .padStart(6, "0");
}
async function request(
  api: APIRequestContext,
  path: string,
  body: unknown,
  method = "POST",
) {
  const context = await (await api.get("/api/v1/auth/context")).json();
  const response = await api.fetch(`/api/v1${path}`, {
    method,
    headers: {
      Origin: process.env.APP_URL!,
      "X-CSRF-Token": context.csrf_token,
      "Content-Type": "application/json",
    },
    data: body,
  });
  expect(response.ok()).toBe(true);
  return response.json();
}
async function capture(page: Page, name: string, project: string) {
  const directory = process.env.TOTP_CAPTURE_DIR;
  if (!directory) return;
  await mkdir(directory, { recursive: true });
  await page.evaluate(() => {
    if (document.activeElement instanceof HTMLElement)
      document.activeElement.blur();
    window.scrollTo({ top: 0, left: 0, behavior: "instant" });
  });
  await page.waitForFunction(() => window.scrollY === 0);
  await page.evaluate(
    () =>
      new Promise<void>((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
      ),
  );
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth,
    ),
  ).toBe(false);
  await page.screenshot({
    path: `${directory}/${name}-${project}.png`,
    fullPage: true,
    animations: "disabled",
  });
}
async function signIn(page: Page) {
  await page.goto("/");
  await expect(page.locator("main h1")).toBeVisible();
  if (
    await page
      .getByRole("heading", { name: english.Auth.setupTitle })
      .isVisible()
  ) {
    await page
      .getByLabel(english.Common.name, { exact: true })
      .fill("TOTP Administrator");
    await page.getByLabel(english.Common.email, { exact: true }).fill(email);
    await page
      .getByLabel(english.Common.password, { exact: true })
      .fill(password);
    await page
      .getByRole("button", { name: english.Auth.createAdmin, exact: true })
      .click();
  } else {
    await page.getByLabel(english.Common.email, { exact: true }).fill(email);
    await page
      .getByLabel(english.Common.password, { exact: true })
      .fill(password);
    await page
      .getByRole("button", { name: english.Auth.signIn, exact: true })
      .click();
  }
  await page.getByRole("link", { name: english.Common.settings, exact: true }).click();
}

async function requiredFeedback(page: Page, message: string) {
  const feedback = page.getByRole("main").getByRole("alert");
  await expect(feedback).toHaveText(message);
  await expect(feedback).toBeFocused();
}

test("authenticator enrollment, required policy, restricted sessions and recovery", async ({
  page,
  browser,
}, info) => {
  const mobile = info.project.name === "mobile",
    messages = mobile ? portuguese : english;
  await page.setViewportSize(
    mobile ? { width: 390, height: 844 } : { width: 1440, height: 1000 },
  );
  await page.emulateMedia({ colorScheme: mobile ? "dark" : "light" });
  await signIn(page);
  await expect(
    page.getByRole("navigation", { name: english.Common.sections }),
  ).toBeVisible();
  if (mobile) {
    await page.locator(".language-switcher select").selectOption("pt-BR");
    await expect(page.locator("html")).toHaveAttribute("lang", "pt-BR");
  }
  await page
    .getByRole("button", { name: messages.Common.account, exact: true })
    .click();
  let settings = page.locator(".mfa-settings");
  await settings
    .getByRole("button", { name: messages.MFA.start, exact: true })
    .click();
  await expect(
    settings.getByLabel(messages.Account.currentPassword, { exact: true }),
  ).toBeFocused();
  await settings
    .getByRole("button", { name: messages.MFA.start, exact: true })
    .click();
  await requiredFeedback(page, messages.Errors.mfa_password_required);
  await settings
    .getByLabel(messages.Account.currentPassword, { exact: true })
    .fill(password);
  await settings
    .getByRole("button", { name: messages.MFA.start, exact: true })
    .click();
  await expect(settings.getByLabel(messages.MFA.setupKey)).toBeVisible();
  const secret = await settings.getByLabel(messages.MFA.setupKey).inputValue();
  await expect(settings.locator("canvas")).toHaveAttribute("width", "200");
  await capture(page, "enrollment", info.project.name);
  // Language switches retain the private in-progress setup key.
  await page
    .locator(".language-switcher select")
    .selectOption(mobile ? "en" : "pt-BR");
  await expect(
    page.getByLabel(mobile ? english.MFA.setupKey : portuguese.MFA.setupKey),
  ).toHaveValue(secret);
  await page
    .locator(".language-switcher select")
    .selectOption(mobile ? "pt-BR" : "en");
  await settings
    .getByRole("button", { name: messages.MFA.confirm, exact: true })
    .click();
  await requiredFeedback(page, messages.Errors.mfa_code_required);
  await settings
    .getByLabel(messages.MFA.code, { exact: true })
    .fill(code(secret));
  await settings
    .getByRole("button", { name: messages.MFA.confirm, exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: messages.MFA.saveCodes }),
  ).toBeVisible();
  const codes = await page.locator(".recovery-codes code").allTextContents();
  expect(codes).toHaveLength(10);
  await capture(page, "recovery", info.project.name);
  const download = page.waitForEvent("download");
  await page
    .getByRole("button", { name: messages.MFA.download, exact: true })
    .click();
  expect((await download).suggestedFilename()).toBe(
    "roostmail-recovery-codes.txt",
  );
  await page
    .getByRole("button", { name: messages.MFA.saved, exact: true })
    .click();
  await page.getByRole("link", { name: messages.Common.settings, exact: true }).click();
  await expect(
    page.getByRole("navigation", { name: messages.Common.sections }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: messages.Common.account, exact: true })
    .click();
  settings = page.locator(".mfa-settings");
  await expect(
    settings.getByLabel(messages.Account.currentPassword, { exact: true }),
  ).toHaveCount(0);
  await capture(page, "overview", info.project.name);
  await page.setViewportSize({
    width: mobile ? 320 : 720,
    height: mobile ? 844 : 1000,
  });
  await capture(page, "overview-reflow", info.project.name);
  await page.setViewportSize(
    mobile ? { width: 390, height: 844 } : { width: 1440, height: 1000 },
  );
  await page.emulateMedia({ colorScheme: mobile ? "light" : "dark" });
  await page
    .locator(".language-switcher select")
    .selectOption(mobile ? "en" : "pt-BR");
  await capture(page, "overview-alternate", info.project.name);
  await page
    .locator(".language-switcher select")
    .selectOption(mobile ? "pt-BR" : "en");
  await page.emulateMedia({ colorScheme: mobile ? "dark" : "light" });
  await settings
    .getByRole("button", { name: messages.MFA.regenerate, exact: true })
    .click();
  await expect(
    settings.getByRole("heading", {
      name: messages.MFA.regenerateConfirmTitle,
      exact: true,
    }),
  ).toBeFocused();
  await capture(page, "management", info.project.name);
  await settings
    .getByRole("button", { name: messages.MFA.regenerate, exact: true })
    .click();
  await requiredFeedback(page, messages.Errors.mfa_password_required);
  await settings.locator("#mfa-confirm-password").fill(password);
  await settings
    .getByRole("button", { name: messages.MFA.regenerate, exact: true })
    .click();
  await requiredFeedback(page, messages.Errors.mfa_code_required);
  await settings
    .getByRole("button", { name: messages.Common.cancel, exact: true })
    .click();
  await expect(
    settings.getByRole("button", {
      name: messages.MFA.regenerate,
      exact: true,
    }),
  ).toBeFocused();
  await expect(
    settings.getByLabel(messages.Account.currentPassword, { exact: true }),
  ).toHaveCount(0);
  await settings
    .getByRole("button", { name: messages.MFA.regenerate, exact: true })
    .click();
  await expect(settings.locator("#mfa-confirm-password")).toHaveValue("");
  await settings
    .getByRole("button", { name: messages.Common.cancel, exact: true })
    .click();

  const invitation = await request(page.request, "/admin/invitations", {
    email: `totp-${info.project.name}@example.test`,
  });
  const memberContext = await browser.newContext({
    baseURL: process.env.APP_URL,
    locale: "en-US",
    viewport: page.viewportSize(),
    colorScheme: mobile ? "dark" : "light",
  });
  try {
    const member = await memberContext.newPage();
    await request(member.request, "/auth/accept-invitation", {
      token: invitation.token,
      name: "TOTP Member",
      password,
    });
    await member.goto("/settings");
    await expect(
      member.getByRole("navigation", { name: english.Common.sections }),
    ).toBeVisible();
    if (mobile) {
      await member.locator(".language-switcher select").selectOption("pt-BR");
      await expect(member.locator("html")).toHaveAttribute("lang", "pt-BR");
    }
    await page
      .getByRole("button", { name: messages.Common.account, exact: true })
      .click();
    settings = page.locator(".mfa-settings");
    const policy = settings.locator(".mfa-policy");
    await policy
      .getByRole("radio", { name: messages.MFA.optionalStatus, exact: true })
      .focus();
    await page.keyboard.press("ArrowDown");
    await expect(
      policy.getByRole("radio", {
        name: messages.MFA.requiredStatus,
        exact: true,
      }),
    ).toBeChecked();
    await expect(
      policy.getByLabel(messages.Account.currentPassword, { exact: true }),
    ).toHaveCount(0);
    expect(
      (await (await page.request.get("/api/v1/auth/mfa")).json()).required,
    ).toBe(false);
    await policy
      .getByRole("button", { name: messages.MFA.reviewPolicy, exact: true })
      .click();
    await expect(
      policy.getByRole("heading", {
        name: messages.MFA.requireConfirmTitle,
        exact: true,
      }),
    ).toBeFocused();
    await capture(page, "policy-confirm", info.project.name);
    await policy
      .getByRole("button", { name: messages.Common.cancel, exact: true })
      .click();
    await expect(
      policy.getByRole("button", {
        name: messages.MFA.reviewPolicy,
        exact: true,
      }),
    ).toBeFocused();
    await policy
      .getByRole("button", { name: messages.Common.cancel, exact: true })
      .click();
    await expect(
      policy.getByRole("radio", {
        name: messages.MFA.optionalStatus,
        exact: true,
      }),
    ).toBeChecked();
    await expect(
      policy.getByRole("button", {
        name: messages.MFA.reviewPolicy,
        exact: true,
      }),
    ).toHaveCount(0);
    await policy
      .getByRole("radio", { name: messages.MFA.requiredStatus, exact: true })
      .check();
    await policy
      .getByRole("button", { name: messages.MFA.reviewPolicy, exact: true })
      .click();
    await policy
      .getByRole("button", { name: messages.MFA.savePolicy, exact: true })
      .click();
    await requiredFeedback(page, messages.Errors.mfa_password_required);
    await policy
      .getByLabel(messages.Account.currentPassword, { exact: true })
      .fill(password);
    await policy
      .getByRole("button", { name: messages.MFA.savePolicy, exact: true })
      .click();
    await requiredFeedback(page, messages.Errors.mfa_code_required);
    await policy
      .getByLabel(messages.MFA.codeOrRecovery, { exact: true })
      .fill(codes[0]);
    await policy
      .getByRole("button", { name: messages.MFA.savePolicy, exact: true })
      .click();
    await expect(settings.getByRole("status")).toContainText(
      messages.MFA.savedSettings,
    );
    await capture(page, "policy", info.project.name);
    expect((await member.request.get("/api/v1/auth/me")).status()).toBe(403);
    expect((await member.request.get("/api/v1/inboxes")).status()).toBe(403);
    await member.reload();
    await expect(
      member.getByRole("heading", { name: messages.MFA.requiredTitle }),
    ).toBeVisible();
    await capture(member, "required", info.project.name);
    await member
      .getByLabel(messages.Account.currentPassword, { exact: true })
      .fill(password);
    await member
      .getByRole("button", { name: messages.MFA.start, exact: true })
      .click();
    const memberSecret = await member
      .getByLabel(messages.MFA.setupKey)
      .inputValue();
    await member
      .getByLabel(messages.MFA.code, { exact: true })
      .fill(code(memberSecret));
    await member
      .getByRole("button", { name: messages.MFA.confirm, exact: true })
      .click();
    await member
      .getByRole("button", { name: messages.MFA.saved, exact: true })
      .click();
    await member.getByRole("link", { name: messages.Common.settings, exact: true }).click();
    await expect(
      member.getByRole("navigation", { name: messages.Common.sections }),
    ).toBeVisible();

    await page
      .getByRole("button", { name: messages.Common.signOut, exact: true })
      .click();
    await page.getByLabel(messages.Common.email, { exact: true }).fill(email);
    await page
      .getByLabel(messages.Common.password, { exact: true })
      .fill(password);
    await page
      .getByRole("button", { name: messages.Auth.signIn, exact: true })
      .click();
    await expect(
      page.getByRole("heading", { name: messages.MFA.verifyTitle }),
    ).toBeVisible();
    expect((await page.request.get("/api/v1/auth/me")).status()).toBe(403);
    expect((await page.request.get("/api/v1/admin/users")).status()).toBe(403);
    await page
      .getByRole("button", { name: messages.MFA.verify, exact: true })
      .click();
    await requiredFeedback(page, messages.Errors.mfa_code_required);
    await capture(page, "validation", info.project.name);
    await page.getByLabel(messages.MFA.codeOrRecovery).fill("1234567");
    await page
      .getByRole("button", { name: messages.MFA.verify, exact: true })
      .click();
    await expect(page.getByRole("main").getByRole("alert")).toContainText(
      messages.Errors.invalid_mfa,
    );
    await capture(page, "challenge", info.project.name);
    await page.getByLabel(messages.MFA.codeOrRecovery).fill(codes[1]);
    await page
      .getByRole("button", { name: messages.MFA.verify, exact: true })
      .click();
    await page.getByRole("link", { name: messages.Common.settings, exact: true }).click();
    await expect(
      page.getByRole("navigation", { name: messages.Common.sections }),
    ).toBeVisible();
    await page
      .getByRole("button", { name: messages.Common.account, exact: true })
      .click();
    settings = page.locator(".mfa-settings");
    const optional = settings.locator(".mfa-policy");
    await optional
      .getByRole("radio", { name: messages.MFA.optionalStatus, exact: true })
      .check();
    await optional
      .getByRole("button", { name: messages.MFA.reviewPolicy, exact: true })
      .click();
    await optional
      .getByLabel(messages.Account.currentPassword, { exact: true })
      .fill(password);
    await optional
      .getByLabel(messages.MFA.codeOrRecovery, { exact: true })
      .fill(codes[2]);
    await optional
      .getByRole("button", { name: messages.MFA.savePolicy, exact: true })
      .click();
    await expect(settings.getByRole("status")).toBeVisible();
    await settings
      .getByRole("button", { name: messages.MFA.disable, exact: true })
      .click();
    await expect(
      settings.getByRole("heading", {
        name: messages.MFA.disableConfirmTitle,
        exact: true,
      }),
    ).toBeFocused();
    await capture(page, "disable", info.project.name);
    await settings
      .getByLabel(messages.Account.currentPassword, { exact: true })
      .first()
      .fill(password);
    await settings
      .getByLabel(messages.MFA.codeOrRecovery, { exact: true })
      .first()
      .fill(codes[3]);
    await settings
      .getByRole("button", { name: messages.MFA.disable, exact: true })
      .click();
    await expect(
      settings.getByText(messages.MFA.inactiveStatus, { exact: true }),
    ).toBeVisible();
    await expect(
      settings.getByRole("button", { name: messages.MFA.start, exact: true }),
    ).toBeVisible();
  } finally {
    await memberContext.close();
  }
});
