"use client";
import { useState, type ReactNode } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import {
  Activity,
  ChevronDown,
  CircleCheck,
  CircleAlert,
  CircleHelp,
  CircleX,
  Clock3,
  Inbox,
  Mail,
  Pause,
  RefreshCw,
} from "lucide-react";
import type { ConnectionTab } from "./saved-connection";
import { useFormatter, useNow, useTranslations } from "next-intl";
import { useHostingerSummary } from "./use-hostinger-summary";
import { useErrorMessage } from "@/i18n/api-errors";
import { Feedback } from "@/features/auth/auth-forms";
import type { operations } from "@/lib/api/schema";
import styles from "./providers.module.css";
type Summary =
  operations["getHostingerConnectionStatus"]["responses"][200]["content"]["application/json"];
export function HostingerConnection({
  id,
  tab,
  panelPrefix,
}: {
  id: string;
  tab: ConnectionTab;
  panelPrefix: string;
}) {
  const searchParams = useSearchParams();
  function inboxHref(inboxId: string) {
    const query = new URLSearchParams(searchParams.toString());
    query.set("connection", id);
    query.set("inbox", inboxId);
    return `/settings?${query}`;
  }
  const t = useTranslations("Hostinger");
  const stages = useTranslations("MailPipeline");
  const connections = useTranslations("Connections");
  const stageTitle = (value: string) => {
    const state =
      (
        [
          "pending",
          "running",
          "complete",
          "ready",
          "delayed",
          "paused",
          "failed",
          "not_implemented",
        ] as const
      ).find((s) => s === value) ?? "failed";
    return stages(`states.${state}`);
  };
  const { data, error, refreshedAt } = useHostingerSummary(id);
  const format = useFormatter();
  const panelProps = (value: "mailboxes" | "diagnostics") => ({
    id: `${panelPrefix}-${value}`,
    role: "tabpanel" as const,
    "aria-labelledby": `${panelPrefix}-${value}-tab`,
    hidden: tab !== value,
    tabIndex: 0,
    className: styles.tabPanel,
  });
  return (
    <>
      <Feedback message={error} />
      {error && data && refreshedAt && (
        <p className={styles.supporting} role="status">
          {t("staleStatus", {
            time: format.dateTime(refreshedAt, { timeStyle: "short" }),
          })}
        </p>
      )}
      <p
        className="visually-hidden"
        role="status"
        aria-live="polite"
        aria-atomic="true"
      >
        {data?.mailboxes
          .map((box) =>
            t("statusAnnouncement", {
              address: box.address,
              history: box.progress
                ? t(`phases.${box.progress.phase}`)
                : stageTitle(box.history),
              receiving: stageTitle(box.receiving),
              sending: stageTitle(box.sending),
            }),
          )
          .join(" ")}
      </p>
      {data?.issues.map((issue) => (
        <p className={styles.connectionError} role="alert" key={issue.address}>
          {t("conflict", { address: issue.address })}
        </p>
      ))}
      <section {...panelProps("mailboxes")}>
        <div className={styles.panelHeading}>
          <h3 className={styles.sectionHeading}>
            <Inbox aria-hidden="true" />
            {connections("mailboxes")}
          </h3>
          {data && (
            <span className={styles.supporting}>
              {connections("mailboxCount", { count: data.mailboxes.length })}
            </span>
          )}
        </div>
        <section
          className={styles.mailboxGuide}
          aria-labelledby={`${panelPrefix}-mailbox-guide`}
        >
          <h4 id={`${panelPrefix}-mailbox-guide`}>{t("mailboxGuide.title")}</h4>
          <ol>
            <li>{t("mailboxGuide.openPanel")}</li>
            <li>{t("mailboxGuide.create")}</li>
            <li>{t("mailboxGuide.access")}</li>
          </ol>
          <p>{t("mailboxGuide.discovery")}</p>
          <a
            className="secondary-button"
            href="https://hpanel.hostinger.com/emails"
            target="_blank"
            rel="noopener noreferrer"
          >
            {t("mailboxGuide.openHostinger")}
          </a>
        </section>
        {!data && !error && <p role="status">{t("discovering")}</p>}
        {data && !data.discovered_at && <p role="status">{t("discovering")}</p>}
        {data?.discovered_at && data.mailboxes.length === 0 && (
          <p>{connections("emptyMailboxes")}</p>
        )}
        <div className={styles.mailboxes}>
          {data?.mailboxes.map((box) => (
            <MailboxCard
              key={box.source_id}
              box={box}
              href={inboxHref(box.inbox_id)}
              pollInterval={data!.poll_interval_seconds}
              panelPrefix={panelPrefix}
              stageTitle={stageTitle}
            />
          ))}
        </div>
      </section>
      <section {...panelProps("diagnostics")}>
        <h3 className={styles.sectionHeading}>
          <Activity aria-hidden="true" />
          {connections("diagnostics")}
        </h3>
        {!data && !error && <p role="status">{t("discovering")}</p>}
        {data && data.mailboxes.length === 0 && (
          <p className={styles.supporting}>{connections("noDiagnostics")}</p>
        )}
        {data?.mailboxes.map((box) => (
          <section className={styles.diagnosticMailbox} key={box.source_id}>
            <h4 className={styles.address}>
              <Mail aria-hidden="true" />
              <MailboxAddress address={box.address} />
            </h4>
            <MailboxDiagnostics
              box={box}
              pollInterval={data.poll_interval_seconds}
            />
          </section>
        ))}
      </section>
    </>
  );
}

function MailboxCard({
  box,
  href,
  pollInterval,
  panelPrefix,
  stageTitle,
}: {
  box: Summary["mailboxes"][number];
  href: string;
  pollInterval: number;
  panelPrefix: string;
  stageTitle: (value: string) => string;
}) {
  const [expanded, setExpanded] = useState(false);
  const t = useTranslations("Hostinger");
  const stages = useTranslations("MailPipeline");
  const connections = useTranslations("Connections");
  const errorMessage = useErrorMessage();
  const addressId = `${panelPrefix}-${box.source_id}-address`;
  const detailsId = `${panelPrefix}-${box.source_id}-details`;
  const format = useFormatter();
  const now = useNow({ updateInterval: 30_000 });
  const split = box.address.lastIndexOf("@") + 1;
  return (
    <article className={styles.mailbox} aria-labelledby={addressId}>
      <div className={styles.mailboxIdentity}>
        <h4 className={styles.address} id={addressId} aria-label={box.address}>
          <Link
            className={styles.mailboxLink}
            href={href}
            aria-label={box.address}
          >
            <Mail aria-hidden="true" />
            <span className={styles.mailboxName}>
              <span>{box.address.slice(0, split)}</span>
              <span className={styles.mailboxDomain}>
                {box.address.slice(split)}
              </span>
            </span>
          </Link>
        </h4>
        <button
          type="button"
          className={styles.detailsButton}
          aria-expanded={expanded}
          aria-controls={detailsId}
          onClick={() => setExpanded((value) => !value)}
        >
          {connections("details")}
          <ChevronDown aria-hidden="true" />
        </button>
      </div>
      <dl className={styles.states}>
        {(["history", "receiving", "sending"] as const).map((stage) => {
          const StateIcon =
            stage === "history" && box.progress?.phase === "partial"
              ? CircleAlert
              : stage === "history" &&
                  ["retrying", "waiting"].includes(box.progress?.phase ?? "")
                ? Clock3
                : stateIcon(box[stage]);
          return (
            <div key={stage}>
              <dt>{stages(stage)}</dt>
              <dd
                data-state={
                  stage === "history" &&
                  ["partial", "waiting"].includes(box.progress?.phase ?? "")
                    ? "pending"
                    : box[stage]
                }
              >
                <StateIcon aria-hidden="true" />
                {stage === "history" && box.progress
                  ? t(`phases.${box.progress.phase}`)
                  : stage === "sending" && box.sending === "pending"
                    ? t("sendingUnverifiedShort")
                    : stageTitle(box[stage])}
              </dd>
            </div>
          );
        })}
      </dl>
      {box.progress && (
        <div className={styles.mailboxActivity}>
          <p>
            {t("availableMessages", { count: box.progress.stored_messages })}
          </p>
          {["running", "verifying"].includes(box.progress.phase) && (
            <p>{t("examinedMessages", { count: box.processed })}</p>
          )}
          {box.progress.exceptions > 0 && (
            <p>{t("exceptionMessages", { count: box.progress.exceptions })}</p>
          )}
          {box.progress.phase === "retrying" && box.progress.retry_at && (
            <p>
              {t("retryScheduled", {
                time: format.dateTime(new Date(box.progress.retry_at), {
                  timeStyle: "short",
                }),
              })}
            </p>
          )}
          {box.progress.phase === "waiting" && <p>{t("waitingProgress")}</p>}
          {box.last_reconciled_at && (
            <p>
              {t("receivingChecked", {
                time: format.relativeTime(
                  new Date(box.last_reconciled_at),
                  now,
                ),
              })}
            </p>
          )}
        </div>
      )}
      {!box.available && (
        <p className={`${styles.connectionError} ${styles.mailboxError}`}>
          {errorMessage("hostinger_mailbox_inaccessible")}
        </p>
      )}
      <section
        className={styles.mailboxDetails}
        id={detailsId}
        role="region"
        aria-label={connections("mailboxDetails")}
        hidden={!expanded}
      >
        <MailboxDiagnostics box={box} pollInterval={pollInterval} />
      </section>
    </article>
  );
}

function stateIcon(state: string) {
  if (["ready", "complete"].includes(state)) return CircleCheck;
  if (state === "failed") return CircleX;
  if (state === "running") return RefreshCw;
  if (state === "delayed") return Clock3;
  if (state === "paused") return Pause;
  return CircleHelp;
}

function MailboxAddress({ address }: { address: string }) {
  const split = address.lastIndexOf("@") + 1;
  return (
    <span>
      {address.slice(0, split)}
      <wbr />
      {address.slice(split)}
    </span>
  );
}

function MailboxDiagnostics({
  box,
  pollInterval,
}: {
  box: Summary["mailboxes"][number];
  pollInterval: number;
}) {
  const t = useTranslations("Hostinger");
  const stages = useTranslations("MailPipeline");
  const format = useFormatter();
  const errorMessage = useErrorMessage();
  return (
    <dl className={styles.diagnostics}>
      {box.progress && (
        <>
          <Detail label={t("coverageLabel")}>
            {t(`coverage.${box.progress.coverage}`)}
          </Detail>
          <Detail label={t("lastProgressLabel")}>
            {box.progress.last_progress_at
              ? format.dateTime(new Date(box.progress.last_progress_at), {
                  dateStyle: "short",
                  timeStyle: "medium",
                })
              : t("noCompletedScan")}
          </Detail>
          {box.progress.last_error_code && (
            <Detail label={t("previousErrorLabel")}>
              {t(
                ["provider_credentials", "provider_restricted"].includes(
                  box.progress.last_error_code,
                )
                  ? "historyAccessError"
                  : box.progress.last_error_code === "provider_throttled"
                    ? "historyRateError"
                    : "historyRequestError",
              )}
            </Detail>
          )}
          {box.progress.last_http_status > 0 && (
            <Detail label={t("httpStatusLabel")}>
              {box.progress.last_http_status}
            </Detail>
          )}
          {box.progress.exception_retry_at && (
            <Detail label={t("exceptionRetryLabel")}>
              {format.dateTime(new Date(box.progress.exception_retry_at), {
                dateStyle: "short",
                timeStyle: "medium",
              })}
            </Detail>
          )}
        </>
      )}
      <Detail label={t("scannedLabel")}>{format.number(box.processed)}</Detail>
      <Detail label={t("reportedLabel")}>{format.number(box.total)}</Detail>
      <Detail label={t("receivingModeLabel")}>
        {t(box.receiving_mode === "webhook" ? "webhookShort" : "pollingShort", {
          seconds: pollInterval,
        })}
      </Detail>
      {box.callback_error && (
        <Detail label={t("callbacksLabel")}>
          {errorMessage(box.callback_error)}
        </Detail>
      )}
      <Detail label={t("lastCheckedLabel")}>
        {box.last_reconciled_at
          ? format.dateTime(new Date(box.last_reconciled_at), {
              dateStyle: "short",
              timeStyle: "medium",
            })
          : t("noCompletedScan")}
      </Detail>
      {box.sending === "pending" && (
        <Detail label={stages("sending")}>{t("sendingUnverified")}</Detail>
      )}
    </dl>
  );
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt>{label}</dt>
      <dd>{children}</dd>
    </div>
  );
}
