"use client";

import { useCallback, useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { AlertCircle, Clock3 } from "lucide-react";
import { type APIError } from "@/lib/api/auth";
import { loadCapture, type Folder } from "./api";
import { useResource } from "./use-resource";
import { useMessageDate } from "./use-message-date";
import styles from "./capture.module.css";

// Capture has its own bounded pages; canonical conversation/reader snapshots
// and their reading/organization actions are never applied to observations.
export function CaptureList({
  inbox,
  folder,
  revision,
  deny,
}: {
  inbox: string;
  folder: Folder;
  revision: number;
  deny: (error: APIError) => void;
}) {
  const t = useTranslations("Mail.capture");
  const date = useMessageDate();
  const [path, setPath] = useState<string[]>([""]);
  const cursor = path.at(-1) ?? "";
  const load = useCallback(
    (signal: AbortSignal) => loadCapture(inbox, folder, cursor, signal),
    [inbox, folder, cursor],
  );
  const page = useResource(`${inbox}:${folder}:${cursor}`, load);
  const refresh = page.refresh;
  useEffect(() => {
    if (revision && !cursor) void refresh();
  }, [revision, cursor, refresh]);
  useEffect(() => {
    if (cursor) return;
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") void refresh();
    }, 15000);
    return () => clearInterval(timer);
  }, [cursor, refresh]);
  useEffect(() => {
    if (page.error && [401, 403, 404].includes(page.error.status))
      deny(page.error);
  }, [page.error, deny]);
  if (page.loading || (page.data?.total === 0 && !cursor)) return null;
  if (page.error)
    return (
      <div className={styles.notice} role="status">
        <p>
          {t(
            page.error.code === "mail_cursor_stale" ? "changed" : "loadFailed",
          )}
        </p>
        <button
          className="secondary-button"
          onClick={() => {
            setPath([""]);
            page.reload();
          }}
        >
          {t("refresh")}
        </button>
      </div>
    );
  return (
    <section className={styles.section} aria-label={t("title")}>
      <h3>{t("titleCount", { count: page.data?.total ?? 0 })}</h3>
      <p className={styles.help}>{t("help")}</p>
      <ul className={styles.list}>
        {page.data?.items.map((item) => (
          <li key={item.id}>
            <details>
              <summary>
                {item.state === "pending" ? (
                  <Clock3 size={18} aria-hidden="true" />
                ) : (
                  <AlertCircle size={18} aria-hidden="true" />
                )}
                <span className={styles.identity}>
                  <strong>{item.subject || t("noSubject")}</strong>
                  <span>{item.from || t("noSender")}</span>
                </span>
                <span className={styles.state}>
                  {t(item.state)}
                  <time dateTime={item.occurred_at}>
                    {date(item.occurred_at)}
                  </time>
                </span>
              </summary>
              <p className={styles.reason}>
                {t(
                  item.state === "pending"
                    ? "pendingHelp"
                    : item.reason === "source_disappeared"
                      ? "disappeared"
                      : item.reason === "message_too_large"
                        ? "tooLarge"
                        : item.reason === "storage_unavailable"
                          ? "storage"
                          : item.reason.startsWith("mime_")
                            ? "invalid"
                            : "unavailableHelp",
                )}
              </p>
            </details>
          </li>
        ))}
      </ul>
      {(path.length > 1 || page.data?.next_cursor) && (
        <nav className={styles.pages} aria-label={t("pages")}>
          <button
            className="secondary-button"
            disabled={path.length === 1}
            onClick={() => setPath((p) => p.slice(0, -1))}
          >
            {t("previous")}
          </button>
          <button
            className="secondary-button"
            disabled={!page.data?.next_cursor}
            onClick={() => {
              if (page.data?.next_cursor)
                setPath((p) => [...p, page.data!.next_cursor!]);
            }}
          >
            {t("next")}
          </button>
        </nav>
      )}
    </section>
  );
}
