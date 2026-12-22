"use client";

import { useEffect, useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { leaveOnExpired, type APIError } from "@/lib/api/auth";
import { requestInboxCheck, type InboxCheck, type MailStatus } from "./api";

// The results component remounts on mailbox, folder or search changes.
// Only a user action can start a provider check. Polling reads local status.
export function useInboxCheck(
  id: string,
  status: MailStatus | undefined,
  refreshStatus: () => void,
  refreshPage: () => void,
  deny: (error: APIError) => void,
) {
  const t = useTranslations("Mail.check");
  const locale = useLocale();
  const controller = useRef<AbortController | null>(null);
  const [request, setRequest] = useState<InboxCheck>();
  const [notice, setNotice] = useState<
    "starting" | "failed" | "limited" | "waiting"
  >();
  const current = status?.hostinger?.inbox_check;
  const replaced = !!request && current?.scope !== request.scope;
  const check =
    current &&
    request &&
    !replaced &&
    BigInt(current.revision) >= BigInt(request.revision)
      ? current
      : request;
  const complete =
    !!request &&
    !replaced &&
    !!check?.checked_at &&
    BigInt(check.completed) >= BigInt(request.revision);
  const failed = replaced || check?.state === "failed";
  const busy =
    notice === "starting" || (!!request && !complete && !failed && !notice);

  useEffect(() => () => controller.current?.abort(), []);
  useEffect(() => {
    if (!request || !busy) return;
    const interval = setInterval(
      () => {
        if (document.visibilityState === "visible") refreshStatus();
      },
      check?.state === "delayed" ? 5000 : 1500,
    );
    return () => clearInterval(interval);
  }, [request, busy, check?.state, refreshStatus]);
  useEffect(() => {
    if (!request || !busy) return;
    const timeout = setTimeout(() => setNotice("waiting"), 90000);
    return () => clearTimeout(timeout);
  }, [request, busy]);
  useEffect(() => {
    if (!complete || !request) return;
    refreshPage();
    const timer = setTimeout(() => {
      setRequest(undefined);
      setNotice(undefined);
    }, 7000);
    return () => clearTimeout(timer);
  }, [complete, request, refreshPage]);

  async function start() {
    if (!current || busy || controller.current) return;
    const operation = new AbortController();
    controller.current = operation;
    setRequest(undefined);
    setNotice("starting");
    try {
      const accepted = await requestInboxCheck(id, operation.signal);
      if (operation.signal.aborted) return;
      setRequest(accepted);
      setNotice(undefined);
      refreshStatus();
    } catch (error) {
      if (operation.signal.aborted) return;
      const failure = leaveOnExpired(error);
      if ([401, 403, 404].includes(failure.status)) deny(failure);
      setNotice(failure.status === 429 ? "limited" : "failed");
    } finally {
      controller.current = null;
    }
  }

  const time = (date: string) => new Date(date).toLocaleTimeString(locale);
  let message = notice ? t(notice) : "";
  if (complete && check?.checked_at) {
    message = t("done", { time: time(check.checked_at) });
    if (status?.hostinger?.capture?.pending_conversions)
      message += " " + t("converting");
  } else if (failed) message = t("failed");
  else if (check && !notice) {
    if (check.state === "delayed")
      message = check.retry_at
        ? t("delayed", { time: time(check.retry_at) })
        : t("waiting");
    else message = t(check.state === "checking" ? "checking" : "queued");
    if (check.checked_at)
      message += " " + t("last", { time: time(check.checked_at) });
  }
  return { start, busy, message };
}
