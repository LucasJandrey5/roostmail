import { notFound } from "next/navigation";
import { AuthGate } from "@/features/auth/auth-gate";
import { settingsView } from "@/lib/workspace-routes";

export default async function SettingsPage({
  params,
}: {
  params: Promise<{ section?: string[] }>;
}) {
  const { section } = await params;
  if (
    !settingsView(`/settings${section?.length ? `/${section.join("/")}` : ""}`)
  )
    notFound();
  return <AuthGate />;
}
