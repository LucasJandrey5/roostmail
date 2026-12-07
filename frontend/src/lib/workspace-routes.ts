export const settingsRoutes = {
  inboxes: "/settings",
  team: "/settings/team",
  audit: "/settings/audit",
  account: "/settings/account",
  providers: "/settings/connections",
} as const;

export type SettingsView = keyof typeof settingsRoutes;

export function settingsView(pathname: string): SettingsView | undefined {
  if (pathname === "/settings/hostinger/add-mailbox") return "inboxes";
  return (Object.keys(settingsRoutes) as SettingsView[]).find(
    (view) => settingsRoutes[view] === pathname,
  );
}

export function legacySettingsRoute(value: string | undefined) {
  const view = value === "resend" ? "providers" : value;
  return Object.entries(settingsRoutes).find(([key]) => key === view)?.[1];
}
