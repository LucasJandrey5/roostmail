"use client";

import { useSyncExternalStore } from "react";

export type MailLayout = "rows" | "split";
const layoutPreference = "roostmail-mail-layout";
function readLayout(): MailLayout {
  const current = document.documentElement.dataset.mailLayout;
  if (current === "rows" || current === "split") return current;
  try {
    return localStorage.getItem(layoutPreference) === "split"
      ? "split"
      : "rows";
  } catch {
    return "rows";
  }
}
function subscribeLayout(changed: () => void) {
  function storage(event: StorageEvent) {
    if (event.key !== layoutPreference && event.key !== null) return;
    delete document.documentElement.dataset.mailLayout;
    changed();
  }
  window.addEventListener("storage", storage);
  window.addEventListener("mail-layout-change", changed);
  return () => {
    window.removeEventListener("storage", storage);
    window.removeEventListener("mail-layout-change", changed);
  };
}
export function changeLayout(value: MailLayout) {
  document.documentElement.dataset.mailLayout = value;
  try {
    localStorage.setItem(layoutPreference, value);
  } catch {
    // Keep the current session's choice when browser storage is unavailable.
  }
  window.dispatchEvent(new Event("mail-layout-change"));
}

export function useMailLayout() {
  return useSyncExternalStore<MailLayout>(
    subscribeLayout,
    readLayout,
    () => "rows",
  );
}
