import { mockMessagePages } from "./mail-fixture";
import { test, expect, type Page, type Route } from "@playwright/test";
import {
  a,
  b,
  firstThread,
  fixture,
  message,
  threadSummary,
  capture,
  chooseAccount,
  openPreferences,
} from "./mail-fixture";

const m1 = "60000000-0000-4000-8000-000000000001";
const m2 = "60000000-0000-4000-8000-000000000002";
const m3 = "60000000-0000-4000-8000-000000000003";
const m4 = "60000000-0000-4000-8000-000000000004";
const url = `/?view=mail&inbox=${a}&thread=${firstThread}`;

async function reader(page: Page, member = false) {
  const shell = await fixture(page, { member });
  const state = {
    first: [message()],
    next: [] as ReturnType<typeof message>[],
    cursor: false,
    readVersion: 1,
    reads: [] as Record<string, unknown>[],
    gets: 0,
    requests: [] as URL[],
    continuationGets: 0,
    getError: "",
    readError: "",
    nextError: "",
    unread: 3,
    sender: null as string | null,
    holdGet: null as Promise<void> | null,
    afterRead: undefined as (() => void) | undefined,
  };
  await mockMessagePages(page, async (route) => {
    state.gets++;
    const requestURL = new URL(route.request().url());
    state.requests.push(requestURL);
    const inbox = requestURL.pathname.split("/")[4];
    const continuation = requestURL.searchParams.has("cursor");
    if (continuation) state.continuationGets++;
    if (state.holdGet && inbox === a) await state.holdGet;
    const problem = continuation ? state.nextError : state.getError;
    if (problem) return error(route, problem);
    return route.fulfill({
      json: {
        thread: {
          ...threadSummary(inbox),
          ...(state.sender ? { latest_sender: state.sender } : {}),
          unread_message_count: state.unread,
          has_unread: state.unread > 0,
        },
        items: [...state.first, ...(state.cursor ? state.next : [])].map(
          (item) => ({
            ...item,
            inbox_id: inbox,
            ...(inbox === b ? { text: "Billing private content" } : {}),
          }),
        ),
        read_version: String(state.readVersion),
        snapshot_token: "reader-snapshot",
        ...(!continuation && state.cursor
          ? { next_cursor: "next-message-page" }
          : {}),
      },
    });
  });
  await page.route("**/threads/*/read-state", async (route) => {
    const input = route.request().postDataJSON();
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    expect(input).not.toHaveProperty("snapshot_token");
    expect(input).not.toHaveProperty("user_id");
    expect(input.is_read).toBe(true);
    state.reads.push(input);
    if (state.readError) return error(route, state.readError);
    expect(input.expected_read_version).toBe(String(state.readVersion));
    state.readVersion++;
    state.unread -= input.message_ids.length;
    state.afterRead?.();
    return route.fulfill({
      json: {
        thread: {
          ...threadSummary(),
          ...(state.sender ? { latest_sender: state.sender } : {}),
          unread_message_count: state.unread,
          has_unread: state.unread > 0,
        },
        read_version: String(state.readVersion),
      },
    });
  });
  return { state, shell };
}
function error(route: Route, code: string) {
  return route.fulfill({
    status:
      code === "mail_not_found"
        ? 404
        : code === "forbidden"
          ? 403
          : code.includes("conflict") || code.includes("cursor")
            ? 409
            : 503,
    json: { code, message: "Private diagnostic must not appear" },
  });
}
const allRead = (state: { reads: Record<string, unknown>[] }) =>
  state.reads.flatMap((r) => r.message_ids as string[]);

for (const entry of ["list click", "deep link"] as const) {
  test(`Mail home marks displayed messages read after ${entry} without a legacy view parameter`, async ({
    page,
  }) => {
    const { state } = await reader(page);
    state.unread = 1;
    await page.goto(
      `/?inbox=${a}${entry === "deep link" ? `&thread=${firstThread}` : ""}`,
    );
    if (entry === "list click") {
      const row = page
        .locator("button[data-thread]")
        .filter({ hasText: /Delivery schedule for next week/ });
      await expect(row).toContainText("Unread");
      await row.click();
    }
    await expect(page.locator("[data-body]")).toBeVisible();
    expect(new URL(page.url()).searchParams.has("view")).toBe(false);
    await expect.poll(() => allRead(state)).toEqual([m1]);
    await page.getByRole("button", { name: "Back to conversations" }).click();
    const row = page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule for next week/ });
    await expect(row).toBeVisible();
    await expect(row).not.toContainText("Unread");
    expect(state.reads).toHaveLength(1);
  });
}

test("address names hide RFC delimiters and preserve literal quotes in list and reader", async ({
  page,
}, info) => {
  const { state } = await reader(page);
  let sender = "";
  await page.route("**/inboxes/*/threads?*", (route) =>
    route.fulfill({
      json: {
        items: [{ ...threadSummary(), latest_sender: sender }],
        list_revision: "1",
        history_state: "complete",
      },
    }),
  );
  for (const [wire, label] of [
    ['"DSX Unoesc – Extensão" <sender@example.test>', "DSX Unoesc – Extensão"],
    [
      String.raw`"João, \"Support\" \\ Team" <sender@example.test>`,
      'João, "Support" \\ Team',
    ],
    ['"Support <Help>" <sender@example.test>', "Support <Help>"],
    ["<sender@example.test>", "sender@example.test"],
  ]) {
    sender = wire;
    state.sender = wire;
    state.first = [
      message({
        from: wire,
        to: [wire],
        cc: [wire],
        reply_to: [wire],
        is_read: true,
      }),
    ];
    await page.goto(`/?view=mail&inbox=${a}`);
    const row = page.locator(`[data-thread="${firstThread}"]`);
    const full =
      label === "sender@example.test"
        ? label
        : `${label} <sender@example.test>`;
    await expect(row.locator("[title]")).toHaveText(label);
    await expect(row.locator("[title]")).toHaveAttribute("title", full);
    await row.click();
    await expect(page.locator("[data-message] h3")).toHaveText(full);
    await expect(page.getByText(`To: ${full}`, { exact: true })).toBeVisible();
    await expect(page.locator("[data-message] details")).toHaveCount(0);
    if (label === "DSX Unoesc – Extensão") {
      await capture(page, `address-quotes-${info.project.name}`);
    }
  }
});

test("reader navigation focuses the subject without drawing an input outline", async ({
  page,
}, info) => {
  const { state } = await reader(page);
  state.first = [
    message({ from: '"DSX Unoesc – Extensão" <sender@example.test>' }),
  ];
  await page.goto(url);
  const heading = page.getByRole("heading", {
    name: "Delivery schedule for next week",
    exact: true,
  });
  await expect(heading).toBeFocused();
  await expect(heading).toHaveCSS("outline-style", "none");
  await expect(page.locator("[data-message] h3")).toContainText(
    "DSX Unoesc – Extensão",
  );
  const controls = page.locator("[data-message] header button");
  for (let index = 0; index < (await controls.count()); index++) {
    await page.keyboard.press("Tab");
    await expect(controls.nth(index)).toBeFocused();
    await expect(controls.nth(index)).toHaveCSS("outline-style", "solid");
  }
  await expect(page.locator("[data-message] details")).toHaveCount(0);
  await expect(page.getByText("1 message", { exact: true })).toHaveCount(0);
  await capture(page, `reader-heading-${info.project.name}`);
});

test("only visible inbound bodies are marked read, including for read-only members and later pages", async ({
  page,
}) => {
  const { state } = await reader(page, true);
  state.cursor = true;
  state.first = [
    message({ text: "Visible body " + "A long paragraph. ".repeat(300) }),
    message({
      id: m2,
      content_state: "unavailable",
      content_error_code: "mail_content_missing",
      text: null,
    }),
    message({ id: m3, direction: "outbound", text: "Previously sent answer" }),
  ];
  state.next = [
    message({
      id: m4,
      text: "Later message body",
      occurred_at: "2026-12-03T11:00:00Z",
    }),
  ];
  await page.goto(url);
  await expect.poll(() => allRead(state)).toEqual([m1]);
  expect(state.continuationGets).toBe(0);
  await expect(
    page.getByRole("button", { name: "Load more messages" }),
  ).toHaveCount(0);
  await page
    .getByText("Later message body", { exact: true })
    .scrollIntoViewIfNeeded();
  await expect.poll(() => allRead(state)).toEqual([m1, m4]);
  expect(state.reads[1].expected_read_version).toBe("2");
  expect(allRead(state)).not.toContain(m2);
  expect(allRead(state)).not.toContain(m3);
  await page.getByRole("button", { name: "Back to conversations" }).click();
  const row = page.locator(`[data-thread="${firstThread}"]`);
  await expect(row).toContainText("Unread"); // Another message arrived beyond this snapshot.
  await expect(page.getByRole("button", { name: "Sync history" })).toHaveCount(
    0,
  );
});

test("HTML preserves styling and loads images while isolating scripts and unsafe URLs", async ({
  page,
}) => {
  const { state } = await reader(page);
  const contacted: string[] = [];
  await page.route("**/*.invalid/**", (route) => {
    contacted.push(route.request().url());
    return route.abort();
  });
  state.first = [
    message({
      text: "Plain alternative must not replace HTML",
      html: `<html><head><base href="https://tracker.invalid/"><meta http-equiv="refresh" content="0;url=https://tracker.invalid/redirect"><style>body{background:url(https://tracker.invalid/style)}.greeting{color:rgb(0, 70, 90)}</style></head><body onload="parent.pwned=true"><script>parent.pwned=true</script><p class="greeting" style="padding:12px">Hello <strong>Alex</strong>,</p><p>Confirm the delivery date in the project portal.</p><a href="https://example.test/plan">Project plan</a><a href="javascript:parent.pwned=true">Unsafe script</a><a href="data:text/html,unsafe">Unsafe data</a><a href="/api/v1/auth/logout">Relative link</a><img src="https://tracker.invalid/pixel" onerror="parent.pwned=true"><iframe src="https://tracker.invalid/frame"></iframe><form action="https://tracker.invalid/form"><input autofocus></form><svg><a xlink:href="javascript:alert(1)">svg</a></svg><math><mtext>math</mtext></math><p style="position:fixed;inset:0" id="root" class="topbar">Thanks for your help.</p></body></html>`,
    }),
  ];
  await page.goto(url);
  const frame = page.frameLocator('iframe[title^="Formatted message"]');
  await expect(frame.getByText("Thanks for your help.")).toBeVisible();
  await expect(
    frame.locator(
      "iframe,form,input,svg,math,base,[onerror],[onload],script:not([nonce])",
    ),
  ).toHaveCount(0);
  for (const name of ["Unsafe script", "Unsafe data", "Relative link"]) {
    await expect(frame.getByText(name)).not.toHaveAttribute("href");
    await expect(frame.getByText(name)).toHaveCSS(
      "text-decoration-line",
      "none",
    );
  }
  await expect(frame.getByRole("link", { name: "Project plan" })).toHaveCSS(
    "text-decoration-line",
    "underline",
  );
  await expect(
    frame.getByRole("link", { name: "Project plan" }),
  ).toHaveAttribute("target", "_blank");
  await expect(
    frame.getByRole("link", { name: "Project plan" }),
  ).toHaveAttribute("rel", "noopener noreferrer");
  await expect.poll(() => allRead(state)).toEqual([m1]);
  expect(
    await page.evaluate(() => ({
      pwned: Reflect.get(window, "pwned"),
      isolated: document.querySelector("iframe")?.contentDocument === null,
    })),
  ).toEqual({ pwned: undefined, isolated: true });
  expect(contacted).toEqual(["https://tracker.invalid/pixel"]);
  await expect(frame.locator(".greeting")).toHaveCSS("color", "rgb(0, 70, 90)");
  await expect(frame.locator(".greeting")).toHaveCSS("padding", "12px");
  await expect(
    page.getByText("Plain alternative must not replace HTML"),
  ).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Show plain text" }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Show formatted message" }),
  ).toHaveCount(0);
  expect(allRead(state)).toEqual([m1]);
});

test("unavailable signature images stay compact and senders without names are not duplicated", async ({
  page,
}, info) => {
  const { state } = await reader(page);
  await page.route("https://images.example.test/missing", (route) =>
    route.abort(),
  );
  await page.route("https://images.example.test/signature", (route) =>
    route.fulfill({
      contentType: "image/svg+xml",
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="900" height="150"><rect width="900" height="150" fill="#ededed"/></svg>',
    }),
  );
  state.first = [
    message({
      from: "<sales@example.test>",
      text: null,
      html: '<p>Hello, the presentation is attached.</p><p>--<br><img src="cid:signature" width="450" height="150" style="width:450px;height:150px" alt="Signature &lt;img onerror=alert(1)&gt;"></p><p><img src="https://images.example.test/missing" width="450" height="150" alt="Old logo"></p><img src="https://images.example.test/signature" width="900" height="150" alt="Company banner">',
    }),
  ];
  for (const locale of ["en", "pt-BR"]) {
    await page.setViewportSize(
      info.project.name === "mobile"
        ? { width: locale === "en" ? 390 : 320, height: 844 }
        : { width: 1440, height: 900 },
    );
    await page.context().addCookies([
      {
        name: "roostmail-locale",
        value: locale,
        url: process.env.APP_URL ?? "http://localhost:3100",
      },
    ]);
    await page.goto(url);
    await expect(page.locator("[data-message] h3")).toHaveText(
      "sales@example.test",
    );
    const frame = page.frameLocator("iframe");
    const label = locale === "en" ? "Image unavailable" : "Imagem indisponível";
    await expect(
      frame.getByText(`${label}: Signature <img onerror=alert(1)>`, {
        exact: true,
      }),
    ).toBeVisible();
    await expect(
      frame.getByText(`${label}: Old logo`, { exact: true }),
    ).toBeVisible();
    await expect(frame.locator("img")).toHaveCount(1);
    await expect(frame.locator("body")).toHaveCSS("padding", "16px");
    for (const fallback of await frame
      .locator("[data-roostmail-image-fallback]")
      .all()) {
      expect((await fallback.boundingBox())!.height).toBeLessThan(80);
    }
    const banner = (await frame
      .getByRole("img", { name: "Company banner" })
      .boundingBox())!;
    expect(banner.width / banner.height).toBeCloseTo(6, 1);
    expect(
      await frame
        .locator("body")
        .evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    ).toBeTruthy();
    await openPreferences(page);
    await page
      .getByRole("switch", {
        name: locale === "en" ? "Dark theme" : "Tema escuro",
        exact: true,
      })
      .setChecked(locale !== "en");
    await page.keyboard.press("Escape");
    await capture(page, `image-fallback-${info.project.name}-${locale}`);
  }
});

test("an unavailable image alone does not count as displayed readable content", async ({
  page,
}) => {
  const { state } = await reader(page);
  state.first = [
    message({
      text: null,
      html: '<img src="cid:missing" width="450" height="150">',
    }),
  ];
  await page.goto(url);
  await expect(
    page.frameLocator("iframe").getByText("Image unavailable", { exact: true }),
  ).toBeVisible();
  await page.waitForTimeout(300);
  expect(allRead(state)).toEqual([]);
  await page.route("https://images.example.test/image-only-missing", (route) =>
    route.abort(),
  );
  state.first = [
    message({
      text: null,
      html: '<img src="https://images.example.test/image-only-missing" width="450" height="150">',
    }),
  ];
  await page.reload();
  await expect(
    page.frameLocator("iframe").getByText("Image unavailable", { exact: true }),
  ).toBeVisible();
  await page.waitForTimeout(300);
  expect(allRead(state)).toEqual([]);
});

test("formatted messages expand to their full height and display images by default", async ({
  page,
}, info) => {
  const { state } = await reader(page);
  const imageRequests: string[] = [];
  await page.route("https://images.example.test/**", async (route) => {
    imageRequests.push(route.request().url());
    expect(route.request().headers().referer).toBeUndefined();
    await route.fulfill({
      contentType: "image/svg+xml",
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="600" height="100"><rect width="600" height="100" fill="#ededed"/><text x="28" y="60" font-family="sans-serif" font-size="28">Example company</text></svg>',
    });
  });
  state.first = [
    message({
      text: "Plain alternative",
      html: `<html><head><style>body{font-family:Arial,sans-serif;color:#202020;background:#fff}.content{padding:28px}p{margin:20px 0}@media(max-width:450px){.content{padding:16px}}</style></head><body><table width="100%" cellpadding="0" cellspacing="0" role="presentation"><tr><td><img src="https://images.example.test/logo" alt="Example company" width="600" style="width:100%;height:auto;display:block"></td></tr><tr><td class="content"><h2>Your weekly project update</h2><p>Hello Alex,</p><p>The next delivery is ready for your review. Here is the complete update.</p><div style="height:720px;background:#f7f7f7;padding:24px">Project notes<br>All of this message remains in the main reading area.</div><p>End of the full message.</p><a href="https://example.test/project" style="display:inline-block;padding:12px 20px;background:#202020;color:white;text-decoration:none;border-radius:6px">View project</a><p>Thank you,<br>The project team</p></td></tr></table></body></html>`,
    }),
  ];
  await page.setViewportSize(
    info.project.name === "mobile"
      ? { width: 390, height: 844 }
      : { width: 1440, height: 900 },
  );
  for (const locale of ["en", "pt-BR"]) {
    await page.context().addCookies([
      {
        name: "roostmail-locale",
        value: locale,
        url: process.env.APP_URL ?? "http://localhost:3100",
      },
    ]);
    await page.goto(url);
    const frameElement = page.locator("iframe");
    const frame = page.frameLocator("iframe");
    await expect(
      frame.getByRole("img", { name: "Example company" }),
    ).toBeVisible();
    await expect
      .poll(() =>
        frame
          .getByRole("img")
          .evaluate((img: HTMLImageElement) => img.naturalWidth),
      )
      .toBe(600);
    await expect
      .poll(async () => (await frameElement.boundingBox())!.height)
      .toBeGreaterThan(1000);
    expect(
      await frame
        .locator("body")
        .evaluate(
          () => document.documentElement.scrollHeight <= innerHeight + 1,
        ),
    ).toBeTruthy();
    const height = (await frameElement.boundingBox())!.height;
    await page.evaluate(() =>
      window.postMessage(
        { type: "roostmail:body-size", height: 999999, ready: true },
        "*",
      ),
    );
    expect((await frameElement.boundingBox())!.height).toBe(height);
    for (const theme of ["light", "dark"]) {
      await openPreferences(page);
      await page
        .getByRole("switch", {
          name: locale === "en" ? "Dark theme" : "Tema escuro",
          exact: true,
        })
        .setChecked(theme === "dark");
      await page.keyboard.press("Escape");
      await capture(page, `rich-${info.project.name}-${locale}-${theme}`);
    }
    await frame.getByText("End of the full message.").scrollIntoViewIfNeeded();
    await expect(frame.getByText("End of the full message.")).toBeInViewport();
  }
  expect(imageRequests.length).toBeGreaterThan(0);
  state.first = [
    message({
      text: null,
      html: '<body bgcolor="#000000" style="margin:20px"><font color="#ffffff"><p>First paragraph.</p><p>Final paragraph.</p></font></body>',
    }),
  ];
  await page.goto(url);
  const legacyFrame = page.frameLocator("iframe");
  await expect(legacyFrame.locator("body")).toHaveCSS(
    "background-color",
    "rgb(0, 0, 0)",
  );
  await expect
    .poll(() =>
      legacyFrame
        .locator("body")
        .evaluate(
          () => document.documentElement.scrollHeight <= innerHeight + 1,
        ),
    )
    .toBeTruthy();
  await legacyFrame.getByText("Final paragraph.").scrollIntoViewIfNeeded();
  await expect(legacyFrame.getByText("Final paragraph.")).toBeInViewport();
  state.first = [
    message({
      id: m2,
      text: null,
      html: '<img src="https://images.example.test/image-only" alt="Image-only message">',
    }),
  ];
  await page.goto(url);
  await expect(page.frameLocator("iframe").getByRole("img")).toBeVisible();
  await expect.poll(() => allRead(state)).toContain(m2);
});

test("message loading retries, expired pages reload and revoked requests clear private content", async ({
  page,
}) => {
  const { state } = await reader(page);
  state.getError = "service_unavailable";
  await page.goto(url);
  await expect(
    page.getByRole("button", { name: "Try again", exact: true }),
  ).toBeVisible();
  expect(state.reads).toEqual([]);
  state.getError = "";
  await page.getByRole("button", { name: "Try again", exact: true }).click();
  await expect.poll(() => allRead(state)).toEqual([m1]);
  const article = page.locator(`[data-message="${m1}"]`);
  await article.getByRole("button", { name: /Collapse message/ }).click();
  let failure = "mail_invalid_snapshot";
  await page.route("**/threads/*/messages/*?*", (route) =>
    route.fulfill({
      status: failure === "mail_not_found" ? 404 : 409,
      json: { code: failure, message: "Private diagnostic must not appear" },
    }),
  );
  await article.getByRole("button", { name: /Expand message/ }).click();
  await expect(
    page.getByRole("button", { name: "Reload conversation" }),
  ).toBeVisible();
  failure = "mail_not_found";
  state.first = [message({ is_read: true })];
  await page.getByRole("button", { name: "Reload conversation" }).click();
  await expect(page.locator("[data-body]")).toHaveCount(0);
  await expect(page.getByText(/Hello team/)).toHaveCount(0);
  await expect(
    page.getByText("Private diagnostic must not appear"),
  ).toHaveCount(0);
});

test("read failures can retry and conflicts refetch without replaying the automatic intent", async ({
  page,
}, info) => {
  const { state } = await reader(page);
  state.readError = "service_unavailable";
  await page.goto(url);
  await expect(
    page.getByRole("button", { name: "Retry saving read state" }),
  ).toBeVisible();
  await capture(page, `reader-error-${info.project.name}`);
  const getsBeforeConflict = state.gets;
  state.readVersion = 9;
  state.readError = "mail_state_conflict";
  await page.getByRole("button", { name: "Retry saving read state" }).click();
  await expect(
    page.getByText(/Reading changed in another window/),
  ).toBeVisible();
  await expect.poll(() => state.gets).toBeGreaterThan(getsBeforeConflict);
  await expect(page.locator("[data-body]")).toBeVisible();
  expect(state.reads).toHaveLength(2);
  await page.getByRole("button", { name: "Back to conversations" }).click();
  state.readError = "";
  await page
    .locator("button[data-thread]")
    .filter({ hasText: /Delivery schedule for next week/ })
    .click();
  await expect.poll(() => state.reads.length).toBe(3);
  expect(state.reads[2].expected_read_version).toBe("9");
});

test("hidden tabs and late selection responses never mark unseen bodies read", async ({
  page,
}) => {
  await page.addInitScript(() =>
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      get: () => "hidden",
    }),
  );
  const { state } = await reader(page);
  await page.goto(url);
  await expect(page.locator("[data-body]")).toBeVisible();
  expect(state.reads).toEqual([]);
  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      get: () => "visible",
    });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await expect.poll(() => allRead(state)).toEqual([m1]);
  await page.getByRole("button", { name: "Back to conversations" }).click();
  let release!: () => void;
  state.holdGet = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page
    .locator("button[data-thread]")
    .filter({ hasText: /Delivery schedule for next week/ })
    .click();
  await expect(page.getByText("Loading messages…")).toBeVisible();
  await page.getByRole("button", { name: "Back to conversations" }).click();
  await chooseAccount(page, b);
  release();
  await expect(
    page.getByRole("button", { name: /Billing question 1 / }),
  ).toBeVisible();
  await expect(page.locator("[data-body]")).toHaveCount(0);
  expect(state.reads).toHaveLength(1);
});

test("switching during CSRF lookup cancels the pending read mutation", async ({
  page,
}) => {
  const { state } = await reader(page);
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  let contexts = 0;
  await page.route("**/api/v1/auth/context", async (route) => {
    contexts++;
    if (contexts > 1) await held;
    await route.fallback();
  });
  await page.goto(`/?inbox=${a}&thread=${firstThread}`);
  await expect.poll(() => contexts).toBeGreaterThan(1);
  await page.getByRole("button", { name: "Back to conversations" }).click();
  release();
  await chooseAccount(page, b);
  await expect(
    page.getByRole("button", { name: /Billing question 1 / }),
  ).toBeVisible();
  expect(state.reads).toEqual([]);
});

test("reader metadata, long content and empty bodies remain usable in both locales and themes", async ({
  page,
}, info) => {
  const { state } = await reader(page);
  state.first = [
    message({
      attachments: [
        {
          id: a,
          filename: "Delivery schedule.pdf",
          content_type: "application/pdf",
          size_bytes: 2048,
          content_id: null,
        },
      ],
      cc: ["Operations <operations@example.test>"],
      reply_to: ["alex@example.test"],
    }),
    message({
      id: m2,
      text: "",
      html: null,
      from: "VeryLongSender".repeat(25) + "@example.test",
      subject: null,
      to: [],
      attachments: [
        {
          id: b,
          filename: null,
          content_type: null,
          size_bytes: null,
          content_id: null,
        },
      ],
    }),
  ];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.setViewportSize(
    info.project.name === "mobile"
      ? { width: 390, height: 844 }
      : { width: 1440, height: 1000 },
  );
  for (const locale of ["en", "pt-BR"]) {
    await page.context().addCookies([
      {
        name: "roostmail-locale",
        value: locale,
        url: process.env.APP_URL ?? "http://localhost:3100",
      },
    ]);
    state.first[0].is_read = true;
    await page.goto(url);
    await page
      .locator(`[data-message="${m1}"] button[aria-expanded]`)
      .first()
      .click();
    for (const theme of ["light", "dark"]) {
      await openPreferences(page);
      await page
        .getByRole("switch", {
          name: locale === "en" ? "Dark theme" : "Tema escuro",
          exact: true,
        })
        .setChecked(theme === "dark");
      await page.keyboard.press("Escape");
      await expect(
        page.getByText("Delivery schedule.pdf", { exact: true }),
      ).toBeVisible();
      await capture(page, `reader-${info.project.name}-${locale}-${theme}`);
    }
  }
  await expect(page.locator("[data-message] details")).toHaveCount(0);
  await expect(page.getByText("2 mensagens", { exact: true })).toHaveCount(0);
  await page
    .getByText("Esta mensagem não contém texto legível.", { exact: true })
    .scrollIntoViewIfNeeded();
  expect(allRead(state)).not.toContain(m2);
  await page.setViewportSize({ width: 320, height: 780 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  expect(errors).toEqual([]);
});

test("read capability is respected and foreign message responses fail closed", async ({
  page,
}) => {
  const { state } = await reader(page);
  await page.route("**/mail-status", async (route) => {
    return route.fulfill({
      json: {
        inbox_id: a,
        history_state: "complete",
        folders: ["inbox", "sent", "archive", "spam", "trash"].map(
          (folder) => ({ folder, total_threads: 1, unread_threads: 1 }),
        ),
        unread_threads: 1,
        capabilities: {
          can_change_own_read_state: false,
        },
        ...Object.fromEntries(
          ["connection", "history", "receiving", "sending"].map((stage) => [
            stage,
            { state: "unbound", error_code: "", updated_at: null },
          ]),
        ),
      },
    });
  });
  await page.goto(url);
  await expect(page.locator("[data-body]")).toBeVisible();
  await expect(page.locator("[data-message] h3")).toBeVisible();
  expect(state.reads).toEqual([]);
  await page.unroute("**/mail-status");
  state.first = [
    message({ thread_id: b, text: "Foreign body must never appear" }),
  ];
  await page.reload();
  await expect(
    page.getByRole("button", { name: "Try again", exact: true }),
  ).toBeVisible();
  await expect(page.locator("[data-body]")).toHaveCount(0);
  await expect(page.getByText("Foreign body must never appear")).toHaveCount(0);
  expect(state.reads).toEqual([]);
});

test("reply chains fold quoted history and retain stable message choices after reading", async ({
  page,
}, info) => {
  const { state } = await reader(page);
  state.first = [
    message({ is_read: true, text: "Can we deliver on Friday?" }),
    message({
      id: m2,
      text: null,
      html: '<p>Friday works for us.</p><div class="gmail_quote"><p>On Thursday Alex wrote:</p><blockquote>Can we deliver on Friday?</blockquote></div>',
    }),
    message({
      id: m3,
      text: null,
      html: '<p>Delivery is confirmed.</p><div class="gmail_quote"><p>On Friday Alex wrote:</p><blockquote>Friday works for us.<blockquote>Can we deliver on Friday?</blockquote></blockquote></div>',
    }),
  ];
  await page.goto(url);
  await expect(page.locator("[data-message]")).toHaveCount(3);
  expect(state.requests[0].pathname.endsWith("/message-headers")).toBe(true);
  await expect(page.locator(`[data-body="${m1}"]`)).toHaveCount(0);
  for (const id of [m2, m3]) {
    const article = page.locator(`[data-message="${id}"]`);
    await expect(
      article.getByRole("button", { name: "Show quoted content" }),
    ).toBeVisible();
    const frame = article.frameLocator("iframe");
    await expect(
      frame.getByText("Can we deliver on Friday?", { exact: true }),
    ).toHaveCount(0);
  }
  const answer = page.locator(`[data-message="${m2}"]`);
  await answer.locator("[data-body]").scrollIntoViewIfNeeded();
  await expect.poll(() => allRead(state)).toContain(m2);
  await expect(
    answer.getByRole("button", { name: /Collapse message from/ }),
  ).toHaveAttribute("aria-expanded", "true");
  await expect(answer.getByText("Unread", { exact: true })).toHaveCount(0);
  const quote = answer.getByRole("button", { name: "Show quoted content" });
  await quote.click();
  await expect(
    answer
      .frameLocator("iframe")
      .getByText("Can we deliver on Friday?", { exact: true }),
  ).toBeVisible();
  const hide = answer.getByRole("button", { name: "Hide quoted content" });
  await expect(hide).toBeFocused();
  await hide.click();
  await expect(
    answer
      .frameLocator("iframe")
      .getByText("Can we deliver on Friday?", { exact: true }),
  ).toHaveCount(0);
  await answer.getByRole("button", { name: /Collapse message from/ }).click();
  await expect(answer.locator("iframe")).toHaveCount(0);
  await expect(
    answer.getByRole("button", { name: /Expand message from/ }),
  ).toHaveAttribute("aria-expanded", "false");
  await capture(page, `conversation-folded-${info.project.name}`);
});

test("collapsed unread messages and their quoted copies remain unread until expanded", async ({
  page,
}) => {
  const { state } = await reader(page);
  state.first = [
    message({ text: "First unread contribution" }),
    message({ id: m2, text: "Middle unread contribution" }),
    message({
      id: m3,
      direction: "outbound",
      text: "Latest answer\n\nOn Friday Alex wrote:\n> Middle unread contribution",
    }),
  ];
  await page.goto(url);
  await expect.poll(() => allRead(state)).toEqual([m1]);
  const middle = page.locator(`[data-message="${m2}"]`);
  await expect(middle.locator("[data-body]")).toHaveCount(0);
  await expect(middle.getByText("Unread", { exact: true })).toBeVisible();
  await page
    .locator(`[data-message="${m3}"]`)
    .getByRole("button", { name: "Show quoted content" })
    .click();
  expect(allRead(state)).not.toContain(m2);
  const expand = middle.getByRole("button", { name: /Expand message from/ });
  await expand.focus();
  await page.keyboard.press("Enter");
  await middle.locator("[data-body]").scrollIntoViewIfNeeded();
  await expect.poll(() => allRead(state)).toEqual([m1, m2]);
});

test("plain text citations expand reversibly while inline, forwarded and standalone quotations stay visible", async ({
  page,
}) => {
  test.setTimeout(60_000);
  const { state } = await reader(page);
  state.first = [
    message({
      text: "Confirmed for Friday.\n\nEm quinta-feira Alex escreveu:\n> Original question\n> Older history",
    }),
  ];
  await page.goto(url);
  const body = page.locator("[data-body]");
  await expect(body).toHaveText("Confirmed for Friday.");
  await page.getByRole("button", { name: "Show quoted content" }).click();
  await expect(body).toContainText("Original question");
  await page.getByRole("button", { name: "Hide quoted content" }).click();
  await expect(body).not.toContainText("Original question");
  for (const text of [
    "On Friday Alex wrote:\n> Original question\nMy inline answer stays visible",
    "Forwarded message\nOn Friday Alex wrote:\n> Forwarded details",
    "A useful quotation:\n> Standalone quotation",
    "On Friday Alex wrote:\n> Quote-only message",
  ]) {
    state.first = [message({ text, is_read: true })];
    await page.goto(url);
    await expect(body).toHaveText(text);
    await expect(
      page.getByRole("button", { name: "Show quoted content" }),
    ).toHaveCount(0);
  }
});

test("HTML inline answers, forwarded bodies and standalone quotations are preserved", async ({
  page,
}) => {
  test.setTimeout(60_000);
  const { state } = await reader(page);
  for (const html of [
    "<p>On Friday Alex wrote:</p><blockquote>Question one</blockquote><p>My inline answer stays visible</p><blockquote>Question two</blockquote>",
    '<p>Forwarded message</p><div class="gmail_quote">Forwarded details</div>',
    "<p>A useful quotation:</p><blockquote>Standalone quotation</blockquote>",
    '<div class="gmail_quote">Quote-only message</div>',
    "<p>On Friday Alex wrote:</p><blockquote>Question one</blockquote><p>My inline answer stays visible</p>",
  ]) {
    state.first = [message({ text: null, html, is_read: true })];
    await page.goto(url);
    await expect(page.frameLocator("iframe").locator("body")).toContainText(
      html.includes("inline")
        ? "My inline answer stays visible"
        : html.includes("Forwarded")
          ? "Forwarded details"
          : html.includes("Standalone")
            ? "Standalone quotation"
            : "Quote-only message",
    );
    await expect(
      page.getByRole("button", { name: "Show quoted content" }),
    ).toHaveCount(0);
  }
});

test("conversation disclosures fit 320px Portuguese dark reading", async ({
  page,
}, info) => {
  const { state } = await reader(page);
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: "pt-BR",
      url: process.env.APP_URL ?? "http://localhost:3100",
    },
  ]);
  await page.setViewportSize({ width: 320, height: 780 });
  state.first = [
    message({ is_read: true }),
    message({
      id: m2,
      text: "Resposta nova\n\nEm quinta-feira Alex escreveu:\n> Mensagem anterior",
    }),
  ];
  await page.goto(url);
  await openPreferences(page);
  await page.getByRole("switch", { name: "Tema escuro", exact: true }).click();
  await page.keyboard.press("Escape");
  await expect(
    page.getByRole("button", { name: "Mostrar conteúdo citado" }),
  ).toBeVisible();
  await expect(
    page.locator(`[data-message="${m1}"] button[aria-expanded]`).first(),
  ).toHaveAttribute("aria-expanded", "false");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await capture(page, `conversation-pt-dark-${info.project.name}`);
});

test("a search match inside quoted history opens expanded with the full sanitized body", async ({
  page,
}) => {
  const { state } = await reader(page);
  state.first = [
    message({
      id: m3,
      is_read: true,
      text: null,
      html: '<p>A new contribution</p><div class="gmail_quote">Historical search match</div>',
    }),
  ];
  await page.route("**/mail-search?*", (route) =>
    route.fulfill({
      json: {
        items: [
          {
            thread: threadSummary(),
            message_id: m3,
            subject: "Historical search match",
            sender: "Alex <alex@example.test>",
            occurred_at: "2026-12-03T10:00:00Z",
            excerpt: "Historical search match",
            match: "exact",
          },
        ],
        history_state: "complete",
        pending_messages: 0,
        failed_messages: 0,
        backend: "postgresql",
      },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  await page.getByLabel("Search this inbox", { exact: true }).fill("history");
  await page
    .getByRole("button", { name: "Search", exact: true })
    .last()
    .click();
  const row = page.locator(`[data-thread="${firstThread}"]`);
  await expect(row).toContainText("Historical search match");
  await row.click();
  await expect(
    page
      .frameLocator("iframe")
      .getByText("Historical search match", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Hide quoted content" }),
  ).toHaveAttribute("aria-expanded", "true");
  expect(state.requests[0].searchParams.get("anchor_message_id")).toBe(m3);
  expect(state.requests[0].searchParams.has("start")).toBe(false);
});

test("sanitized cite, attributed and Yahoo quote markers fold and restore without hiding the answer", async ({
  page,
}) => {
  const { state } = await reader(page);
  const ids = [m1, m2, m3];
  state.first = [
    '<blockquote type="cite">Previous correspondence</blockquote>',
    "<p>On Friday Alex wrote:</p><blockquote>Previous correspondence</blockquote>",
    '<div class="yahoo_quoted">Previous correspondence</div>',
  ].map((quote, index) =>
    message({
      id: ids[index],
      is_read: true,
      text: null,
      html: `<p>New answer remains visible</p>${quote}`,
    }),
  );
  await page.goto(url);
  await expect(page.locator("[data-message]")).toHaveCount(3);
  for (const id of ids) {
    const article = page.locator(`[data-message="${id}"]`);
    const expand = article.getByRole("button", { name: /Expand message from/ });
    if (id !== m3) await expand.click();
    const frame = article.frameLocator("iframe");
    await expect(
      frame.getByText("New answer remains visible", { exact: true }),
    ).toBeVisible();
    await expect(
      frame.getByText("Previous correspondence", { exact: true }),
    ).toHaveCount(0);
    await article.getByRole("button", { name: "Show quoted content" }).click();
    await expect(
      frame.getByText("Previous correspondence", { exact: true }),
    ).toBeVisible();
  }
});
