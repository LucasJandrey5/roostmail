import { test, expect, type Page } from "@playwright/test";
import en from "../messages/en.json";
import pt from "../messages/pt-BR.json";

const cid = "10000000-0000-4000-8000-000000000001",
  did = "20000000-0000-4000-8000-000000000001";
const cid2 = "10000000-0000-4000-8000-000000000002",
  did2 = "20000000-0000-4000-8000-000000000002";
const hostCID = "10000000-0000-4000-8000-000000000003",
  sourceID = "30000000-0000-4000-8000-000000000001";
const created = "2026-12-03T12:00:00Z";
const empty = {
  enabled: false,
  local_part: "",
  from_address: "",
  connection_name: "",
  domain_name: "",
  version: 1,
  ready: false,
  error_code: "notification_disabled",
};

async function fixture(
  page: Page,
  {
    member = false,
    emptyConnections = false,
    noDomains = false,
    failLoad = false,
    conflict = false,
    unavailable = false,
    hostinger = false,
    noMailboxes = false,
    failMailboxes = false,
  } = {},
) {
  let saved = { ...empty } as typeof empty & {
    connection_id?: string;
    domain_id?: string;
    source_id?: string;
  };
  if (unavailable)
    saved = {
      ...saved,
      enabled: true,
      connection_id: cid,
      domain_id: did,
      local_part: "security",
      from_address: "security@example.test",
      connection_name: "Primary account",
      domain_name: "example.test",
      error_code: "provider_disconnected",
    };
  let writes = 0,
    reads = 0;
  await page.route("**/api/v1/**", async (route) => {
    const r = route.request(),
      url = new URL(r.url()),
      path = url.pathname;
    const json = (data: unknown, status = 200) =>
      route.fulfill({ json: data, status });
    if (path.endsWith("/auth/context"))
      return json({
        initialized: true,
        user: {
          id: cid,
          name: "Fixture administrator",
          email: "admin@example.test",
          role: member ? "member" : "admin",
          active: true,
          created_at: created,
        },
        csrf_token: "fixture-csrf",
        mfa: {
          required: false,
          enrolled: false,
          state: "ready",
          recovery_codes_remaining: 0,
        },
      });
    if (path.endsWith("/auth/mfa"))
      return json({
        required: false,
        enrolled: false,
        state: "ready",
        recovery_codes_remaining: 0,
      });
    if (path.endsWith("/notification-sender")) {
      if (r.method() === "GET") {
        reads++;
        if (failLoad) {
          return json(
            { code: "provider_unavailable", message: "Unavailable" },
            503,
          );
        }
        return json(saved);
      }
      writes++;
      expect(r.headers()["x-csrf-token"]).toBe("fixture-csrf");
      const data = r.postDataJSON();
      expect(Object.keys(data).sort()).toEqual(
        "source_id" in data
          ? ["connection_id", "enabled", "password", "source_id", "version"]
          : [
              "connection_id",
              "domain_id",
              "enabled",
              "local_part",
              "password",
              "version",
            ],
      );
      if (data.password !== "Fixture current passphrase")
        return json({ code: "invalid_password", message: "Incorrect" }, 400);
      if (conflict) {
        conflict = false;
        saved = { ...saved, version: saved.version + 1 };
        return json(
          { code: "notification_settings_changed", message: "Changed" },
          409,
        );
      }
      expect(data.version).toBe(saved.version);
      saved = {
        ...saved,
        enabled: data.enabled,
        ready: data.enabled,
        version: saved.version + 1,
        error_code: data.enabled ? "" : "notification_disabled",
        ...(data.enabled
          ? {
              connection_id: data.connection_id,
              domain_id: data.domain_id,
              source_id: data.source_id,
              local_part: data.local_part,
              domain_name: "example.test",
              connection_name: "Primary account",
              from_address: data.source_id
                ? "support@example.test"
                : `${data.local_part}@example.test`,
            }
          : {}),
      };
      return json(saved);
    }
    if (path.endsWith("/connections"))
      return json({
        configured: true,
        items: emptyConnections
          ? []
          : [cid, cid2, ...(hostinger ? [hostCID] : [])].map((id, index) => ({
              id,
              name:
                id === hostCID
                  ? "Hostinger account"
                  : index
                    ? "Other account"
                    : "Primary account",
              provider: id === hostCID ? "hostinger" : "resend",
              generation: 1,
              status: unavailable && index === 0 ? "disconnected" : "connected",
              inbox_status: "available",
              fingerprint: "fixture",
              error_code: "",
              created_at: created,
            })),
      });
    if (path.endsWith("/notification-mailboxes")) {
      expect(path).toContain(hostCID);
      if (failMailboxes) {
        failMailboxes = false;
        return json(
          { code: "provider_unavailable", message: "Unavailable" },
          503,
        );
      }
      return json({
        items: noMailboxes
          ? []
          : [{ source_id: sourceID, address: "support@example.test" }],
      });
    }
    if (path.endsWith("/sender-domains")) {
      expect(path).not.toContain(hostCID);
      const other = path.includes(cid2),
        id = other ? did2 : did;
      return json({
        items: noDomains
          ? []
          : [
              {
                id,
                connection_id: other ? cid2 : cid,
                provider_id: id,
                name: other ? "other.test" : "example.test",
                region: "sa-east-1",
                lifecycle: "active",
                error_code: "",
                synced_at: created,
                snapshot: {
                  id,
                  name: other ? "other.test" : "example.test",
                  status: "verified",
                  region: "sa-east-1",
                  capabilities: { sending: "enabled", receiving: "disabled" },
                  records: [],
                  open_tracking: false,
                  click_tracking: false,
                },
              },
            ],
      });
    }
    return json({ items: [] });
  });
  return {
    writes: () => writes,
    reads: () => reads,
    recoverLoad: () => {
      failLoad = false;
    },
  };
}

async function start(page: Page, mobile: boolean) {
  const locale = mobile ? "pt-BR" : "en";
  await page.context().addCookies([
    {
      name: "roostmail-locale",
      value: locale,
      url: process.env.APP_URL ?? "http://localhost:3100",
    },
  ]);
  await page.emulateMedia({
    colorScheme: mobile ? "dark" : "light",
    reducedMotion: "reduce",
  });
  await page.goto("/?settings=account");
  return mobile ? pt : en;
}
async function capture(page: Page, name: string, mobile: boolean) {
  await page.evaluate(async () => {
    window.scrollTo({ top: 0, behavior: "instant" });
    await new Promise<void>((r) =>
      requestAnimationFrame(() => requestAnimationFrame(() => r())),
    );
  });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: test
      .info()
      .outputPath(`${name}-${mobile ? "mobile" : "desktop"}.png`),
    fullPage: true,
  });
}

test("administrator configures a saved sender, confirms, cancels and disables notices", async ({
  page,
  isMobile,
}) => {
  const f = await fixture(page),
    m = await start(page, isMobile),
    t = m.Notifications;
  const panel = page.getByRole("region", { name: t.title, exact: true });
  await expect(panel.getByText(t.disabled, { exact: true })).toBeVisible();
  await expect(panel.locator("input")).toHaveCount(0);
  await capture(page, "overview", isMobile);
  await panel.getByRole("button", { name: t.configure, exact: true }).click();
  await expect(panel.getByLabel(t.connection, { exact: true })).toBeFocused();
  await panel.getByLabel(t.connection, { exact: true }).selectOption(cid);
  const domain = panel.getByLabel(t.domain, { exact: true });
  await expect(domain).toBeEnabled();
  await domain.focus();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(domain).toHaveValue(did);
  const name = panel.getByLabel(t.name, { exact: true });
  await name.fill("security..team");
  await panel.getByRole("button", { name: t.review, exact: true }).click();
  await expect(name).toHaveAttribute("aria-invalid", "true");
  await expect(name).toHaveAccessibleDescription(
    m.Errors.notification_sender_invalid,
  );
  await expect(panel.getByRole("alert")).toBeFocused();
  await capture(page, "address-error", isMobile);
  await panel.getByLabel(t.name, { exact: true }).fill("security");
  await expect(name).toHaveAttribute("aria-invalid", "false");
  await expect(panel.getByRole("alert")).toHaveCount(0);
  await expect(panel.locator("output")).toHaveText("security@example.test");
  await capture(page, "preview", isMobile);
  await panel.getByRole("button", { name: t.review, exact: true }).click();
  await expect(panel.getByLabel(t.password, { exact: true })).toBeFocused();
  await capture(page, "review", isMobile);
  await panel
    .getByLabel(t.password, { exact: true })
    .fill("discarded password");
  await panel
    .getByRole("button", { name: m.Common.cancel, exact: true })
    .click();
  await expect(
    panel.getByRole("button", { name: t.review, exact: true }),
  ).toBeFocused();
  await expect(panel.getByLabel(t.password, { exact: true })).toHaveCount(0);
  await panel.getByRole("button", { name: t.review, exact: true }).click();
  await panel.getByRole("button", { name: t.save, exact: true }).click();
  await expect(panel.getByLabel(t.password, { exact: true })).toBeFocused();
  expect(f.writes()).toBe(0);
  await panel.getByLabel(t.password, { exact: true }).fill("wrong");
  await panel.getByRole("button", { name: t.save, exact: true }).click();
  await expect(panel.getByRole("alert")).toHaveText(m.Errors.invalid_password);
  await expect(panel.getByRole("alert")).toBeFocused();
  await capture(page, "error", isMobile);
  await panel
    .getByLabel(t.password, { exact: true })
    .fill("Fixture current passphrase");
  await panel.getByRole("button", { name: t.save, exact: true }).click();
  await expect(panel.getByText(t.saved, { exact: true })).toBeFocused();
  await expect(panel.getByText(t.enabled, { exact: true })).toBeVisible();
  await expect(panel.locator("input")).toHaveCount(0);
  await capture(page, "saved", isMobile);
  await panel.getByRole("button", { name: t.disable, exact: true }).click();
  await expect(panel.getByLabel(t.password, { exact: true })).toBeFocused();
  await capture(page, "disable", isMobile);
  await panel
    .getByRole("button", { name: m.Common.cancel, exact: true })
    .click();
  await expect(
    panel.getByRole("button", { name: t.disable, exact: true }),
  ).toBeFocused();
  await panel.getByRole("button", { name: t.disable, exact: true }).click();
  await panel
    .getByLabel(t.password, { exact: true })
    .fill("Fixture current passphrase");
  await panel.getByRole("button", { name: t.disable, exact: true }).click();
  await expect(panel.getByText(t.disabledSaved, { exact: true })).toBeFocused();
  expect(f.writes()).toBe(3);
  await page.setViewportSize({ width: isMobile ? 320 : 720, height: 900 });
  await capture(page, "reflow", isMobile);
});

test("sender loading retries and an empty connection list has a recovery action", async ({
  page,
  isMobile,
}) => {
  const f = await fixture(page, { failLoad: true, emptyConnections: true });
  const m = await start(page, isMobile),
    t = m.Notifications;
  const panel = page.getByRole("region", { name: t.title, exact: true });
  await expect(panel.getByRole("alert")).toBeVisible();
  f.recoverLoad();
  await panel
    .getByRole("button", { name: m.Common.retry, exact: true })
    .click();
  await panel.getByRole("button", { name: t.configure, exact: true }).click();
  await expect(panel.getByText(t.noConnections, { exact: true })).toBeVisible();
  await capture(page, "empty", isMobile);
  await panel
    .getByRole("button", { name: t.manageConnections, exact: true })
    .click();
  await expect(page).toHaveURL(/\/settings(?:\?|$)/);
});

test("domains remain scoped to their connection and stale settings require reload", async ({
  page,
  isMobile,
}) => {
  const f = await fixture(page, { conflict: true });
  const m = await start(page, isMobile),
    t = m.Notifications;
  const panel = page.getByRole("region", { name: t.title, exact: true });
  await panel.getByRole("button", { name: t.configure, exact: true }).click();
  await panel.getByLabel(t.connection, { exact: true }).selectOption(cid);
  await panel.getByLabel(t.domain, { exact: true }).selectOption(did);
  await panel.getByLabel(t.name, { exact: true }).fill("alerts");
  await panel.getByLabel(t.connection, { exact: true }).selectOption(cid2);
  await expect(panel.getByLabel(t.domain, { exact: true })).toHaveValue("");
  await expect(
    panel
      .getByLabel(t.domain, { exact: true })
      .getByRole("option", { name: "other.test", exact: true }),
  ).toHaveCount(1);
  await expect(panel.locator("output")).toHaveCount(0);
  await panel.getByLabel(t.connection, { exact: true }).selectOption(cid);
  await panel.getByLabel(t.domain, { exact: true }).selectOption(did);
  await panel.getByRole("button", { name: t.review, exact: true }).click();
  await panel
    .getByLabel(t.password, { exact: true })
    .fill("Fixture current passphrase");
  await panel.getByRole("button", { name: t.save, exact: true }).click();
  await expect(panel.getByRole("alert")).toHaveText(
    m.Errors.notification_settings_changed,
  );
  await capture(page, "conflict", isMobile);
  const beforeReload = f.reads();
  await panel.getByRole("button", { name: t.reload, exact: true }).click();
  await expect(
    panel.getByRole("button", { name: t.configure, exact: true }),
  ).toBeVisible();
  expect(f.reads()).toBeGreaterThan(beforeReload);
  await expect(panel.locator("input")).toHaveCount(0);
});

test("unverified domains cannot be selected and members never request sender settings", async ({
  page,
  isMobile,
}) => {
  await fixture(page, { noDomains: true });
  const m = await start(page, isMobile),
    t = m.Notifications;
  const panel = page.getByRole("region", { name: t.title, exact: true });
  await panel.getByRole("button", { name: t.configure, exact: true }).click();
  await panel.getByLabel(t.connection, { exact: true }).selectOption(cid);
  await expect(panel.getByText(t.noDomains, { exact: true })).toBeVisible();
  await expect(
    panel.getByRole("button", { name: t.review, exact: true }),
  ).toBeDisabled();
  await page.unrouteAll({ behavior: "wait" });
  const f = await fixture(page, { member: true });
  await page.reload();
  await expect(
    page.getByRole("heading", { name: m.Account.title, exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: t.title, exact: true }),
  ).toHaveCount(0);
  expect(f.reads()).toBe(0);
});

test("an unavailable sender requires selecting a connected account", async ({
  page,
  isMobile,
}) => {
  await fixture(page, { unavailable: true });
  const m = await start(page, isMobile),
    t = m.Notifications;
  const panel = page.getByRole("region", { name: t.title, exact: true });
  await expect(panel.getByText(t.unavailable, { exact: true })).toBeVisible();
  await capture(page, "unavailable", isMobile);
  await panel.getByRole("button", { name: t.change, exact: true }).click();
  await expect(panel.getByLabel(t.connection, { exact: true })).toHaveValue("");
  await expect(
    panel.getByRole("button", { name: t.review, exact: true }),
  ).toBeDisabled();
});

test("system notices use an existing Hostinger mailbox without a Resend domain", async ({
  page,
  isMobile,
}) => {
  const f = await fixture(page, { hostinger: true, failMailboxes: true });
  const m = await start(page, isMobile),
    t = m.Notifications;
  const panel = page.getByRole("region", { name: t.title, exact: true });
  await panel.getByRole("button", { name: t.configure, exact: true }).click();
  await panel.getByLabel(t.connection, { exact: true }).selectOption(hostCID);
  await expect(panel.getByRole("alert")).toHaveText(
    m.Errors.provider_unavailable,
  );
  await panel
    .getByRole("button", { name: m.Common.retry, exact: true })
    .click();
  const mailbox = panel.getByLabel(t.mailbox, { exact: true });
  await expect(mailbox).toBeEnabled();
  await mailbox.selectOption(sourceID);
  await expect(panel.getByLabel(t.domain, { exact: true })).toHaveCount(0);
  await expect(panel.getByLabel(t.name, { exact: true })).toHaveCount(0);
  await expect(panel.locator("output")).toHaveText("support@example.test");
  // Switching connections cannot retain another connector's sender identity.
  await panel.getByLabel(t.connection, { exact: true }).selectOption(cid);
  await expect(panel.locator("output")).toHaveCount(0);
  await panel.getByLabel(t.connection, { exact: true }).selectOption(hostCID);
  await expect(mailbox).toBeEnabled();
  await expect(mailbox).toHaveValue("");
  await mailbox.selectOption(sourceID);
  await capture(page, "hostinger-sender", isMobile);
  await panel.getByRole("button", { name: t.review, exact: true }).click();
  await expect(panel.getByLabel(t.password, { exact: true })).toBeFocused();
  expect(f.writes()).toBe(0);
  await panel
    .getByLabel(t.password, { exact: true })
    .fill("Fixture current passphrase");
  await panel.getByRole("button", { name: t.save, exact: true }).click();
  await expect(panel.getByText(t.saved, { exact: true })).toBeFocused();
  await expect(
    panel.getByText("support@example.test", { exact: true }),
  ).toBeVisible();
  await panel.getByRole("button", { name: t.change, exact: true }).click();
  await expect(mailbox).toHaveValue(sourceID);
  await panel
    .getByRole("button", { name: m.Common.cancel, exact: true })
    .click();
  expect(f.writes()).toBe(1);
});

test("a connection without eligible sender mailboxes cannot be saved", async ({
  page,
  isMobile,
}) => {
  const f = await fixture(page, { hostinger: true, noMailboxes: true });
  const m = await start(page, isMobile),
    t = m.Notifications;
  const panel = page.getByRole("region", { name: t.title, exact: true });
  await panel.getByRole("button", { name: t.configure, exact: true }).click();
  await panel.getByLabel(t.connection, { exact: true }).selectOption(hostCID);
  await expect(panel.getByText(t.noMailboxes, { exact: true })).toBeVisible();
  await expect(
    panel.getByRole("button", { name: t.review, exact: true }),
  ).toBeDisabled();
  await panel
    .getByRole("button", { name: m.Common.cancel, exact: true })
    .click();
  expect(f.writes()).toBe(0);
});
