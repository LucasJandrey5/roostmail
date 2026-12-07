"use client";

import Link from "next/link";
import { useLocale, useTranslations } from "next-intl";
import { useEffect, useState } from "react";
import {
  Archive,
  ArrowDownToLine,
  ArrowUpFromLine,
  CheckCircle2,
  CircleHelp,
  Clock3,
  History,
  Inbox,
  Mail,
  MailOpen,
  RefreshCw,
  Send,
  ShieldCheck,
  TriangleAlert,
  Trash2,
  Unplug,
  XCircle,
  type LucideIcon,
} from "lucide-react";
import { Feedback } from "@/features/auth/auth-forms";
import {
  folders,
  loadStatus,
  type Inbox as InboxData,
  type MailStatus,
} from "@/features/mail/api";
import { APIError, leaveOnExpired } from "@/lib/api/auth";
import { useErrorMessage } from "@/i18n/api-errors";
import styles from "./overview.module.css";

type State = MailStatus["connection"]["state"];
function appearance(state: State): { tone: string; Icon: LucideIcon } {
  if (["connected", "ready", "complete"].includes(state))
    return { tone: "success", Icon: CheckCircle2 };
  if (["failed", "disconnected", "unavailable", "restricted"].includes(state))
    return { tone: "error", Icon: XCircle };
  if (["pending", "running", "delayed", "paused"].includes(state))
    return { tone: "warning", Icon: state === "running" ? RefreshCw : Clock3 };
  return { tone: "neutral", Icon: state === "unbound" ? Unplug : CircleHelp };
}
const folderIcons = {
  inbox: Inbox,
  sent: Send,
  archive: Archive,
  spam: TriangleAlert,
  trash: Trash2,
};

export function InboxOverview({
  inbox,
  admin,
  manageAccess,
}: {
  inbox: InboxData;
  admin: boolean;
  manageAccess: () => void;
}) {
  const t = useTranslations("InboxOverview");
  const common = useTranslations("Common");
  const pipeline = useTranslations("MailPipeline");
  const mail = useTranslations("Mail");
  const access = useTranslations("Inboxes");
  const hostinger = useTranslations("Hostinger");
  const errorMessage = useErrorMessage();
  const locale = useLocale();
  const [status, setStatus] = useState<MailStatus | null>(null);
  const [error, setError] = useState<APIError | null>(null);
  const [pending, setPending] = useState(true);
  const [version, setVersion] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let loading = false;
    async function refresh() {
      if (loading || document.visibilityState !== "visible") return;
      loading = true;
      setPending(true);
      try {
        const next = await loadStatus(inbox.id, controller.signal);
        if (!controller.signal.aborted) {
          setStatus(next);
          setError(null);
        }
      } catch (e) {
        if (!controller.signal.aborted) {
          setStatus(null);
          setError(leaveOnExpired(e));
        }
      } finally {
        loading = false;
        if (!controller.signal.aborted) setPending(false);
      }
    }
    void refresh();
    const timer = window.setInterval(() => void refresh(), 30_000);
    const onFocus = () => void refresh();
    window.addEventListener("focus", onFocus);
    document.addEventListener("visibilitychange", onFocus);
    return () => {
      controller.abort();
      window.clearInterval(timer);
      window.removeEventListener("focus", onFocus);
      document.removeEventListener("visibilitychange", onFocus);
    };
  }, [inbox.id, inbox.active, version]);
  const state = !inbox.active ? "unavailable" : status?.connection.state;
  const connection = error
    ? appearance("unavailable")
    : state
      ? appearance(state)
      : null;
  const ConnectionIcon = connection?.Icon ?? RefreshCw;
  const date = (value: string | null) =>
    value
      ? new Intl.DateTimeFormat(locale, {
          dateStyle: "short",
          timeStyle: "short",
        }).format(new Date(value))
      : t("never");
  const number = (value: number | undefined) =>
    value === undefined ? "—" : new Intl.NumberFormat(locale).format(value);
  return (
    <div className={styles.overview}>
      <section
        className={styles.connection}
        data-tone={connection?.tone ?? "neutral"}
        aria-labelledby="inbox-connection-title"
      >
        <span className={styles.connectionIcon}>
          <ConnectionIcon size={27} aria-hidden="true" />
        </span>
        <div className={styles.connectionCopy}>
          <h2 id="inbox-connection-title">
            {!inbox.active
              ? access("inactive")
              : status
                ? state === "connected"
                  ? t("connected")
                  : pipeline(`states.${status.connection.state}`)
                : error
                  ? t("statusUnavailable")
                  : t("checking")}
          </h2>
          <p>
            {!inbox.active
              ? access("inactiveHint")
              : status
                ? state === "connected"
                  ? t("connectedHint")
                  : t("connectionHint")
                : error
                  ? t("retryHint")
                  : t("checkingHint")}
          </p>
        </div>
        <button
          className="secondary-button"
          disabled={pending}
          aria-busy={pending}
          onClick={() => setVersion((v) => v + 1)}
        >
          <RefreshCw size={16} aria-hidden="true" />
          {pending ? common("loading") : common("refresh")}
        </button>
      </section>
      <Feedback message={error} />
      {!status && pending && (
        <p role="status" className={styles.note}>
          {t("checkingHint")}
        </p>
      )}
      {status && (
        <>
          <section
            className={styles.section}
            aria-labelledby="inbox-operation-title"
          >
            <h2 id="inbox-operation-title">{t("operation")}</h2>
            <div className={styles.operations}>
              {(["receiving", "sending"] as const).map((stage) => {
                const lane = status[stage];
                const { tone, Icon } = appearance(lane.state);
                const Direction =
                  stage === "receiving" ? ArrowDownToLine : ArrowUpFromLine;
                return (
                  <div className={styles.operation} key={stage}>
                    <Direction
                      size={20}
                      aria-hidden="true"
                      className={styles.muted}
                    />
                    <div className={styles.operationCopy}>
                      <h3>{pipeline(stage)}</h3>
                      <p className={styles.state} data-tone={tone}>
                        <Icon size={17} aria-hidden="true" />
                        {stage === "sending" &&
                        status.hostinger &&
                        lane.state === "pending"
                          ? hostinger("sendingUnverified")
                          : pipeline(`states.${lane.state}`)}
                      </p>
                      {lane.error_code && (
                        <p className={styles.note}>
                          {errorMessage(lane.error_code)}
                        </p>
                      )}
                      {stage === "receiving" && status.hostinger && (
                        <p className={styles.note}>
                          {hostinger(
                            status.hostinger.receiving_mode === "webhook"
                              ? "webhook"
                              : "polling",
                            { seconds: status.hostinger.poll_interval_seconds },
                          )}
                        </p>
                      )}
                      {stage === "sending" && !inbox.can_send && (
                        <p className={styles.note}>{access("yourReadOnly")}</p>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
            {status.connection.error_code && (
              <p className={styles.note}>
                {errorMessage(status.connection.error_code)}
              </p>
            )}
            {status.hostinger?.callback_error && (
              <p className={styles.notice}>
                <TriangleAlert size={17} aria-hidden="true" />
                {errorMessage(status.hostinger.callback_error)}
              </p>
            )}
          </section>
          <section
            className={`${styles.section} ${styles.messages}`}
            aria-labelledby="inbox-messages-title"
          >
            <div className={styles.sectionHeading}>
              <h2 id="inbox-messages-title">
                <Mail size={19} aria-hidden="true" />
                {t("messages")}
              </h2>
              <Link
                href={`/?inbox=${encodeURIComponent(inbox.id)}`}
                className={styles.mailLink}
              >
                {t("openMail")}
                <ArrowUpFromLine size={14} aria-hidden="true" />
              </Link>
            </div>
            <dl className={styles.metrics}>
              {(
                [
                  ["total", status.total_messages, Mail],
                  ["unread", status.unread_messages, MailOpen],
                  ["received", status.received_messages, ArrowDownToLine],
                  ["sent", status.sent_messages, Send],
                ] as const
              ).map(([key, value, Icon]) => (
                <div key={key}>
                  <dt>
                    <Icon size={16} aria-hidden="true" />
                    {t(key)}
                  </dt>
                  <dd>{number(value)}</dd>
                </div>
              ))}
            </dl>
            <p className={styles.note}>{t("localCounts")}</p>
            <table className={styles.folders}>
              <caption>{t("folders")}</caption>
              <thead>
                <tr>
                  <th scope="col">{t("folder")}</th>
                  <th scope="col">{t("conversations")}</th>
                  <th scope="col">{t("unreadConversations")}</th>
                </tr>
              </thead>
              <tbody>
                {folders.map((folder) => {
                  const count = status.folders.find(
                    (item) => item.folder === folder,
                  )!;
                  const Icon = folderIcons[folder];
                  return (
                    <tr key={folder}>
                      <th scope="row">
                        <span>
                          <Icon size={16} aria-hidden="true" />
                          {mail(`foldersNames.${folder}`)}
                        </span>
                      </th>
                      <td>{number(count.total_threads)}</td>
                      <td>{number(count.unread_threads)}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
            <p className={styles.note}>{t("folderCountsHint")}</p>
          </section>
          <div className={styles.details}>
            <section
              className={`${styles.section} ${styles.history}`}
              aria-labelledby="inbox-history-title"
            >
              <h2 id="inbox-history-title">
                <History size={19} aria-hidden="true" />
                {t("history")}
              </h2>
              {(() => {
                const { tone, Icon } = appearance(status.history.state);
                return (
                  <p className={styles.state} data-tone={tone}>
                    <Icon size={17} aria-hidden="true" />
                    {status.hostinger?.progress
                      ? hostinger(`phases.${status.hostinger.progress.phase}`)
                      : pipeline(`states.${status.history.state}`)}
                  </p>
                );
              })()}
              <p className={styles.note}>
                {t(`coverage.${status.history_state}`)}
              </p>
              {status.history.error_code && (
                <p className={styles.note}>
                  {errorMessage(status.history.error_code)}
                </p>
              )}
              {status.hostinger?.progress && (
                <p className={styles.note}>
                  {hostinger("availableMessages", {
                    count: status.hostinger.progress.stored_messages,
                  })}
                  {status.hostinger.progress.exceptions > 0 && (
                    <>
                      {" "}
                      ·{" "}
                      {hostinger("exceptionMessages", {
                        count: status.hostinger.progress.exceptions,
                      })}
                    </>
                  )}
                </p>
              )}
              {status.hostinger && (
                <p className={styles.note}>
                  {hostinger("progress", {
                    processed: status.hostinger.processed,
                    total: status.hostinger.total,
                  })}
                </p>
              )}
              <dl className={styles.freshness}>
                <div>
                  <dt>{t("lastScan")}</dt>
                  <dd>{date(status.hostinger?.last_reconciled_at ?? null)}</dd>
                </div>
              </dl>
            </section>
            <section
              className={styles.section}
              aria-labelledby="inbox-access-title"
            >
              <h2 id="inbox-access-title">
                <ShieldCheck size={19} aria-hidden="true" />
                {common("access")}
              </h2>
              <p className={styles.accessText}>
                {admin
                  ? access("adminAccess")
                  : inbox.can_send
                    ? access("yourReadSend")
                    : access("yourReadOnly")}
              </p>
              <p className={styles.note}>{t("accessHint")}</p>
              {admin && (
                <button className="secondary-button" onClick={manageAccess}>
                  {access("manageAccess")}
                </button>
              )}
            </section>
          </div>
        </>
      )}
    </div>
  );
}
