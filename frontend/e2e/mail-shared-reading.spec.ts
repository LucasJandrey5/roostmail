import { test, expect, type Page } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import {
  a,
  firstThread,
  fixture,
  threadSummary,
  message,
  headerPage,
  openListOptions,
  refreshMailList,
  selectPageRows,
} from "./mail-fixture";

const second = "50000000-0000-4000-8000-000000000002";
const third = "50000000-0000-4000-8000-000000000003";
function model() {
  return {
    read: new Map([firstThread, second, third].map((id) => [id, false])),
    version: 0,
    writes: [] as Record<string, unknown>[],
    automatic: [] as unknown[],
    fail: false,
    revoke: false,
  };
}
async function sharedFixture(page: Page, state: ReturnType<typeof model>) {
  await fixture(page, { member: true });
  const summary = (id: string) => ({
    ...threadSummary(a, id),
    subject:
      id === firstThread
        ? "Delivery schedule"
        : id === second
          ? "Invoice review"
          : "Older mail",
    message_count: 1,
    unread_message_count: state.read.get(id) ? 0 : 1,
    has_unread: !state.read.get(id),
    read_version: String(state.version),
  });
  await page.route("**/threads?*", (route) => {
    const more = new URL(route.request().url()).searchParams.has("cursor");
    return route.fulfill({
      json: {
        items: (more ? [third] : [firstThread, second]).map(summary),
        total_threads: 3,
        list_revision: String(state.version + 1),
        history_state: "complete",
        ...(more ? {} : { next_cursor: "second-page" }),
      },
    });
  });
  await page.route("**/inboxes/*/read-state", (route) => {
    const input = route.request().postDataJSON();
    expect(route.request().headers()["x-csrf-token"]).toBe("fixture-csrf");
    state.writes.push(input);
    if (state.revoke || state.fail)
      return route.fulfill({
        status: state.revoke ? 404 : 503,
        json: {
          code: state.revoke ? "mail_not_found" : "service_unavailable",
          message: "Unavailable",
        },
      });
    const ids: string[] = input.thread_ids ?? [...state.read.keys()];
    const changed = ids.filter(
      (id) => state.read.get(id) !== input.is_read,
    ).length;
    for (const id of ids) state.read.set(id, input.is_read);
    state.version++;
    return route.fulfill({
      json: {
        inbox_id: a,
        changed_messages: changed,
        threads: input.thread_ids ? ids.map(summary) : [],
      },
    });
  });
  await page.route("**/threads/*/message-headers?*", (route) => {
    const url = new URL(route.request().url());
    const id = url.pathname.split("/")[6];
    const item = message({
      thread_id: id,
      is_read: state.read.get(id),
      text: "Shared reading body",
      html: null,
      attachments: [],
    });
    return route.fulfill({
      json: headerPage(
        {
          thread: summary(id),
          items: [item],
          read_version: String(state.version),
          snapshot_token: "shared-snapshot",
        },
        url,
      ),
    });
  });
  await page.route("**/threads/*/messages/*?*", (route) => {
    const id = new URL(route.request().url()).pathname.split("/")[6];
    return route.fulfill({
      json: message({
        thread_id: id,
        is_read: state.read.get(id),
        text: "Shared reading body",
        html: null,
        attachments: [],
      }),
    });
  });
  await page.route("**/threads/*/read-state", (route) => {
    const id = new URL(route.request().url()).pathname.split("/")[6];
    state.automatic.push(route.request().postDataJSON());
    state.read.set(id, true);
    state.version++;
    return route.fulfill({
      json: { thread: summary(id), read_version: String(state.version) },
    });
  });
}

test("shared selection actions reach another user without opening bodies", async ({
  page,
  context,
}, info) => {
  const state = model();
  await sharedFixture(page, state);
  const teammate = await context.newPage();
  await sharedFixture(teammate, state);
  await page.goto(`/?inbox=${a}`);
  await teammate.goto(`/?inbox=${a}`);
  await expect(
    page.getByRole("button", { name: /^Mark as (un)?read for everyone:/ }),
  ).toHaveCount(info.project.name === "mobile" ? 0 : 2);
  if (info.project.name !== "mobile")
    await expect(
      page.getByRole("group", {
        name: "Actions for Delivery schedule",
        exact: true,
      }),
    ).toHaveCSS("opacity", "0");
  await page
    .getByRole("checkbox", {
      name: "Select: Delivery schedule",
      exact: true,
    })
    .check();
  await expect(
    page.getByRole("button", {
      name: "Mark all in Inbox as read for everyone",
      exact: true,
    }),
  ).toHaveCount(0);
  await page
    .getByRole("button", {
      name: "Mark selected as read for everyone",
      exact: true,
    })
    .click();
  await expect(page.locator(`[data-thread="${firstThread}"]`)).toHaveAttribute(
    "data-unread",
    "false",
  );
  await refreshMailList(teammate);
  await expect(
    teammate.locator(`[data-thread="${firstThread}"]`),
  ).toHaveAttribute("data-unread", "false");
  await teammate
    .getByRole("checkbox", {
      name: "Select: Delivery schedule",
      exact: true,
    })
    .check();
  await teammate
    .getByRole("button", {
      name: "Mark selected as unread for everyone",
      exact: true,
    })
    .click();
  await refreshMailList(page);
  await expect(page.locator(`[data-thread="${firstThread}"]`)).toHaveAttribute(
    "data-unread",
    "true",
  );
  await selectPageRows(page);
  await page
    .getByRole("button", {
      name: "Mark selected as read for everyone",
      exact: true,
    })
    .click();
  await expect(
    page.locator('button[data-thread][data-unread="false"]'),
  ).toHaveCount(2);
  await page
    .getByRole("button", {
      name: "Mark selected as unread for everyone",
      exact: true,
    })
    .click();
  await expect(
    page.locator('button[data-thread][data-unread="true"]'),
  ).toHaveCount(2);
  expect(state.automatic).toHaveLength(0);
  await teammate.close();
});

test("all read covers other pages and explicit unread remains while the reader is open", async ({
  page,
}) => {
  const state = model();
  await sharedFixture(page, state);
  await page.goto(`/?inbox=${a}`);
  await openListOptions(page);
  await page
    .getByRole("button", {
      name: "Mark all in Inbox as read for everyone",
      exact: true,
    })
    .click();
  const dialog = page.getByRole("dialog", {
    name: "Mark all in Inbox as read?",
    exact: true,
  });
  await expect(dialog).toBeVisible();
  expect(state.writes).toHaveLength(0);
  await dialog
    .getByRole("button", { name: "Mark all as read", exact: true })
    .click();
  await expect(dialog).not.toBeVisible();
  await expect(page.locator(`[data-thread="${firstThread}"]`)).toHaveAttribute(
    "data-unread",
    "false",
  );
  expect(state.writes[0]).toEqual({ is_read: true, folder: "inbox" });
  expect([...state.read.values()].every(Boolean)).toBe(true);
  await page.getByRole("button", { name: "Next page", exact: true }).click();
  await expect(page.locator(`[data-thread="${third}"]`)).toHaveAttribute(
    "data-unread",
    "false",
  );
  await refreshMailList(page);
  await page.locator("button[data-thread]").first().click();
  await expect(
    page.getByText("Shared reading body", { exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Mark as unread for everyone", exact: true })
    .click();
  await expect(
    page.getByText("Shared reading body", { exact: true }),
  ).toBeVisible();
  await expect(
    page
      .getByRole("region", { name: "Message reader", exact: true })
      .getByText("Unread", { exact: true }),
  ).toBeVisible();
  // Give display effects another browser turn and visibility recovery event.
  await page.evaluate(() =>
    document.dispatchEvent(new Event("visibilitychange")),
  );
  expect(state.automatic).toHaveLength(0);
  expect(state.read.get(firstThread)).toBe(false);
  await page
    .getByRole("button", { name: "Back to conversations", exact: true })
    .click();
  await page.locator("button[data-thread]").first().click();
  await expect.poll(() => state.automatic.length).toBe(1);
});

test("failures preserve flags and offer retry; revoked access clears mail", async ({
  page,
}) => {
  const state = model();
  await sharedFixture(page, state);
  await page.goto(`/?inbox=${a}`);
  await page
    .getByRole("checkbox", {
      name: "Select: Delivery schedule",
      exact: true,
    })
    .check();
  state.fail = true;
  await page
    .getByRole("button", {
      name: "Mark selected as read for everyone",
      exact: true,
    })
    .click();
  await expect(
    page.getByText("Could not save the read state. Try again."),
  ).toBeVisible();
  expect(state.read.get(firstThread)).toBe(false);
  state.fail = false;
  await page
    .getByRole("alert")
    .filter({ hasText: "Could not save the read state" })
    .getByRole("button", { name: "Try again" })
    .click();
  await expect(page.locator(`[data-thread="${firstThread}"]`)).toHaveAttribute(
    "data-unread",
    "false",
  );
  state.revoke = true;
  await page
    .getByRole("button", {
      name: "Mark selected as unread for everyone",
      exact: true,
    })
    .click();
  await expect(page.locator("button[data-thread]")).toHaveCount(0);
});

test("localized shared controls fit narrow dark layouts and keyboard activation", async ({
  page,
}, info) => {
  const mobile = info.project.name === "mobile";
  if (mobile) {
    await page.setViewportSize({ width: 320, height: 760 });
    await page.context().addCookies([
      {
        name: "roostmail-locale",
        value: "pt-BR",
        url: "http://localhost:3100",
      },
    ]);
    await page.addInitScript(() =>
      localStorage.setItem("roostmail-theme", "dark"),
    );
  }
  const state = model();
  await sharedFixture(page, state);
  await page.goto(`/?inbox=${a}`);
  const markAll = page.getByRole("button", {
    name: mobile
      ? "Marcar todas em Entrada como lidas para todos"
      : "Mark all in Inbox as read for everyone",
    exact: true,
  });
  const dialog = page.getByRole("dialog");
  const cancel = dialog.getByRole("button", {
    name: mobile ? "Cancelar" : "Cancel",
    exact: true,
  });
  const confirm = dialog.getByRole("button", {
    name: mobile ? "Marcar todas como lidas" : "Mark all as read",
    exact: true,
  });
  await openListOptions(page);
  const returnFocus = mobile
    ? page.getByRole("button", { name: "Opções de seleção", exact: true })
    : markAll;
  await expect(markAll).toBeEnabled();
  await markAll.focus();
  await page.keyboard.press("Enter");
  await expect(dialog).toBeVisible();
  await expect(cancel).toBeFocused();
  await page.keyboard.press("Shift+Tab");
  await expect(confirm).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(cancel).toBeFocused();
  await mkdir("/tmp/roostmail-mark-all", { recursive: true });
  await page.screenshot({
    path: `/tmp/roostmail-mark-all/${info.project.name}-dialog.png`,
  });
  await cancel.click();
  await expect(dialog).not.toBeVisible();
  await expect(returnFocus).toBeFocused();
  expect(state.writes).toHaveLength(0);
  await openListOptions(page);
  await markAll.click();
  await page.keyboard.press("Escape");
  await expect(dialog).not.toBeVisible();
  await expect(returnFocus).toBeFocused();
  expect(state.writes).toHaveLength(0);
  await selectPageRows(page);
  await expect(markAll).toHaveCount(0);
  await selectPageRows(page, false);
  await openListOptions(page);
  await expect(markAll).toBeVisible();
  await selectPageRows(page);
  const action = page.getByRole("button", {
    name: mobile
      ? "Marcar selecionadas como lidas para todos"
      : "Mark selected as read for everyone",
    exact: true,
  });
  await action.focus();
  await page.keyboard.press("Enter");
  await expect(page.locator(`[data-thread="${firstThread}"]`)).toHaveAttribute(
    "data-unread",
    "false",
  );
  await expect(
    page.getByText(
      /Leitura atualizada para todos\.|Read state updated for everyone\./,
    ),
  ).toHaveCount(0);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await mkdir("/tmp/roostmail-shared-reading", { recursive: true });
  await page.screenshot({
    path: `/tmp/roostmail-shared-reading/${info.project.name}.png`,
  });
});
