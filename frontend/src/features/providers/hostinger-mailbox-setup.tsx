"use client";

import { useEffect, useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import Link from "next/link";
import { useTranslations } from "next-intl";
import { ArrowLeft, RefreshCw } from "lucide-react";
import { APIError, authRequest, leaveOnExpired } from "@/lib/api/auth";
import { Feedback } from "@/features/auth/auth-forms";
import type { Connection } from "./api";
import { useHostingerSummary } from "./use-hostinger-summary";
import styles from "./providers.module.css";

export function HostingerMailboxSetup({
  connection,
  loading,
  error,
  retry,
}: {
  connection?: Connection;
  loading: boolean;
  error: APIError | null;
  retry: () => void;
}) {
  const t = useTranslations("Hostinger.mailboxGuide");
  const common = useTranslations("Common");
  const connections = useTranslations("Connections");
  const query = new URLSearchParams(useSearchParams().toString());
  query.delete("inbox");
  if (!connection) query.delete("connection");
  const back = `/settings${query.size ? `?${query}` : ""}`;
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  return (
    <div className={styles.workspace}>
      <Link
        className={styles.backLink}
        href={`${back}${connection ? "#add-hostinger-mailbox" : ""}`}
      >
        <ArrowLeft aria-hidden="true" />
        {t("back")}
      </Link>
      <header className={styles.pageHeader}>
        <h1 ref={heading} tabIndex={-1}>
          {t("title")}
        </h1>
      </header>
      <Feedback message={error} />
      {loading && <p role="status">{common("loading")}</p>}
      {error && (
        <button className="secondary-button" onClick={retry}>
          {common("retry")}
        </button>
      )}
      {!loading && !error && !connection && (
        <p role="status">{connections("connectionMissing")}</p>
      )}
      {connection && (
        <SetupContent key={connection.id} connection={connection} />
      )}
    </div>
  );
}

function SetupContent({ connection }: { connection: Connection }) {
  const t = useTranslations("Hostinger.mailboxGuide");
  const query = new URLSearchParams(useSearchParams().toString());
  const [version, setVersion] = useState(0);
  const summary = useHostingerSummary(connection.id, version);
  const [error, setError] = useState<APIError | null>(null);
  const [phase, setPhase] = useState<
    "idle" | "submitting" | "waiting" | "complete" | "failed"
  >("idle");
  const busy = useRef(false);
  const active = useRef(true);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
      controller.current?.abort();
    };
  }, []);
  async function discover() {
    if (busy.current || pending) return;
    busy.current = true;
    setPhase("submitting");
    setError(null);
    controller.current = new AbortController();
    try {
      await authRequest(
        `/admin/connections/${connection.id}/check`,
        "POST",
        {},
        controller.current.signal,
      );
      if (!active.current) return;
      setPhase("waiting");
      setVersion((value) => value + 1);
    } catch (e) {
      if (!active.current || controller.current.signal.aborted) return;
      setError(leaveOnExpired(e));
      setPhase("failed");
    } finally {
      busy.current = false;
    }
  }
  const hasResult = phase === "waiting" && summary.refreshVersion === version;
  const discoveryFailed =
    hasResult &&
    (Boolean(summary.error) ||
      ["failed", "paused"].includes(summary.data?.discovery_state ?? ""));
  const complete = hasResult && summary.data?.discovery_state === "complete";
  const pending =
    phase === "submitting" ||
    (phase === "waiting" && !complete && !discoveryFailed);
  const available = connection.status !== "disconnected";
  return (
    <>
      <p className={styles.supporting}>{connection.name}</p>
      <section className={styles.mailboxGuide} aria-label={t("steps")}>
        <ol>
          <li>{t("openPanel")}</li>
          <li>{t("create")}</li>
          <li>{t("access")}</li>
        </ol>
        <a
          className="secondary-button"
          href="https://hpanel.hostinger.com/emails"
          target="_blank"
          rel="noopener noreferrer"
        >
          {t("openHostinger")}
        </a>
      </section>
      <section className={styles.mailboxGuide} aria-labelledby="discover-title">
        <h2 id="discover-title">{t("verifyTitle")}</h2>
        <p>{t("verifyHint")}</p>
        <button
          className="primary-button"
          onClick={() => void discover()}
          disabled={pending || !available}
          aria-busy={pending}
        >
          <RefreshCw size={17} aria-hidden="true" />
          {t(pending ? "checking" : "check")}
        </button>
        {!available && <p>{t("reconnect")}</p>}
        <Feedback message={error ?? summary.error} />
        <div role="status" aria-live="polite" aria-atomic="true">
          {pending && <p>{t("waiting")}</p>}
          {(phase === "failed" || discoveryFailed) && !error && (
            <p>{t("failed")}</p>
          )}
          {complete && (
            <p>
              {t("result", {
                count:
                  summary.data?.mailboxes.filter((box) => box.available)
                    .length ?? 0,
              })}
            </p>
          )}
        </div>
        {complete && (
          <ul className={styles.discoveredMailboxes}>
            {summary.data?.mailboxes
              .filter((box) => box.available)
              .map((box) => {
                const target = new URLSearchParams(query);
                target.set("inbox", box.inbox_id);
                return (
                  <li key={box.source_id}>
                    <Link href={`/settings?${target}`}>{box.address}</Link>
                  </li>
                );
              })}
          </ul>
        )}
        {complete &&
          summary.data?.issues.map((issue) => (
            <p key={issue.address}>
              {t("conflict", { address: issue.address })}
            </p>
          ))}
      </section>
    </>
  );
}
