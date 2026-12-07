import { notFound, redirect } from "next/navigation";
import { AuthGate } from "@/features/auth/auth-gate";
import { settingsView } from "@/lib/workspace-routes";

export default async function SettingsPage({
  params,
  searchParams,
}: {
  params: Promise<{ section?: string[] }>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const { section } = await params;
  if (
    !settingsView(`/settings${section?.length ? `/${section.join("/")}` : ""}`)
  )
    notFound();
  if (section?.length === 1 && section[0] === "connections") {
    const retained = new URLSearchParams();
    for (const [key, value] of Object.entries(await searchParams)) {
      if (value === undefined) continue;
      for (const item of Array.isArray(value) ? value : [value])
        retained.append(key, item);
    }
    redirect(`/settings${retained.size ? `?${retained}` : ""}`);
  }
  return <AuthGate />;
}
