import { test, expect, type Page } from "@playwright/test";
import { a, fixture, openMailNavigation } from "./mail-fixture";
import { DraftServer } from "./draft-fixture";

async function compose(page: Page) {
  await fixture(page, { send: true });
  const server = new DraftServer();
  await server.attach(page);
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Compose", exact: true }).click();
  await page.getByLabel("To", { exact: true }).fill("recipient@example.test");
  await page.getByLabel("Subject", { exact: true }).fill("Proposal for review");
  await page
    .getByLabel("Message", { exact: true })
    .fill("Please review the attached proposal.");
  return server;
}

test("sending preserves context through queue, dispatch and acceptance with one submission", async ({
  page,
}, info) => {
  const server = await compose(page);
  server.delaySend = 1200;
  server.outcome = "queued";
  await page.getByRole("button", { name: "Send", exact: true }).click();
  const status = page.getByRole("region", {
    name: "Message submission",
    exact: true,
  });
  await expect(status).toHaveAttribute("aria-busy", "true");
  await expect(
    status.getByRole("heading", { name: "Sending message…" }),
  ).toBeVisible();
  await expect(status).toContainText("recipient@example.test");
  await expect(status).toBeFocused();
  await expect(
    page.getByRole("button", { name: "Sending message…", exact: true }),
  ).toBeDisabled();
  await page.screenshot({ path: info.outputPath("sending.png") });
  await expect(
    status.getByRole("heading", { name: "Message queued" }),
  ).toBeVisible();
  const row = [...server.rows.values()][0];
  row.outgoing!.state = "dispatching";
  await expect(status).toContainText("Submitting to Hostinger…");
  row.outgoing!.state = "accepted";
  await expect(
    status.getByRole("heading", { name: "Message accepted" }),
  ).toBeVisible();
  await expect(status).toHaveAttribute("aria-busy", "false");
  await expect(status).toContainText("Recipient delivery is not confirmed.");
  await expect(page.getByLabel("Message", { exact: true })).toHaveCount(0);
  await page.screenshot({ path: info.outputPath("accepted.png") });
  await page.getByRole("button", { name: "Close", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Compose email" })).toHaveCount(
    0,
  );
  expect(server.remoteIntents).toBe(1);
  expect(server.sendAttempts).toHaveLength(1);
});

for (const outcome of ["uncertain", "rejected"] as const) {
  test(`${outcome} outcome retains recovery instructions without resending`, async ({
    page,
  }) => {
    const server = await compose(page);
    server.outcome = outcome;
    await page.getByRole("button", { name: "Send", exact: true }).click();
    const status = page.getByRole("region", { name: "Message submission" });
    await expect(status.getByRole("heading")).toHaveText(
      outcome === "uncertain" ? "Check the send outcome" : "Message not sent",
    );
    await expect(status).toHaveAttribute("aria-busy", "false");
    await expect(status).toContainText(
      outcome === "uncertain"
        ? "will not resend it automatically"
        : "Check the connection, recipients and your send permission",
    );
    await expect(
      page.getByRole("button", { name: "Send", exact: true }),
    ).toHaveCount(0);
    if (outcome === "rejected")
      await expect(
        page.getByRole("button", { name: "Save as a new draft", exact: true }),
      ).toBeEnabled();
    expect(server.remoteIntents).toBe(1);
  });
}

test("long attachment cards and accepted summary fit Portuguese dark narrow screens", async ({
  page,
}, info) => {
  await page.setViewportSize({ width: 320, height: 740 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.context().addCookies(
    [
      {
        name: "roostmail-locale",
        value: "pt-BR",
        url: "http://localhost:3100",
      },
    ].map((cookie) => ({
      ...cookie,
      url: process.env.APP_URL ?? cookie.url,
    })),
  );
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-theme", "dark"),
  );
  await fixture(page, { send: true });
  const server = new DraftServer();
  server.delayUpload = 1000;
  await server.attach(page);
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  await page.getByRole("button", { name: "Escrever", exact: true }).click();
  await page
    .getByLabel("Para", { exact: true })
    .fill("recipient-with-a-long-address@example.test");
  await page
    .getByLabel("Assunto", { exact: true })
    .fill("Proposta para revisão");
  await page
    .getByLabel("Mensagem", { exact: true })
    .fill("Confira a proposta em anexo.");
  const name =
    "Proposta Readequada – Pregão Processo administrativo 774 – Edital 61-2025 – FORN #01 – 07-12-2026 09h25.pdf";
  const files = page.getByRole("region", { name: "Anexos da mensagem" });
  await files.getByLabel("Anexar arquivos", { exact: true }).setInputFiles({
    name,
    mimeType: "application/pdf",
    buffer: Buffer.alloc(114 * 1024),
  });
  await expect(files.getByRole("progressbar")).toBeVisible();
  const link = files.getByRole("link", { name, exact: true });
  await expect(link).toBeVisible();
  await expect(link.locator("..")).toContainText("PDF · 114 KiB");
  await expect(page.getByText("Rascunho salvo", { exact: true })).toBeVisible();
  const card = await link.locator("../..").boundingBox();
  const footer = await page
    .getByRole("dialog", { name: "Compor email", exact: true })
    .locator("footer")
    .boundingBox();
  expect(card!.y + card!.height).toBeLessThanOrEqual(footer!.y);
  await page.screenshot({ path: info.outputPath("cards-pt-dark.png") });
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const status = page.getByRole("region", { name: "Envio da mensagem" });
  await expect(
    status.getByRole("heading", { name: "Envio aceito" }),
  ).toBeVisible();
  await expect(status).toContainText("1 anexo");
  await page.screenshot({ path: info.outputPath("accepted-pt-dark.png") });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  const bounds = await status.boundingBox();
  expect(bounds!.x).toBeGreaterThanOrEqual(0);
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(320);
});
