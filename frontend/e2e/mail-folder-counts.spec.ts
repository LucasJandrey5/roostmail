import { test, expect } from "@playwright/test";
import {
  a,
  b,
  fixture,
  openMailNavigation,
  capture,
  threadSummary,
} from "./mail-fixture";

test("folder totals show localized message counts, zero, and refresh after starring and polling", async ({
  page,
}, info) => {
  const mobile = info.project.name === "mobile";
  await page.clock.install();
  const counts = {
    inbox: 12345,
    favorites: 2,
    sent: 41,
    archive: 9,
    spam: 0,
    trash: 7,
  };
  const state = await fixture(page, {
    messageCounts: { [a]: counts, [b]: { inbox: 8, favorites: 0 } },
  });
  await page.route("**/inboxes/*/threads?*", (route) =>
    route.fulfill({
      json: {
        items: [
          {
            ...threadSummary(),
            latest_message_id: "60000000-0000-4000-8000-000000000001",
            favorite_message_id: null,
          },
        ],
        list_revision: "1",
        total_threads: 1,
        history_state: "complete",
      },
    }),
  );
  await page.route("**/messages/*/favorite", async (route) => {
    counts.favorites = 3;
    await route.fulfill({
      json: {
        inbox_id: a,
        message_id: route.request().url().split("/").at(-2),
        is_favorite: true,
        list_revision: "2",
        thread: {
          ...threadSummary(),
          favorite_message_id: "60000000-0000-4000-8000-000000000001",
        },
      },
    });
  });
  await page.setViewportSize({ width: mobile ? 320 : 1440, height: 900 });
  if (mobile) {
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
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  const nav = page.getByRole("navigation", {
    name: mobile ? "Pastas" : "Folders",
    exact: true,
  });
  const labels = mobile
    ? ["Entrada", "Favoritos", "Enviadas", "Arquivo", "Spam", "Lixeira"]
    : ["Inbox", "Favorites", "Sent", "Archive", "Spam", "Trash"];
  for (const [index, count] of Object.values(counts).entries()) {
    const button = nav.getByRole("button", {
      name: labels[index],
      exact: true,
    });
    await expect(button.locator("span[aria-hidden=true]")).toHaveText(
      count.toLocaleString(mobile ? "pt-BR" : "en"),
    );
    await expect(button).toHaveAccessibleDescription(
      new RegExp(mobile ? "mensage(m|ns)" : "messages?"),
    );
  }
  await capture(page, `folder-counts-${info.project.name}`);
  counts.inbox = 12346;
  await page.clock.fastForward(15001);
  await expect(
    nav
      .getByRole("button", { name: labels[0], exact: true })
      .locator("span[aria-hidden=true]"),
  ).toHaveText(mobile ? "12.346" : "12,346");
  if (mobile) await page.keyboard.press("Escape");
  await page
    .getByRole("button", {
      name: mobile
        ? /Adicionar mensagem aos favoritos/
        : /Add message to favorites/,
    })
    .first()
    .click();
  await openMailNavigation(page);
  await expect(
    nav
      .getByRole("button", { name: labels[1], exact: true })
      .locator("span[aria-hidden=true]"),
  ).toHaveText("3");
  expect(
    state.calls.filter((call) => /message-headers|read-state/.test(call)),
  ).toEqual([]);
});

test("older status without message totals leaves unknown counts absent", async ({
  page,
}) => {
  await fixture(page);
  await page.goto(`/?inbox=${a}`);
  await openMailNavigation(page);
  const nav = page.getByRole("navigation", { name: "Folders", exact: true });
  await expect(
    nav.getByRole("button", { name: "Inbox", exact: true }),
  ).toBeVisible();
  await expect(nav.locator("span[aria-hidden=true]")).toHaveCount(0);
});
