import {
  expect,
  test,
  type APIRequestContext,
  type Page,
} from "@playwright/test";
import { mkdir } from "node:fs/promises";

test.skip(
  process.env.I18N_E2E !== "1",
  "Use make test-i18n for a disposable installation.",
);
test.setTimeout(120_000);
const admin = "i18n-admin@example.test";
const password = "An international testing passphrase 482!";

async function mutate(
  request: APIRequestContext,
  path: string,
  data: unknown = {},
) {
  const response = await request.get("/api/v1/auth/context");
  const auth = await response.json();
  return request.post(`/api/v1${path}`, {
    data,
    headers: { Origin: process.env.APP_URL!, "X-CSRF-Token": auth.csrf_token },
  });
}
async function capture(page: Page, name: string, project: string) {
  if (!process.env.I18N_CAPTURE_DIR) return;
  await mkdir(process.env.I18N_CAPTURE_DIR, { recursive: true });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: `${process.env.I18N_CAPTURE_DIR}/${name}-${project}.png`,
    fullPage: true,
    animations: "disabled",
  });
}

test("Portuguese accounts, invitations, inbox access, audit, errors and logout use real Go sessions", async ({
  page,
  browser,
  context,
  baseURL,
}, info) => {
  await page.setViewportSize(
    info.project.name === "mobile"
      ? { width: 390, height: 844 }
      : { width: 1440, height: 1000 },
  );
  await page.emulateMedia({
    colorScheme: info.project.name === "mobile" ? "dark" : "light",
  });
  const initial = await (await page.request.get("/api/v1/auth/context")).json();
  if (!initial.initialized) {
    const setup = await mutate(page.request, "/setup/administrator", {
      name: "I18n administrator",
      email: admin,
      password,
    });
    expect([201, 409]).toContain(setup.status());
  }
  await mutate(page.request, "/auth/logout");
  await context.addCookies([
    { name: "roostmail-locale", value: "pt-BR", url: baseURL! },
  ]);
  await page.goto("/login");
  await page.getByLabel("Email", { exact: true }).fill(admin);
  await page.getByLabel("Senha", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Entrar", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Suas caixas de entrada." }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Equipe", exact: true }).click();
  const memberName = `Membro ${info.project.name}`;
  const email = `i18n-${info.project.name}-${Date.now()}@example.test`;
  await page.getByLabel("Email", { exact: true }).fill(email);
  await page
    .getByRole("button", { name: "Criar convite", exact: true })
    .click();
  const invitation = page.getByLabel("Link de convite", { exact: true });
  await expect(invitation).toBeVisible();
  const memberContext = await browser.newContext({ baseURL });
  try {
    const member = await memberContext.newPage();
    await member.goto(await invitation.inputValue());
    await expect(member.getByLabel("Name", { exact: true })).toBeVisible();
    await member.getByLabel("Name", { exact: true }).fill(memberName);
    await member.getByLabel("Password", { exact: true }).fill(password);
    await member.locator(".language-switcher select").selectOption("pt-BR");
    await expect(member.getByLabel("Nome", { exact: true })).toHaveValue(
      memberName,
    );
    await member
      .getByRole("button", { name: "Criar sua conta", exact: true })
      .click();
    await expect(
      member.getByRole("heading", { name: "Minhas caixas de entrada." }),
    ).toBeVisible();

    await page
      .getByRole("button", { name: "Caixas de entrada", exact: true })
      .click();
    await page
      .getByRole("button", { name: "Criar caixa de entrada", exact: true })
      .click();
    const inboxName = `Suporte ${info.project.name}`;
    await page
      .getByLabel("Nome da caixa de entrada", { exact: true })
      .fill(inboxName);
    await page
      .getByLabel("Endereço de email", { exact: true })
      .fill("invalid-address");
    await page
      .getByRole("button", { name: "Criar caixa de entrada", exact: true })
      .click();
    await expect(page.locator("#address-error")).toContainText(
      "Use um endereço com caracteres ASCII.",
    );
    await expect(
      page.getByLabel("Nome da caixa de entrada", { exact: true }),
    ).toHaveValue(inboxName);
    await page
      .getByLabel("Endereço de email", { exact: true })
      .fill(`support-${email}`);
    await page
      .getByRole("button", { name: "Criar caixa de entrada", exact: true })
      .click();
    await expect(
      page.getByRole("heading", { name: inboxName, exact: true }),
    ).toBeVisible();
    await page.getByRole("button", { name: "Acesso", exact: true }).click();
    await page
      .getByLabel("Membro da equipe", { exact: true })
      .selectOption({ label: `${memberName} (${email})` });
    await page
      .getByRole("button", { name: "Conceder acesso", exact: true })
      .click();
    await expect(page.getByRole("status")).toHaveText(
      "Acesso à caixa de entrada salvo.",
    );
    await expect(
      page.getByRole("list", { name: "1 membro com acesso", exact: true }),
    ).toBeVisible();
    const inboxUrl = page.url();
    await page.locator(".language-switcher select").selectOption("en");
    await expect(
      page.getByRole("heading", { name: "Who has access", exact: true }),
    ).toBeVisible();
    expect(page.url()).toBe(inboxUrl);
    await expect(page.getByRole("status")).toHaveText("Inbox access saved.");
    await page.locator(".language-switcher select").selectOption("pt-BR");
    await expect(
      page.getByRole("heading", { name: "Quem tem acesso", exact: true }),
    ).toBeVisible();
    await capture(page, "access-pt-BR", info.project.name);
    await member.reload();
    await member.getByRole("button", { name: new RegExp(inboxName) }).click();
    await expect(
      member.getByText("Seu acesso: somente leitura", { exact: true }),
    ).toBeVisible();

    await page
      .getByRole("button", { name: "Histórico de acesso", exact: true })
      .click();
    await expect(
      page.getByText("sucesso", { exact: true }).first(),
    ).toBeVisible();
    await expect(
      page.getByText("senha verificada", { exact: true }).first(),
    ).toBeVisible();
    await capture(page, "audit-pt-BR", info.project.name);
    await page.getByRole("button", { name: "Sua conta", exact: true }).click();
    await page
      .getByLabel("Senha atual", { exact: true })
      .fill("incorrect password");
    await page
      .getByLabel("Nova senha", { exact: true })
      .fill("Another valid password draft 15!");
    await page
      .getByRole("button", { name: "Atualizar senha", exact: true })
      .click();
    await expect(page.locator("#current_password-error")).toHaveText(
      "Confira sua senha atual.",
    );
    await expect(page.getByRole("main").getByRole("alert")).toContainText(
      "A senha atual está incorreta.",
    );
    await capture(page, "account-error-pt-BR", info.project.name);
    await page
      .getByRole("button", { name: "Sair", exact: true })
      .filter({ visible: true })
      .click();
    await expect(
      page.getByRole("heading", { name: "Boas-vindas de volta." }),
    ).toBeVisible();
    await expect(page.locator(".language-switcher select")).toHaveValue(
      "pt-BR",
    );
  } finally {
    await memberContext.close();
  }
});
