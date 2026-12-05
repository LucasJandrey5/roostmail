"use client";

import { useEffect, useEffectEvent, useRef, useState } from "react";
import { Download } from "lucide-react";
import { useTranslations } from "next-intl";
import { APIError, leaveOnExpired } from "@/lib/api/auth";
import { attachmentDownloadState, type DownloadState } from "./api";
import styles from "./attachments.module.css";

export function AttachmentDownload({
  url,
  name,
  deny,
}: {
  url: string;
  name: string;
  deny: (error: APIError) => void;
}) {
  const t = useTranslations("Mail.readerContent");
  const [state, setState] = useState<DownloadState & { reason: string }>({
    state: "unprepared",
    reason: "",
  });
  const active = useRef<AbortController | null>(null);
  const focusReady = useRef(false);
  const link = useRef<HTMLAnchorElement>(null);

  async function load(prepare: boolean, controller: AbortController) {
    try {
      let result = await attachmentDownloadState(
        url,
        prepare,
        controller.signal,
      );
      for (let polls = 0; result.state === "pending" && polls < 60; polls++) {
        if (controller.signal.aborted) return;
        setState(result);
        await new Promise<void>((resolve) => {
          const done = () => {
            clearTimeout(timer);
            controller.signal.removeEventListener("abort", done);
            resolve();
          };
          const timer = setTimeout(done, 2000);
          controller.signal.addEventListener("abort", done, { once: true });
        });
        controller.signal.throwIfAborted();
        result = await attachmentDownloadState(url, false, controller.signal);
      }
      if (!controller.signal.aborted)
        setState(
          result.state === "pending"
            ? { state: "retryable", reason: "retrieval_failed" }
            : result,
        );
    } catch (error) {
      if (controller.signal.aborted) return;
      const failure = leaveOnExpired(error);
      if ([401, 403, 404].includes(failure.status)) {
        deny(failure);
        return;
      }
      setState({ state: "retryable", reason: "retrieval_failed" });
    }
  }
  const initialLoad = useEffectEvent(load);
  useEffect(() => {
    const controller = new AbortController();
    active.current = controller;
    void Promise.resolve().then(() => initialLoad(false, controller));
    return () => {
      active.current?.abort();
    };
  }, [url]);
  useEffect(() => {
    if (state.state === "ready" && focusReady.current) {
      link.current?.focus({ preventScroll: true });
      focusReady.current = false;
    }
  }, [state.state]);

  const unavailable = state.state === "unavailable";
  const pending = state.state === "pending";
  return (
    <div className={styles.downloadArea}>
      {state.state === "ready" ? (
        <a
          ref={link}
          className={styles.download}
          href={url}
          aria-label={t("downloadAttachment", { name })}
        >
          <Download size={14} aria-hidden="true" />
          {t("download")}
        </a>
      ) : (
        <button
          type="button"
          className={styles.download}
          disabled={pending || unavailable}
          aria-busy={pending}
          aria-label={t(
            state.state === "retryable"
              ? "retryDownloadAttachment"
              : "downloadAttachment",
            { name },
          )}
          onClick={() => {
            active.current?.abort();
            const controller = new AbortController();
            active.current = controller;
            focusReady.current = true;
            setState({ state: "pending", reason: "" });
            void load(true, controller);
          }}
        >
          <Download size={14} aria-hidden="true" />
          {t(
            pending
              ? "downloadPreparing"
              : state.state === "retryable"
                ? "downloadRetry"
                : "download",
          )}
        </button>
      )}
      <span className={styles.downloadStatus} role="status">
        {unavailable
          ? t(
              state.reason === "original_unavailable"
                ? "downloadOriginalGone"
                : state.reason === "source_unavailable"
                  ? "downloadSourceUnavailable"
                  : "downloadStorageUnavailable",
            )
          : state.state === "retryable"
            ? t(
                state.reason === "queue_full"
                  ? "downloadQueueFull"
                  : "downloadFailed",
              )
            : ""}
      </span>
    </div>
  );
}
