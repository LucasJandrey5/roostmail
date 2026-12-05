"use client";

import {
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
  useTransition,
} from "react";
import { Languages } from "lucide-react";
import { useRouter } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { saveLocale } from "@/i18n/actions";
import { localeCookie, locales } from "@/i18n/config";

const subscribe = () => () => {};

export function LanguageSwitcher({ compact = false }: { compact?: boolean }) {
  const locale = useLocale();
  const router = useRouter();
  const t = useTranslations("Language");
  const [pending, startTransition] = useTransition();
  const [failed, setFailed] = useState(false);
  const hydrated = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  const selectRef = useRef<HTMLSelectElement>(null);
  const restoreFocus = useRef(false);
  const refreshAfterSave = useRef(false);
  useEffect(() => {
    // Finish applying the Action response before refreshing a declined cookie;
    // refreshing inside that transition can replace the in-flight client tree.
    if (!pending && refreshAfterSave.current) {
      refreshAfterSave.current = false;
      router.refresh();
    }
    if (!pending && restoreFocus.current) {
      if (document.activeElement === document.body) selectRef.current?.focus();
      restoreFocus.current = false;
    }
  }, [pending, router]);

  return (
    <div
      className={`language-switcher ${compact ? "language-switcher-compact" : ""}`}
    >
      <label>
        <span>{t("label")}</span>
        {compact && (
          <Languages size={16} aria-hidden="true" className="language-icon" />
        )}
        <select
          ref={selectRef}
          value={locale}
          disabled={pending || !hydrated}
          aria-busy={pending}
          title={t("label")}
          onChange={(event) => {
            const next = event.target.value;
            restoreFocus.current =
              document.activeElement === event.currentTarget;
            setFailed(false);
            startTransition(async () => {
              try {
                const saved = await saveLocale(next);
                // Confirm that the browser accepted the preference, rather
                // than reporting success when cookies are blocked.
                const persisted = document.cookie
                  .split(";")
                  .some(
                    (cookie) =>
                      cookie.trim() ===
                      `${localeCookie}=${encodeURIComponent(next)}`,
                  );
                setFailed(!saved || !persisted);
                refreshAfterSave.current = !saved || !persisted;
              } catch {
                setFailed(true);
              }
            });
          }}
        >
          {locales.map((value) => (
            <option key={value} value={value} lang={value}>
              {value === "en" ? "English" : "Português (Brasil)"}
            </option>
          ))}
        </select>
      </label>
      {failed && <p role="alert">{t("saveFailed")}</p>}
      <span className="sr-only" aria-live="polite">
        {pending ? t("saving") : ""}
      </span>
    </div>
  );
}
