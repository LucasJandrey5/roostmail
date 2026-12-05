import { AuthGate } from "@/features/auth/auth-gate";
import { redirect } from "next/navigation";
import { legacySettingsRoute } from "@/lib/workspace-routes";

export default async function Home({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const query = await searchParams;
  const setting = Array.isArray(query.settings)
    ? query.settings[0]
    : query.settings;
  const destination = legacySettingsRoute(setting);
  if (destination) {
    const retained = new URLSearchParams();
    for (const [key, value] of Object.entries(query)) {
      if (key === "settings" || key === "view" || value === undefined) continue;
      for (const item of Array.isArray(value) ? value : [value])
        retained.append(key, item);
    }
    redirect(`${destination}${retained.size ? `?${retained}` : ""}`);
  }
  return <AuthGate />;
}
