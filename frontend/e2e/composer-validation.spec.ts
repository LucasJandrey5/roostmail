import { test, expect, type Page } from "@playwright/test";
import { writeFile } from "node:fs/promises";
import { gzipSync, brotliCompressSync } from "node:zlib";

test("editor JavaScript loads on interaction in the production app", async ({
  page,
}, info) => {
  const scripts = new Map<string, Promise<Buffer>>();
  page.on("response", (response) => {
    if (new URL(response.url()).pathname.match(/\/_next\/static\/.*\.js$/)) {
      scripts.set(response.url(), response.body());
    }
  });
  await page.goto("/validation/composer");
  await expect(
    page.getByRole("button", { name: "Open editor", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("textbox", { name: "Message body", exact: true }),
  ).toHaveCount(0);
  const initial = new Set(scripts.keys());
  await page.getByRole("button", { name: "Open editor", exact: true }).click();
  const body = page.getByRole("textbox", { name: "Message body", exact: true });
  await expect(body).toBeVisible();
  const lazy = await Promise.all(
    [...scripts]
      .filter(([url]) => !initial.has(url))
      .map(async ([url, data]) => {
        const bytes = await data;
        return {
          path: new URL(url).pathname,
          bytes: bytes.length,
          gzip_bytes: gzipSync(bytes).length,
          brotli_bytes: brotliCompressSync(bytes).length,
        };
      }),
  );
  expect(lazy.length).toBeGreaterThan(0);
  await writeFile(
    info.outputPath("lazy-editor-bundle.json"),
    JSON.stringify(lazy, null, 2),
  );
  await body.fill(
    "Synthetic composition validation. No message is sent from this page.",
  );
  await page.screenshot({
    path: info.outputPath("editor-light-en.png"),
    fullPage: true,
  });
});

async function open(page: Page) {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("console", (message) => {
    if (message.type() === "error") errors.push(message.text());
  });
  const api: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname.startsWith("/api/"))
      api.push(request.url());
  });
  await page.goto("/validation/composer");
  await page.getByRole("button", { name: "Open editor", exact: true }).click();
  const body = page.getByRole("textbox", { name: "Message body", exact: true });
  await expect(body).toBeVisible();
  return { body, errors, api };
}

test("six formats serialize, restore and undo without API requests or hydration errors", async ({
  page,
}) => {
  const { body, errors, api } = await open(page);
  await body.fill("Synthetic message");
  await body.press("ControlOrMeta+a");
  for (const name of ["Bold", "Italic", "Underline"])
    await page.getByRole("button", { name, exact: true }).click();
  await page.getByRole("button", { name: "Edit link", exact: true }).click();
  await page
    .getByRole("textbox", { name: "Link address", exact: true })
    .fill("https://example.com/validation");
  await page.getByRole("button", { name: "Apply", exact: true }).click();
  await expect(
    body.locator("a strong em u, a u em strong, strong em u a"),
  ).toHaveCount(1);
  await page
    .getByRole("button", { name: "Bulleted list", exact: true })
    .click();
  await expect(body.locator("ul li")).toHaveCount(1);
  await page
    .getByRole("button", { name: "Numbered list", exact: true })
    .click();
  await expect(body.locator("ol li")).toHaveCount(1);
  await page.getByText("Inspect generated content", { exact: true }).click();
  const html = await page
    .getByRole("textbox", { name: "HTML output", exact: true })
    .inputValue();
  for (const tag of ["<strong>", "<em>", "<u>", "<ol>", "<a "])
    expect(html).toContain(tag);
  await page.getByRole("button", { name: "Keep a document snapshot" }).click();
  await body.fill("Temporary replacement");
  await page.getByRole("button", { name: "Restore snapshot" }).click();
  await expect(body).toHaveText("Synthetic message");
  await expect(
    page.getByRole("textbox", { name: "HTML output", exact: true }),
  ).toHaveValue(html);
  await body.click();
  await body.press("End");
  await body.pressSequentially(" revised");
  await page.getByRole("button", { name: "Undo", exact: true }).click();
  await expect(body).toHaveText("Synthetic message");
  await page.getByRole("button", { name: "Redo", exact: true }).click();
  await expect(body).toContainText("revised");
  expect(errors).toEqual([]);
  expect(api).toEqual([]);
});

test("toolbar and link dialog support keyboard, validation and focus restoration", async ({
  page,
}) => {
  const { body } = await open(page);
  await body.fill("Selected text");
  await body.press("ControlOrMeta+a");
  await body.press("Alt+F10");
  await expect(
    page.getByRole("button", { name: "Bold", exact: true }),
  ).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect(
    page.getByRole("button", { name: "Italic", exact: true }),
  ).toBeFocused();
  await page.keyboard.press("Home");
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("button", { name: "Bold", exact: true }),
  ).toHaveAttribute("aria-pressed", "true");
  await page.keyboard.press("Escape");
  await expect(body).toBeFocused();
  await page.getByRole("button", { name: "Edit link", exact: true }).click();
  const url = page.getByRole("textbox", { name: "Link address", exact: true });
  await expect(url).toBeFocused();
  await url.fill("javascript:alert(1)");
  await page.getByRole("button", { name: "Apply", exact: true }).click();
  await expect(url).toHaveAttribute("aria-invalid", "true");
  await expect(body.locator("a")).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(
    page.getByRole("button", { name: "Edit link", exact: true }),
  ).toBeFocused();
});

test("restricted paste, Portuguese dark mobile layout and reload boundary", async ({
  page,
  context,
}, info) => {
  await context.addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      url:
        (test.info().project.use.baseURL as string) ||
        process.env.APP_URL ||
        "http://localhost:3136",
    },
  ]);
  await page.addInitScript(() =>
    localStorage.setItem("roostmail-theme", "dark"),
  );
  await page.goto("/validation/composer");
  await page.getByRole("button", { name: "Abrir editor", exact: true }).click();
  const body = page.getByRole("textbox", {
    name: "Corpo da mensagem",
    exact: true,
  });
  await body.click();
  await body.evaluate((element) => {
    const data = new DataTransfer();
    data.setData(
      "text/html",
      '<h1>Heading</h1><p><strong>Bold</strong><img src="https://example.test/image.png"><span style="color:red"> plain</span></p><table><tr><td>Cell</td></tr></table>',
    );
    data.setData("text/plain", "Heading Bold plain Cell");
    element.dispatchEvent(
      new ClipboardEvent("paste", {
        clipboardData: data,
        bubbles: true,
        cancelable: true,
      }),
    );
  });
  await expect(body).toContainText("Bold");
  await expect(body.locator("img, table, h1, [style]")).toHaveCount(0);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await expect(body).toHaveCSS("font-size", "16px");
  const buttons = page.getByRole("toolbar").getByRole("button");
  if (info.project.name === "mobile") {
    for (const button of await buttons.all()) {
      const box = await button.boundingBox();
      expect(box!.height).toBeGreaterThanOrEqual(44);
    }
  }
  await page.screenshot({
    path: test.info().outputPath("editor-dark-pt.png"),
    fullPage: true,
  });
  await page.reload();
  await expect(
    page.getByRole("button", { name: "Abrir editor", exact: true }),
  ).toBeVisible();
});
