"use client";

import { useEffect, useRef, useState } from "react";
import { Archive, Inbox, Trash2 } from "lucide-react";
import { useTranslations } from "next-intl";
import { leaveOnExpired, type APIError } from "@/lib/api/auth";
import { savePlacement, type PlacementResult } from "./api";
import styles from "./mail.module.css";

export function PlacementButton({
  inbox,
  threads,
  folder,
  selected = false,
  saved,
  deny,
}: {
  inbox: string;
  threads: string[];
  folder: "inbox" | "archive" | "trash";
  selected?: boolean;
  saved: (result: PlacementResult) => void;
  deny: (error: APIError) => void;
}) {
  const t = useTranslations("Mail.placement");
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const request = useRef<AbortController | null>(null);
  useEffect(() => {
    return () => {
      request.current?.abort();
      request.current = null;
    };
  }, []);
  const label = t(
    folder === "trash"
      ? selected
        ? "deleteSelected"
        : "delete"
      : folder === "archive"
        ? selected
          ? "archiveSelected"
          : "archive"
        : selected
          ? "restoreSelected"
          : "restore",
  );
  const Icon =
    folder === "trash" ? Trash2 : folder === "archive" ? Archive : Inbox;
  async function save() {
    if (request.current) return;
    const controller = new AbortController();
    request.current = controller;
    setPending(true);
    setFailed(false);
    const location = window.location.pathname + window.location.search;
    const current = () =>
      window.location.pathname + window.location.search === location;
    try {
      const result = await savePlacement(
        inbox,
        { folder, thread_ids: threads },
        controller.signal,
        current,
      );
      if (!controller.signal.aborted && current()) saved(result);
    } catch (error) {
      if (controller.signal.aborted || !current()) return;
      const failure = leaveOnExpired(error);
      if ([401, 403, 404].includes(failure.status)) deny(failure);
      else setFailed(true);
    } finally {
      if (request.current === controller) {
        request.current = null;
        setPending(false);
      }
    }
  }
  return (
    <>
      <button
        type="button"
        className={styles.toolbarButton}
        aria-label={label}
        title={label}
        disabled={pending}
        aria-busy={pending}
        onClick={save}
      >
        <Icon size={18} aria-hidden="true" />
      </button>
      {pending && (
        <span className={styles.readFeedback} role="status">
          {t("saving")}
        </span>
      )}
      {failed && (
        <span className={styles.readFeedback} role="alert">
          {t("failed")}{" "}
          <button className="text-button" onClick={save}>
            {t("retry")}
          </button>
        </span>
      )}
    </>
  );
}
