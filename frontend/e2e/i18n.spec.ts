import { test, expect, type Page } from "@playwright/test";
import { createTranslator } from "next-intl";
import { mkdir } from "node:fs/promises";
import { mergeMessages, messagesFor } from "../src/i18n/messages";

// A Portuguese browser must still receive English until a choice is saved.
test.use({ locale: "pt-BR", timezoneId: "America/New_York" });

async function accountContext(page: Page, initialized = false) {
  await page.route("**/api/v1/auth/context", (route) =>
    route.fulfill({
      json: {
        initialized,
        user: null,
        csrf_token: "browser-fixture",
        mfa: null,
      },
    }),
  );
}
async function language(page: Page, locale: "en" | "pt-BR") {
  const select = page.locator(".language-switcher select");
  await select.selectOption(locale);
  await expect(page.locator("html")).toHaveAttribute("lang", locale);
  await expect(select).toBeEnabled();
}
async function capture(page: Page, name: string, project: string) {
  const directory = process.env.I18N_CAPTURE_DIR;
  if (!directory) return;
  await mkdir(directory, { recursive: true });
  await page.screenshot({
    path: `${directory}/${name}-${project}.png`,
    fullPage: true,
    animations: "disabled",
  });
}

test("catalog fallback merges nested keys and formats Portuguese plurals and numbers", () => {
  expect(
    mergeMessages(
      { A: { first: "English", second: "Fallback" } },
      { A: { first: "Português", second: "" } },
    ),
  ).toEqual({ A: { first: "Português", second: "Fallback" } });
  const pt = createTranslator({
    locale: "pt-BR",
    messages: messagesFor("pt-BR"),
  });
  const en = createTranslator({ locale: "en", messages: messagesFor("en") });
  expect(pt("Inboxes.assignmentCount", { count: 0 })).toBe(
    "Nenhum membro com acesso",
  );
  expect(pt("Inboxes.assignmentCount", { count: 1 })).toBe(
    "1 membro com acesso",
  );
  expect(pt("Inboxes.assignmentCount", { count: 2 })).toBe(
    "2 membros com acesso",
  );
  expect(pt("Inboxes.memberLimit", { count: 1500 })).toContain("1.500");
  expect(en("Inboxes.memberLimit", { count: 1500 })).toContain("1,500");
});

test("English default, explicit language, metadata, cookie and navigation persist", async ({
  page,
  context,
}) => {
  const response = await page.goto("/status");
  expect(await response!.text()).toContain('lang="en"');
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await expect(
    page.getByRole("heading", { name: "Set up your workspace." }),
  ).toBeVisible();
  await page.locator(".language-switcher select").focus();
  await language(page, "pt-BR");
  await expect(page.locator(".language-switcher select")).toBeFocused();
  await expect(
    page.getByRole("heading", { name: "Configure seu espaço de trabalho." }),
  ).toBeVisible();
  await expect(page.locator('meta[name="description"]')).toHaveAttribute(
    "content",
    /Um espaço de email/,
  );
  const cookie = (await context.cookies()).find(
    (cookie) => cookie.name === "roostmail-locale",
  )!;
  expect(cookie.value).toBe("pt-BR");
  expect(cookie.path).toBe("/");
  expect(cookie.sameSite).toBe("Lax");
  expect(cookie.expires).toBeGreaterThan(Date.now() / 1000 + 3600 * 24 * 360);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "pt-BR");
  await page.goto("/login");
  await expect(page.locator(".language-switcher select")).toHaveValue("pt-BR");
  await language(page, "en");
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
});

test("field values, focus and existing server validation survive a language change", async ({
  page,
}) => {
  await accountContext(page);
  await page.route("**/api/v1/setup/administrator", (route) =>
    route.fulfill({
      status: 400,
      json: {
        code: "validation_failed",
        message: "Untranslated server diagnostics must not appear",
        fields: {
          name: "Legacy English",
          email: "Legacy English",
          password: "Legacy English",
        },
        field_errors: {
          name: { code: "invalid_length", params: { min: 1, max: 100 } },
          email: { code: "email" },
          password: { code: "password_policy", params: { min: 15, max: 128 } },
        },
      },
    }),
  );
  await page.goto("/");
  await page.getByLabel("Name", { exact: true }).fill("Draft name");
  await page.getByLabel("Email", { exact: true }).fill("invalid-email");
  await page.getByLabel("Password", { exact: true }).fill("short");
  await page
    .getByRole("button", { name: "Create administrator account", exact: true })
    .click();
  await expect(page.locator("#email-error")).toHaveText(
    "Enter a valid email address.",
  );
  await page.locator(".language-switcher select").focus();
  await language(page, "pt-BR");
  await expect(page.getByLabel("Nome", { exact: true })).toHaveValue(
    "Draft name",
  );
  await expect(page.getByLabel("Email", { exact: true })).toHaveValue(
    "invalid-email",
  );
  await expect(page.getByLabel("Senha", { exact: true })).toHaveValue("short");
  await expect(page.locator("#name-error")).toHaveText(
    "Informe um nome com 1 a 100 caracteres.",
  );
  await expect(page.locator("#email-error")).toHaveText(
    "Informe um endereço de email válido.",
  );
  await expect(page.getByRole("main").getByRole("alert")).toContainText(
    "Confira os campos destacados.",
  );
  await expect(page.locator(".language-switcher select")).toBeFocused();
  await expect(page.locator("body")).not.toContainText(
    "Untranslated server diagnostics",
  );
});

test("unknown codes and unsafe parameters receive localized fallbacks", async ({
  page,
}) => {
  await accountContext(page);
  await page.route("**/api/v1/setup/administrator", (route) =>
    route.fulfill({
      status: 400,
      json: {
        code: "constructor",
        message: "Private server exception",
        fields: {},
        field_errors: {
          name: {
            code: "invalid_length",
            params: { min: "private", max: 100 },
          },
          email: { code: "constructor" },
        },
      },
    }),
  );
  await page.goto("/");
  await language(page, "pt-BR");
  await page
    .getByRole("button", { name: "Criar conta de administrador", exact: true })
    .click();
  await expect(page.getByRole("main").getByRole("alert")).toContainText(
    "Não foi possível concluir a solicitação.",
  );
  await expect(page.locator("#name-error")).toHaveText(
    "Confira este campo e tente novamente.",
  );
  await expect(page.locator("#email-error")).toHaveText(
    "Confira este campo e tente novamente.",
  );
  await expect(page.locator("body")).not.toContainText(
    "Private server exception",
  );
});

for (const mode of ["invite", "reset-password"] as const) {
  test(`${mode} keeps its scrubbed token and unsaved password when switching`, async ({
    page,
  }) => {
    await accountContext(page, true);
    const token = `synthetic-${mode}-token`;
    await page.route("**/api/v1/auth/invitation", (route) =>
      route.fulfill({ json: { email: "member@example.test" } }),
    );
    const endpoint = mode === "invite" ? "accept-invitation" : "reset-password";
    let submitted: { token: string; password: string } | undefined;
    await page.route(`**/api/v1/auth/${endpoint}`, async (route) => {
      submitted = route.request().postDataJSON();
      await route.fulfill({
        status: 400,
        json: {
          code: "validation_failed",
          message: "Check the form",
          fields: {},
          field_errors: {
            password: {
              code: "password_policy",
              params: { min: 15, max: 128 },
            },
          },
        },
      });
    });
    await page.goto(`/${mode}?from=mail#token=${token}`);
    await expect(page.getByLabel("Password", { exact: true })).toBeVisible();
    expect(page.url()).not.toContain("#");
    expect(page.url()).toContain("?from=mail");
    await page
      .getByLabel("Password", { exact: true })
      .fill("A retained password draft 15!");
    if (mode === "invite")
      await page.getByLabel("Name", { exact: true }).fill("Member draft");
    await language(page, "pt-BR");
    await expect(page.getByLabel("Senha", { exact: true })).toHaveValue(
      "A retained password draft 15!",
    );
    await page
      .getByRole("button", {
        name: mode === "invite" ? "Criar sua conta" : "Redefinir senha",
        exact: true,
      })
      .click();
    await expect(page.locator("#password-error")).toContainText(
      "Use de 15 a 128 caracteres",
    );
    expect(submitted?.token).toBe(token);
    expect(submitted?.password).toBe("A retained password draft 15!");
  });
}

test("language save failure reports recovery without discarding form input", async ({
  page,
}) => {
  await accountContext(page);
  await page.goto("/");
  await page.getByLabel("Name", { exact: true }).fill("Keep this draft");
  await page.route("**/*", (route) =>
    route.request().headers()["next-action"] ? route.abort() : route.continue(),
  );
  await page.locator(".language-switcher select").selectOption("pt-BR");
  await expect(
    page.locator(".language-switcher").getByRole("alert"),
  ).toContainText("The language could not be saved.");
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue(
    "Keep this draft",
  );
});

test("a rejected preference cookie is reported and server language is restored", async ({
  page,
  context,
}) => {
  await accountContext(page);
  await page.goto("/");
  await page
    .getByLabel("Name", { exact: true })
    .fill("Retain cookie-blocked draft");
  await page.route("**/*", async (route) => {
    const request = route.request();
    if (!request.headers()["next-action"]) return route.fallback();
    // Node fetch has no browser cookie jar. Stripping Set-Cookie emulates a
    // browser declining persistence while receiving the updated Action tree.
    const response = await fetch(request.url(), {
      method: request.method(),
      headers: request.headers(),
      body: request.postData(),
    });
    const headers = Object.fromEntries(response.headers.entries());
    delete headers["set-cookie"];
    delete headers["content-encoding"];
    delete headers["content-length"];
    delete headers["transfer-encoding"];
    await route.fulfill({
      status: response.status,
      headers,
      body: Buffer.from(await response.arrayBuffer()),
    });
  });
  await page.locator(".language-switcher select").selectOption("pt-BR");
  await expect(
    page.locator(".language-switcher").getByRole("alert"),
  ).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await expect(page.getByLabel("Name", { exact: true })).toHaveValue(
    "Retain cookie-blocked draft",
  );
  expect(
    (await context.cookies()).some(
      (cookie) => cookie.name === "roostmail-locale",
    ),
  ).toBe(false);
});

test("invalid preferences fall back to English and browser locales stay isolated", async ({
  page,
  context,
  browser,
  baseURL,
}) => {
  await context.addCookies([
    { name: "roostmail-locale", value: "unsupported", url: baseURL! },
  ]);
  await page.goto("/missing-page");
  await expect(
    page.getByRole("heading", { name: "Page not found." }),
  ).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  const other = await browser.newContext({ baseURL });
  try {
    await other.addCookies([
      { name: "roostmail-locale", value: "pt-BR", url: baseURL! },
    ]);
    const otherPage = await other.newPage();
    const response = await otherPage.goto("/missing-page");
    expect(await response!.text()).toContain('lang="pt-BR"');
    await expect(
      otherPage.getByRole("heading", { name: "Página não encontrada." }),
    ).toBeVisible();
    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
  } finally {
    await other.close();
  }
});

test("both locales fit status and account screens in light and dark themes", async ({
  page,
  context,
  baseURL,
}, info) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await accountContext(page);
  await page.setViewportSize(
    info.project.name === "mobile"
      ? { width: 390, height: 844 }
      : { width: 1440, height: 1000 },
  );
  for (const locale of ["en", "pt-BR"] as const) {
    await context.addCookies([
      { name: "roostmail-locale", value: locale, url: baseURL! },
    ]);
    for (const theme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme: theme });
      for (const [route, name] of [
        ["/status", "status"],
        ["/", "setup"],
      ]) {
        await page.goto(route);
        await expect(page.locator("main h1")).toBeVisible();
        if (route === "/status")
          await expect(
            page.locator('[data-service="application"]'),
          ).toContainText(locale === "en" ? "Connected" : "Conectado");
        expect(
          await page.evaluate(
            () => document.documentElement.scrollWidth <= innerWidth,
          ),
        ).toBe(true);
        await capture(page, `${name}-${locale}-${theme}`, info.project.name);
      }
    }
  }
  expect(errors).toEqual([]);
});

test("audit dates follow the selected language while retaining the browser time zone", async ({
  page,
}) => {
  const timestamp = "2026-12-02T15:30:00Z";
  await page.route("**/api/v1/auth/context", (route) =>
    route.fulfill({
      json: {
        initialized: true,
        csrf_token: "fixture",
        mfa: {
          required: false,
          enrolled: false,
          state: "ready",
          recovery_codes_remaining: 0,
        },
        user: {
          id: "fixture-admin",
          name: "Administrator",
          email: "admin@example.test",
          role: "admin",
          active: true,
        },
      },
    }),
  );
  await page.route("**/api/v1/inboxes", (route) =>
    route.fulfill({ json: { items: [] } }),
  );
  await page.route("**/api/v1/admin/login-attempts", (route) =>
    route.fulfill({
      json: {
        attempts: [
          {
            id: 1,
            occurred_at: timestamp,
            attempted_email: "admin@example.test",
            outcome: "success",
            reason_code: "password_verified",
            ip_address: "127.0.0.1",
            user_agent: "Synthetic browser",
          },
        ],
      },
    }),
  );
  await page.goto("/");
  await page
    .getByRole("button", { name: "Login history", exact: true })
    .click();
  const expected = (locale: string) =>
    new Intl.DateTimeFormat(locale, {
      dateStyle: "medium",
      timeStyle: "short",
      timeZone: "America/New_York",
    }).format(new Date(timestamp));
  await expect(page.locator("time")).toHaveText(expected("en"));
  await language(page, "pt-BR");
  await expect(page.locator("time")).toHaveText(expected("pt-BR"));
  await expect(page.locator("time")).toHaveAttribute("datetime", timestamp);
  await expect(
    page.getByText("senha verificada", { exact: true }),
  ).toBeVisible();
  await page.setViewportSize({ width: 320, height: 800 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
});
