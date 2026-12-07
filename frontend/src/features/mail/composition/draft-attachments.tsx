"use client";

import {
  useEffect,
  useRef,
  useState,
  type Ref,
  useImperativeHandle,
} from "react";
import { FileText, Paperclip, X, RotateCcw } from "lucide-react";
import { useTranslations } from "next-intl";
import { asAPIError } from "@/lib/api/auth";
import { DraftSession } from "./draft-session";
import { uploadAttachment } from "./attachment-upload";
import styles from "./draft-attachments.module.css";

type Job = {
  id: string;
  file: File;
  state: "queued" | "uploading" | "failed";
  percent: number | null;
};
export type AttachmentsHandle = { pending: () => boolean };
export function DraftAttachments({
  session,
  disabled,
  onPending,
  ref,
}: {
  session: DraftSession;
  disabled: boolean;
  onPending: (pending: boolean) => void;
  ref?: Ref<AttachmentsHandle>;
}) {
  const t = useTranslations("ComposeAttachments");
  const [jobs, setJobs] = useState<Job[]>([]);
  const [error, setError] = useState(false);
  const jobsRef = useRef<Job[]>([]);
  const active = useRef<AbortController | null>(null);
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLUListElement>(null);
  const revealFile = useRef<string | null>(null);
  const alive = useRef(true);
  const state = session.getSnapshot();
  const ids = state.content.attachment_ids ?? [];
  useEffect(() => {
    if (revealFile.current)
      list.current
        ?.querySelector<HTMLElement>(`[data-file-id="${revealFile.current}"]`)
        ?.scrollIntoView({ block: "nearest" });
  }, [jobs.length, ids.length]);
  function update(next: Job[]) {
    jobsRef.current = next;
    setJobs(next);
    onPending(next.length > 0);
  }
  useImperativeHandle(ref, () => ({
    pending: () => jobsRef.current.length > 0,
  }));
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      active.current?.abort();
      onPending(false);
    };
  }, [onPending]);
  useEffect(() => {
    if (state.denied) {
      active.current?.abort();
    }
  }, [state.denied]);
  async function pump() {
    if (active.current) return;
    const job = jobsRef.current.find((row) => row.state === "queued");
    if (!job || disabled || !alive.current) return;
    const controller = new AbortController();
    active.current = controller;
    update(
      jobsRef.current.map((row) =>
        row.id === job.id ? { ...row, state: "uploading", percent: null } : row,
      ),
    );
    try {
      if (!(await session.ensureSaved()))
        throw new Error("Draft could not be saved.");
      const file = await uploadAttachment(
        session.owner,
        session.inbox,
        session.id,
        job.id,
        job.file,
        controller.signal,
        (percent) => {
          if (alive.current)
            update(
              jobsRef.current.map((row) =>
                row.id === job.id ? { ...row, percent } : row,
              ),
            );
        },
      );
      if (!alive.current || controller.signal.aborted) return;
      session.addAttachment(file);
      // Confirm attachment membership before declaring the upload finished.
      await session.flush();
      update(jobsRef.current.filter((row) => row.id !== job.id));
    } catch (e) {
      if (!alive.current || controller.signal.aborted) return;
      const failure = asAPIError(e);
      if ([401, 403, 404].includes(failure.status)) session.deny(e);
      update(
        jobsRef.current.map((row) =>
          row.id === job.id ? { ...row, state: "failed" } : row,
        ),
      );
    } finally {
      active.current = null;
      if (alive.current) void pump();
    }
  }
  function remove(id: string) {
    if (revealFile.current === id) revealFile.current = null;
    if (jobsRef.current.find((row) => row.id === id)?.state === "uploading")
      active.current?.abort();
    update(jobsRef.current.filter((row) => row.id !== id));
    session.removeAttachment(id);
    queueMicrotask(() => void pump());
  }
  return (
    <section className={styles.attachments} aria-label={t("title")}>
      <div className={styles.heading}>
        <button
          type="button"
          className="secondary-button"
          disabled={disabled}
          onClick={() => input.current?.click()}
        >
          <Paperclip size={16} aria-hidden="true" />
          {t("add")}
        </button>
        <span>{t("limits")}</span>
        <input
          ref={input}
          type="file"
          tabIndex={-1}
          multiple
          className="visually-hidden"
          aria-label={t("add")}
          disabled={disabled}
          onChange={(event) => {
            const files = Array.from(event.target.files ?? []);
            event.target.value = "";
            const existing =
              state.attachments
                .filter((row) => ids.includes(row.id))
                .reduce((sum, row) => sum + row.size, 0) +
              jobsRef.current.reduce((sum, row) => sum + row.file.size, 0);
            const count = ids.length + jobsRef.current.length;
            if (
              files.some(
                (file) =>
                  file.size > 5 * 1024 * 1024 ||
                  new TextEncoder().encode(file.name).length > 255,
              ) ||
              count + files.length > 20 ||
              existing + files.reduce((sum, file) => sum + file.size, 0) >
                10 * 1024 * 1024
            ) {
              setError(true);
              return;
            }
            setError(false);
            const added = files.map((file): Job => ({
              id: crypto.randomUUID(),
              file,
              state: "queued",
              percent: null,
            }));
            revealFile.current = added.at(-1)?.id ?? null;
            update([...jobsRef.current, ...added]);
            void pump();
          }}
        />
      </div>
      {error && <p role="alert">{t("limitError")}</p>}
      <ul ref={list} className={styles.list}>
        {ids
          .filter((id) => !jobs.some((job) => job.id === id))
          .map((id) => {
            const file = state.attachments.find((row) => row.id === id);
            return (
              <li key={id} className={styles.card} data-file-id={id}>
                <span className={styles.fileIcon} aria-hidden="true">
                  <FileText size={24} />
                </span>
                <div className={styles.details}>
                  <a
                    href={`/api/v1/inboxes/${session.inbox}/drafts/${session.id}/attachments/${id}`}
                    onClick={(event) => {
                      if (state.needsSave) event.preventDefault();
                    }}
                    aria-disabled={state.needsSave || undefined}
                    title={file?.filename ?? t("file")}
                  >
                    {file?.filename ?? t("file")}
                  </a>
                  <span className={styles.metadata}>
                    {[
                      /\.([a-z0-9]{1,8})$/i
                        .exec(file?.filename ?? "")?.[1]
                        ?.toUpperCase(),
                      file
                        ? t("size", { size: Math.ceil(file.size / 1024) })
                        : "",
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </span>
                </div>
                <button
                  type="button"
                  disabled={disabled}
                  aria-label={t("remove", {
                    name: file?.filename ?? t("file"),
                  })}
                  onClick={() => remove(id)}
                >
                  <X size={16} aria-hidden="true" />
                </button>
              </li>
            );
          })}
        {jobs.map((job) => (
          <li
            key={job.id}
            className={styles.card}
            data-state={job.state}
            data-file-id={job.id}
          >
            <span className={styles.fileIcon} aria-hidden="true">
              <FileText size={24} />
            </span>
            <div className={styles.details}>
              <span className={styles.name} title={job.file.name}>
                {job.file.name}
              </span>
              <span className={styles.metadata}>
                {t("size", { size: Math.ceil(job.file.size / 1024) })}
              </span>
              {job.state === "failed" ? (
                <span role="alert">{t("failed")}</span>
              ) : (
                <span role="status">
                  {job.percent === null
                    ? t("uploading")
                    : t(job.percent >= 99 ? "confirming" : "progress", {
                        percent: job.percent,
                      })}
                </span>
              )}
              {job.state !== "failed" && (
                <progress
                  className={styles.progress}
                  max={100}
                  value={job.percent ?? undefined}
                  aria-label={t("uploadProgress", { name: job.file.name })}
                />
              )}
            </div>
            {job.state === "failed" && (
              <button
                type="button"
                disabled={disabled}
                aria-label={t("retry", { name: job.file.name })}
                onClick={() => {
                  update(
                    jobsRef.current.map((row) =>
                      row.id === job.id ? { ...row, state: "queued" } : row,
                    ),
                  );
                  void pump();
                }}
              >
                <RotateCcw size={16} aria-hidden="true" />
              </button>
            )}
            <button
              type="button"
              disabled={disabled}
              aria-label={t("remove", { name: job.file.name })}
              onClick={() => remove(job.id)}
            >
              <X size={16} aria-hidden="true" />
            </button>
          </li>
        ))}
      </ul>
      {jobs.length > 0 && <p className={styles.help}>{t("pending")}</p>}
    </section>
  );
}
