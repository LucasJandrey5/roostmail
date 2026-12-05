"use server";

import { cookies, headers } from "next/headers";
import { isLocale, localeCookie } from "./config";

export async function saveLocale(value: unknown) {
  if (!isLocale(value)) return false;
  // The browser Origin is also checked by Next.js Server Actions. It supplies
  // the actual browser scheme when development runs behind the local proxy.
  const origin = (await headers()).get("origin");
  const secure = origin?.startsWith("https://") ?? false;
  (await cookies()).set(localeCookie, value, {
    path: "/",
    sameSite: "lax",
    secure,
    maxAge: 60 * 60 * 24 * 365,
  });
  return true;
}
