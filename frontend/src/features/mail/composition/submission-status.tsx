"use client";

import { useEffect, useRef } from "react";
import { Check, CircleAlert, LoaderCircle, Paperclip } from "lucide-react";
import { useTranslations } from "next-intl";
import type { DraftContent } from "@/lib/draft-recovery";
import type { DraftSession } from "./draft-session";
import styles from "../composer.module.css";

type Outgoing = ReturnType<DraftSession["getSnapshot"]>["outgoing"];

export function SubmissionStatus({
  content,
  from,
  outgoing,
}: {
  content: DraftContent;
  from: string;
  outgoing: Outgoing;
}) {
  const t = useTranslations("Compose");
  const w = useTranslations("ComposerWindow");
  const region = useRef<HTMLElement>(null);
  const state = outgoing?.state ?? "submitting";
  const busy = ["submitting", "queued", "dispatching"].includes(state);
  const needsAttention = ["uncertain", "rejected"].includes(state);
  useEffect(() => {
    region.current?.focus({ preventScroll: true });
  }, []);
  return (
    <section
      ref={region}
      className={styles.submission}
      tabIndex={-1}
      aria-label={t("submission.title")}
      aria-busy={busy}
    >
      <div className={styles.submissionIcon} aria-hidden="true">
        {busy ? (
          <LoaderCircle size={28} className={styles.spinner} />
        ) : needsAttention ? (
          <CircleAlert size={28} />
        ) : (
          <Check size={28} />
        )}
      </div>
      <div role="status" className={styles.submissionMessage}>
        <h3>{t(`submission.${state}`)}</h3>
        <p>
          {t(
            outgoing?.error_code === "mail_attachment_unavailable"
              ? "attachmentUnavailable"
              : outgoing
                ? `states.${outgoing.state}`
                : "submission.sendingHelp",
          )}
        </p>
      </div>
      <dl className={styles.submissionSummary}>
        <div>
          <dt>{w("from")}</dt>
          <dd>{from}</dd>
        </div>
        <div>
          <dt>{t("to")}</dt>
          <dd>{content.to_input}</dd>
        </div>
        <div>
          <dt>{t("subject")}</dt>
          <dd>{content.subject || t("submission.noSubject")}</dd>
        </div>
        {!!content.attachment_ids?.length && (
          <div className={styles.submissionFiles}>
            <dt>
              <Paperclip size={16} aria-hidden="true" />
              <span className="visually-hidden">
                {t("submission.attachmentsLabel")}
              </span>
            </dt>
            <dd>
              {t("submission.attachments", {
                count: content.attachment_ids.length,
              })}
            </dd>
          </div>
        )}
      </dl>
    </section>
  );
}
