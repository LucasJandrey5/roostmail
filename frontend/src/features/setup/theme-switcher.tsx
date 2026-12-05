"use client";

import { useTranslations } from "next-intl";

import { useSyncExternalStore } from "react";
import { Moon, Sun } from "lucide-react";
import { THEME_STORAGE_KEY } from "@/lib/theme";
import styles from "./theme-switcher.module.css";

function getTheme() {
  return (
    document.documentElement.dataset.theme ??
    (window.matchMedia("(prefers-color-scheme: dark)").matches
      ? "dark"
      : "light")
  );
}

function subscribe(onChange: () => void) {
  const media = window.matchMedia("(prefers-color-scheme: dark)");
  const onStorage = (event: StorageEvent) => {
    if (event.key !== THEME_STORAGE_KEY && event.key !== null) return;
    if (event.newValue === "light" || event.newValue === "dark") {
      document.documentElement.dataset.theme = event.newValue;
    } else {
      delete document.documentElement.dataset.theme;
    }
    onChange();
  };

  media.addEventListener("change", onChange);
  window.addEventListener("themechange", onChange);
  window.addEventListener("storage", onStorage);
  return () => {
    media.removeEventListener("change", onChange);
    window.removeEventListener("themechange", onChange);
    window.removeEventListener("storage", onStorage);
  };
}

function setTheme(theme: "light" | "dark") {
  document.documentElement.dataset.theme = theme;
  try {
    localStorage.setItem(THEME_STORAGE_KEY, theme);
  } catch {
    // Theme switching still works when browser storage is unavailable.
  }
  window.dispatchEvent(new Event("themechange"));
}

export function ThemeSwitcher({
  variant = "segments",
}: {
  variant?: "segments" | "slider";
}) {
  const t = useTranslations();
  const theme = useSyncExternalStore(subscribe, getTheme, () => null);

  if (variant === "slider") {
    return (
      <div className={styles.appearance}>
        <span className={styles.label}>
          {t("Common.appearance")}
          <span className={styles.mode} aria-hidden="true">
            {t(theme === "dark" ? "Common.darkTheme" : "Common.lightTheme")}
          </span>
        </span>
        <button
          type="button"
          className={styles.slider}
          role="switch"
          aria-label={t("Common.darkTheme")}
          aria-checked={theme === "dark"}
          disabled={theme === null}
          onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
        >
          <Sun className={styles.trackSun} size={16} aria-hidden="true" />
          <Moon className={styles.trackMoon} size={16} aria-hidden="true" />
          <span className={styles.thumb} aria-hidden="true">
            <Sun className={styles.sun} size={18} />
            <Moon className={styles.moon} size={18} />
          </span>
        </button>
      </div>
    );
  }

  return (
    <div
      className="theme-switcher"
      role="group"
      aria-label={t("Common.appearance")}
    >
      <button
        className="theme-button"
        aria-label={t("Common.lightTheme")}
        title={t("Common.lightTheme")}
        aria-pressed={theme === "light"}
        onClick={() => setTheme("light")}
      >
        <Sun size={15} aria-hidden="true" />
        <span>{t("Common.light")}</span>
      </button>
      <button
        className="theme-button"
        aria-label={t("Common.darkTheme")}
        title={t("Common.darkTheme")}
        aria-pressed={theme === "dark"}
        onClick={() => setTheme("dark")}
      >
        <Moon size={15} aria-hidden="true" />
        <span>{t("Common.dark")}</span>
      </button>
    </div>
  );
}
