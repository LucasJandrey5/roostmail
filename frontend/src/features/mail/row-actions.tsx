"use client";

import { useEffect, useRef, useState } from "react";
import { Archive, Inbox, Mail, MailOpen, Trash2 } from "lucide-react";
import { useTranslations } from "next-intl";
import { leaveOnExpired, type APIError } from "@/lib/api/auth";
import { savePlacement, type PlacementResult, type Thread } from "./api";
import styles from "./mail.module.css";

type Action = "trash" | "archive" | "inbox" | "read";

export function RowActions({
  inbox,
  thread,
  canOrganize,
  canRead,
  readPending,
  read,
  saved,
  deny,
  started,
  failed,
}: {
  inbox: string;
  thread: Thread;
  canOrganize: boolean;
  canRead: boolean;
  readPending: boolean;
  read: (id: string, isRead: boolean) => Promise<void>;
  saved: (result: PlacementResult, restoreRowFocus?: boolean) => void;
  deny: (error: APIError) => void;
  started: () => void;
  failed: (subject: string, retry: () => void) => void;
}) {
  const t = useTranslations("Mail");
  const [pending, setPending] = useState(false);
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), []);
  const subject = thread.subject || t("noSubject");
  const busy = pending || readPending;
  async function save(action: Action) {
    if (request.current || busy) return;
    const controller = new AbortController();
    request.current = controller;
    const restoreRowFocus =
      !!document.activeElement?.closest("[data-thread-row]");
    setPending(true);
    started();
    const location = window.location.pathname + window.location.search;
    const current = () =>
      window.location.pathname + window.location.search === location;
    try {
      if (action === "read") {
        await read(thread.id, thread.has_unread);
      } else {
        const result = await savePlacement(
          inbox,
          { folder: action, thread_ids: [thread.id] },
          controller.signal,
          current,
        );
        if (!controller.signal.aborted && current())
          saved(result, restoreRowFocus);
      }
    } catch (error) {
      if (controller.signal.aborted || !current()) return;
      const failure = leaveOnExpired(error);
      if ([401, 403, 404].includes(failure.status)) deny(failure);
      else failed(subject, () => void save(action));
    } finally {
      if (request.current === controller) {
        request.current = null;
        if (!controller.signal.aborted) setPending(false);
      }
    }
  }
  const placement = thread.folder === "inbox" ? "archive" : "inbox";
  const PlacementIcon = placement === "archive" ? Archive : Inbox;
  const ReadingIcon = thread.has_unread ? MailOpen : Mail;
  const readingLabel = t(
    thread.has_unread ? "readActions.rowRead" : "readActions.rowUnread",
    { subject },
  );
  const placementLabel = t(
    placement === "archive" ? "placement.archive" : "placement.restore",
  );
  return (
    <div
      className={styles.rowActions}
      role="group"
      aria-label={t("rowActions", { subject })}
      aria-busy={pending}
      data-pending={pending}
    >
      {canOrganize && thread.folder !== "trash" && (
        <button
          type="button"
          className={styles.toolbarButton}
          aria-label={t("placement.delete")}
          title={t("placement.delete")}
          aria-disabled={busy}
          onClick={() => void save("trash")}
        >
          <Trash2 size={18} aria-hidden="true" />
        </button>
      )}
      {canOrganize && thread.folder !== "spam" && (
        <button
          type="button"
          className={styles.toolbarButton}
          aria-label={placementLabel}
          title={placementLabel}
          aria-disabled={busy}
          onClick={() => void save(placement)}
        >
          <PlacementIcon size={18} aria-hidden="true" />
        </button>
      )}
      {canRead && (
        <button
          type="button"
          className={styles.toolbarButton}
          aria-label={readingLabel}
          title={readingLabel}
          aria-disabled={busy}
          onClick={() => void save("read")}
        >
          <ReadingIcon size={18} aria-hidden="true" />
        </button>
      )}
      {pending && (
        <span className="sr-only" role="status">
          {t("loading")}
        </span>
      )}
    </div>
  );
}
