import { test, expect } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import {
  fixture,
  a,
  threadSummary,
  now,
  chooseFolder,
  refreshMailList,
  selectPageRows,
} from "./mail-fixture";

test("toolbar selects without reading, pages in both directions and refreshes", async ({
  page,
}) => {
  const f = await fixture(page);
  await page.goto(`/?inbox=${a}`);
  const all = page.getByRole("checkbox", {
    name: "Select all on this page",
    exact: true,
    includeHidden: true,
  });
  const next = page.getByRole("button", { name: "Next page", exact: true });
  const previous = page.getByRole("button", {
    name: "Previous page",
    exact: true,
  });
  await expect(page.getByText("1–12 of 13", { exact: true })).toBeVisible();
  await expect(previous).toBeDisabled();
  await page
    .getByRole("checkbox", {
      name: "Select: Delivery schedule for next week",
      exact: true,
    })
    .check();
  await expect(all).toHaveJSProperty("indeterminate", true);
  await expect(page.getByText("1 selected", { exact: true })).toBeVisible();
  await selectPageRows(page);
  await expect(page.getByText("12 selected", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Selection options" }).click();
  await page.getByRole("button", { name: "Deselect all", exact: true }).click();
  await expect(all).not.toBeChecked();
  await page.getByRole("button", { name: "Selection options" }).click();
  await page.getByRole("button", { name: "Unread", exact: true }).click();
  await expect(all).toBeChecked();
  expect(
    f.calls.some((c) => c.includes("/messages") || c.startsWith("PATCH")),
  ).toBe(false);
  await next.click();
  await expect(page.getByText("13–13 of 13", { exact: true })).toBeVisible();
  await expect(
    page
      .locator("button[data-thread]")
      .filter({ hasText: /Delivery schedule/ }),
  ).toHaveCount(0);
  await expect(
    page.getByRole("checkbox", { name: /Select: Older conversation/ }),
  ).not.toBeChecked();
  await expect(next).toBeDisabled();
  await previous.click();
  await expect(page.getByText("1–12 of 13", { exact: true })).toBeVisible();
  await next.click();
  await expect(page.getByText("13–13 of 13", { exact: true })).toBeVisible();
  await refreshMailList(page);
  await expect(page.getByText("1–12 of 13", { exact: true })).toBeVisible();
  await chooseFolder(page, "Trash");
  await expect(all).toBeDisabled();
  if ((page.viewportSize()?.width ?? 1280) >= 760) {
    await expect(page.getByText("0–0 of 0", { exact: true })).toBeVisible();
    await expect(next).toBeDisabled();
    await expect(previous).toBeDisabled();
  } else {
    await expect(page.locator("[data-thread-row]")).toHaveCount(0);
    await expect(next).toHaveCount(0);
  }
});

test("search pagination retains exact totals and query", async ({ page }) => {
  await fixture(page);
  await page.route("**/mail-search?*", (route) => {
    const more = new URL(route.request().url()).searchParams.has("cursor");
    return route.fulfill({
      json: {
        items: [
          {
            thread: threadSummary(
              a,
              more ? "50000000-0000-4000-8000-000000000002" : undefined,
            ),
            message_id: "60000000-0000-4000-8000-000000000001",
            subject: more ? "Older match" : "First match",
            sender: "Alex",
            occurred_at: now,
            excerpt: "Matching text",
            match: "exact",
          },
        ],
        total_threads: 2,
        ...(more ? {} : { next_cursor: "search-page-two" }),
        history_state: "complete",
        pending_messages: 0,
        failed_messages: 0,
        backend: "postgresql",
      },
    });
  });
  await page.goto(`/?inbox=${a}`);
  await page.getByLabel("Search this inbox", { exact: true }).fill("match");
  await page.getByRole("button", { name: "Search", exact: true }).click();
  await expect(page.getByText("1–1 of 2", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Next page", exact: true }).click();
  await expect(page.getByText("2–2 of 2", { exact: true })).toBeVisible();
  await expect(
    page.locator("button[data-thread]").filter({ hasText: "Older match" }),
  ).toBeVisible();
  await expect(
    page.locator("button[data-thread]").filter({ hasText: "First match" }),
  ).toHaveCount(0);
  await page
    .getByRole("button", { name: "Previous page", exact: true })
    .click();
  await expect(page.getByText("1–1 of 2", { exact: true })).toBeVisible();
  await expect(
    page.getByLabel("Search this inbox", { exact: true }),
  ).toHaveValue("match");
});

test("large totals and selected rows fit the localized light and dark toolbar", async ({
  page,
}, info) => {
  await fixture(page);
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
  await page.route("**/threads?*", (route) =>
    route.fulfill({
      json: {
        items: Array.from({ length: 50 }, (_, i) =>
          threadSummary(
            a,
            `50000000-0000-4000-8000-${String(i + 1).padStart(12, "0")}`,
          ),
        ),
        total_threads: 15089,
        next_cursor: "next",
        list_revision: "1",
        history_state: "complete",
      },
    }),
  );
  await page.goto(`/?inbox=${a}`);
  await expect(
    page.getByText(mobile ? "1–50 de 15.089" : "1–50 of 15,089", {
      exact: true,
    }),
  ).toBeVisible();
  await selectPageRows(page);
  await expect(
    page.getByText(mobile ? "50 selecionadas" : "50 selected", { exact: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page
    .getByRole("button", {
      name: mobile ? "Opções de seleção" : "Selection options",
    })
    .click();
  const option = page.getByRole("button", {
    name: mobile ? "Desmarcar todas" : "Deselect all",
    exact: true,
  });
  await expect(option).toBeInViewport();
  await page.keyboard.press("Escape");
  await mkdir("/tmp/roostmail-toolbar", { recursive: true });
  await page.screenshot({
    path: `/tmp/roostmail-toolbar/${info.project.name}.png`,
  });
});

test("previous pages reuse the correct cursor and reset page selection", async ({
  page,
}) => {
  await fixture(page);
  const cursors: string[] = [];
  await page.route("**/threads?*", (route) => {
    const cursor =
      new URL(route.request().url()).searchParams.get("cursor") ?? "";
    cursors.push(cursor);
    const index = cursor === "third" ? 2 : cursor === "second" ? 1 : 0;
    return route.fulfill({
      json: {
        items: [
          threadSummary(
            a,
            `50000000-0000-4000-8000-${String(index + 1).padStart(12, "0")}`,
          ),
        ],
        total_threads: 3,
        ...(index === 2
          ? {}
          : { next_cursor: index === 0 ? "second" : "third" }),
        list_revision: "1",
        history_state: "complete",
      },
    });
  });
  await page.goto(`/?inbox=${a}`);
  await expect(page.getByText("1–1 of 3", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Next page", exact: true }).click();
  await expect(page.getByText("2–2 of 3", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Next page", exact: true }).click();
  await expect(page.getByText("3–3 of 3", { exact: true })).toBeVisible();
  await selectPageRows(page);
  await page
    .getByRole("button", { name: "Previous page", exact: true })
    .click();
  await expect(page.getByText("2–2 of 3", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("checkbox", {
      name: "Select all on this page",
      exact: true,
      includeHidden: true,
    }),
  ).not.toBeChecked();
  expect(cursors.at(-1)).toBe("second");
  await page
    .getByRole("button", { name: "Previous page", exact: true })
    .click();
  await expect(page.getByText("1–1 of 3", { exact: true })).toBeVisible();
  expect(cursors.at(-1)).toBe("");
});
