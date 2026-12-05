"use client";
import { useEffect, useState, type ReactNode } from "react";
import { useLocale, useTranslations } from "next-intl";
import { APIError, leaveOnExpired } from "@/lib/api/auth";
import { clearDraftRecovery, readRecoveries } from "@/lib/draft-recovery";
import { Feedback } from "@/features/auth/auth-forms";
import { listDrafts, type DraftPage } from "./draft-api";
import styles from "../composer.module.css";

export function DraftList({
  owner,
  inbox,
  open,
  menu,
  refreshToken,
}: {
  menu?: ReactNode;
  refreshToken?: string | null;
  owner: string;
  inbox: string;
  open: (id: string) => void;
}) {
  const t = useTranslations("Drafts");
  const common = useTranslations("Common");
  const locale = useLocale();
  const [page, setPage] = useState<DraftPage>();
  const [local, setLocal] = useState<ReturnType<typeof readRecoveries>>([]);
  const [error, setError] = useState<APIError | null>(null);
  const [pending, setPending] = useState(false);
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    let active = true;
    listDrafts(owner, inbox)
      .then((value) => {
        if (active) {
          setPage(value);
          setLocal(readRecoveries(owner, inbox));
          setError(null);
        }
      })
      .catch((e) => {
        if (active) {
          const failure = leaveOnExpired(e);
          if ([401, 403, 404].includes(failure.status))
            clearDraftRecovery(owner, inbox);
          setPage(undefined);
          setLocal([]);
          setError(failure);
        }
      });
    return () => {
      active = false;
    };
  }, [owner, inbox, revision, refreshToken]);
  const rows = page
    ? [
        ...local
          .filter((row) => !page.items.some((item) => item.id === row.id))
          .map((row) => ({
            id: row.id,
            subject: row.content.subject,
            to_input: row.content.to_input,
            updated_at: row.updatedAt,
            state: "local",
          })),
        ...page.items,
      ]
    : [];
  return (
    <section className={styles.composer} aria-labelledby="draft-list-title">
      <div className={styles.draftListHeading}>
        {menu}
        <h2 id="draft-list-title" data-list-heading tabIndex={-1}>
          {t("title")}
        </h2>
      </div>
      <p>{t("privateHelp")}</p>
      <Feedback message={error} />
      {!page && !error && <p role="status">{common("loading")}</p>}
      {page && !rows.length && <p>{t("noDrafts")}</p>}
      <ul className={styles.drafts}>
        {rows.map((row) => (
          <li key={row.id}>
            <button type="button" onClick={() => open(row.id)}>
              <strong>{row.subject || t("noSubject")}</strong>
              <span>{row.to_input || t("noRecipients")}</span>
              <small>
                {row.state === "local"
                  ? t("localOnly")
                  : row.state === "submitted"
                    ? t("submission")
                    : new Intl.DateTimeFormat(locale, {
                        dateStyle: "short",
                        timeStyle: "short",
                      }).format(new Date(row.updated_at))}
              </small>
            </button>
          </li>
        ))}
      </ul>
      {page?.next_cursor && (
        <button
          type="button"
          className="secondary-button"
          disabled={pending}
          onClick={async () => {
            setPending(true);
            try {
              const next = await listDrafts(owner, inbox, page.next_cursor!);
              setPage({
                ...next,
                items: [
                  ...page.items,
                  ...next.items.filter(
                    (row) => !page.items.some((old) => old.id === row.id),
                  ),
                ],
              });
              setError(null);
            } catch (e) {
              const failure = leaveOnExpired(e);
              if ([401, 403, 404].includes(failure.status)) {
                clearDraftRecovery(owner, inbox);
                setPage(undefined);
                setLocal([]);
              }
              setError(failure);
            } finally {
              setPending(false);
            }
          }}
        >
          {t("loadMore")}
        </button>
      )}
      {error && (
        <button
          type="button"
          className="secondary-button"
          onClick={() => setRevision((value) => value + 1)}
        >
          {common("retry")}
        </button>
      )}
    </section>
  );
}
