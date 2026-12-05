"use client";

import { createContext, useContext, useEffect, useRef, useState } from "react";
import { Star } from "lucide-react";
import { useTranslations } from "next-intl";
import { leaveOnExpired, type APIError } from "@/lib/api/auth";
import { setFavorite, type FavoriteResult } from "./api";
import styles from "./favorites.module.css";

export const FavoriteContext = createContext<{
  canChange: boolean;
  messages: Record<string, boolean>;
  saved: (result: FavoriteResult) => void;
  deny: (error: APIError) => void;
} | null>(null);

export function FavoriteButton({
  inbox,
  thread,
  live = false,
  message,
  marked,
  subject,
}: {
  inbox: string;
  thread: string;
  live?: boolean;
  message: string;
  marked: boolean;
  subject: string;
}) {
  const t = useTranslations("Mail.favorites");
  const context = useContext(FavoriteContext);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  const selected = live ? marked : (context?.messages[message] ?? marked);
  const label = t(selected ? "remove" : "add", { subject });
  async function save() {
    if (!context?.canChange || controller.current) return;
    const active = new AbortController();
    controller.current = active;
    setPending(true);
    setFailed(false);
    const currentSelection = window.location.pathname + window.location.search;
    try {
      const result = await setFavorite(
        inbox,
        thread,
        message,
        !selected,
        active.signal,
        () =>
          window.location.pathname + window.location.search ===
          currentSelection,
      );
      if (!active.signal.aborted) context.saved(result);
    } catch (failure) {
      if (active.signal.aborted) return;
      const error = leaveOnExpired(failure);
      if ([401, 403, 404].includes(error.status)) context.deny(error);
      else setFailed(true);
    } finally {
      if (!active.signal.aborted) {
        controller.current = null;
        setPending(false);
      }
    }
  }
  if (!context?.canChange)
    return selected ? (
      <span
        className={styles.indicator}
        role="img"
        aria-label={t("marked")}
        title={t("marked")}
      >
        <Star size={16} fill="currentColor" aria-hidden="true" />
      </span>
    ) : null;
  return (
    <span className={styles.control}>
      <button
        type="button"
        className={styles.button}
        aria-label={label}
        title={label}
        aria-pressed={selected}
        aria-busy={pending}
        disabled={pending}
        onClick={save}
      >
        <Star
          size={16}
          fill={selected ? "currentColor" : "none"}
          aria-hidden="true"
        />
      </button>
      {failed && (
        <span role="alert" className={styles.error}>
          {t("failed")}
        </span>
      )}
    </span>
  );
}
