"use client";

import { useEffect, useEffectEvent, useId, useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import {
  File,
  Image as ImageIcon,
  ImageOff,
  LoaderCircle,
  Paperclip,
  RotateCw,
  X,
} from "lucide-react";
import { APIError, leaveOnExpired } from "@/lib/api/auth";
import type { Message } from "./api";
import styles from "./attachments.module.css";
import { AttachmentDownload } from "./attachment-download";

type Attachment = Message["attachments"][number];
type Deny = (error: APIError) => void;
type ImageState = {
  status: "loading" | "ready" | "unavailable" | "error";
  object?: string;
};

function usePreview(src: string | undefined, deny: Deny) {
  const [attempt, retry] = useState(0);
  const [result, setResult] = useState<
    ImageState & { source?: string; attempt: number }
  >();
  const reject = useEffectEvent((error: APIError) => deny(error));
  useEffect(() => {
    if (!src) return;
    const controller = new AbortController();
    let object: string | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let polls = 0;
    const finish = (state: ImageState) => {
      if (!controller.signal.aborted)
        setResult({ ...state, source: src, attempt });
    };
    const load = async () => {
      try {
        const response = await fetch(src, {
          signal: controller.signal,
          credentials: "same-origin",
          cache: "no-store",
          redirect: "error",
          referrerPolicy: "no-referrer",
        });
        if (controller.signal.aborted) return;
        if ([401, 403, 404].includes(response.status)) {
          reject(
            leaveOnExpired(
              new APIError("Mail is unavailable.", response.status),
            ),
          );
          return;
        }
        if (response.status === 202 && ++polls < 30) {
          timer = setTimeout(load, 2000);
          return;
        }
        if (response.status === 204) {
          finish({ status: "unavailable" });
          return;
        }
        if (
          response.status !== 200 ||
          response.headers.get("content-type") !== "image/png"
        ) {
          finish({ status: "error" });
          return;
        }
        const blob = await response.blob();
        if (controller.signal.aborted) return;
        if (!blob.size || blob.size > 2 * 1024 * 1024) {
          finish({ status: "error" });
          return;
        }
        object = URL.createObjectURL(blob);
        finish({ status: "ready", object });
      } catch {
        finish({ status: "error" });
      }
    };
    void load();
    return () => {
      controller.abort();
      clearTimeout(timer);
      if (object) URL.revokeObjectURL(object);
    };
  }, [src, attempt]);
  const current: ImageState = !src
    ? { status: "unavailable" }
    : result?.source === src && result.attempt === attempt
      ? result
      : { status: "loading" };
  return {
    ...current,
    retry: () => retry((value) => value + 1),
    fail: () => setResult({ source: src, attempt, status: "error" }),
  };
}

function sizeLabel(bytes: number | null, locale: string) {
  if (bytes === null) return "";
  const unit = bytes >= 1048576 ? "MiB" : bytes >= 1024 ? "KiB" : "B";
  const value = bytes / (unit === "MiB" ? 1048576 : unit === "KiB" ? 1024 : 1);
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: unit === "B" ? 0 : 1 }).format(value)} ${unit}`;
}

function PreviewState({ status }: { status: ImageState["status"] }) {
  const t = useTranslations("Mail.readerContent");
  return (
    <span className={styles.state}>
      {status === "loading" ? (
        <LoaderCircle size={20} aria-hidden="true" />
      ) : status === "error" ? (
        <RotateCw size={20} aria-hidden="true" />
      ) : (
        <ImageOff size={20} aria-hidden="true" />
      )}
      <span>
        {t(
          status === "loading"
            ? "previewLoading"
            : status === "error"
              ? "previewRetry"
              : "previewUnavailable",
        )}
      </span>
    </span>
  );
}

function FileCard({
  attachment,
  open,
  deny,
}: {
  attachment: Attachment;
  open: (button: HTMLButtonElement) => void;
  deny: Deny;
}) {
  const t = useTranslations("Mail.readerContent");
  const locale = useLocale();
  const image = usePreview(
    attachment.preview_url
      ? `${attachment.preview_url}?size=thumbnail`
      : undefined,
    deny,
  );
  const name = attachment.filename || t("unnamedAttachment");
  const kinds: Record<string, string> = {
    "application/vnd.openxmlformats-officedocument.presentationml.presentation":
      "PPTX",
    "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
      "DOCX",
    "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": "XLSX",
    "application/vnd.ms-powerpoint": "PPT",
    "application/msword": "DOC",
    "application/vnd.ms-excel": "XLS",
    "application/octet-stream": "FILE",
  };
  const mime = attachment.content_type ?? "";
  const subtype = mime.split("/").at(-1)?.toUpperCase() ?? "";
  const type =
    kinds[mime] ||
    (subtype.length <= 12 && subtype ? subtype : t("unknownType"));
  const label = [type, sizeLabel(attachment.size_bytes, locale)]
    .filter(Boolean)
    .join(" · ");
  const fileIcon = attachment.content_type?.startsWith("image/") ? (
    <ImageIcon size={16} aria-hidden="true" />
  ) : (
    <File size={16} aria-hidden="true" />
  );
  const isImage = ["image/png", "image/jpeg", "image/gif"].includes(mime);
  const content = (
    <>
      <span className={styles.thumbnail}>
        {!isImage ? (
          <File size={30} aria-hidden="true" />
        ) : image.status === "ready" ? (
          // Only bounded PNG blobs from the authorized local endpoint are rendered.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={image.object} alt="" onError={image.fail} />
        ) : (
          <PreviewState status={image.status} />
        )}
      </span>
      <span className={styles.caption}>
        <span className={styles.filename}>
          {fileIcon}
          <span>{name}</span>
        </span>
        <span className={styles.metadata}>{label}</span>
      </span>
    </>
  );
  return (
    <li>
      <div className={styles.card}>
        {isImage ? (
          <button
            type="button"
            className={styles.previewButton}
            disabled={
              image.status === "loading" || image.status === "unavailable"
            }
            onClick={(event) =>
              image.status === "error"
                ? image.retry()
                : open(event.currentTarget)
            }
            aria-label={t(
              image.status === "error"
                ? "retryAttachment"
                : image.status === "ready"
                  ? "openAttachment"
                  : "unavailableAttachment",
              { name },
            )}
            title={name}
            aria-busy={image.status === "loading"}
          >
            {content}
          </button>
        ) : (
          <div className={styles.fileSummary} title={name}>
            {content}
          </div>
        )}
        {attachment.download_url && (
          <AttachmentDownload
            key={attachment.download_url}
            url={attachment.download_url}
            name={name}
            deny={deny}
          />
        )}
      </div>
    </li>
  );
}

function ExpandedPreview({
  attachment,
  deny,
}: {
  attachment: Attachment;
  deny: Deny;
}) {
  const t = useTranslations("Mail.readerContent");
  const image = usePreview(attachment.preview_url, deny);
  return (
    <div
      className={styles.expanded}
      aria-live="polite"
      aria-busy={image.status === "loading"}
    >
      {image.status === "ready" ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={image.object}
          alt={attachment.filename || t("unnamedAttachment")}
          onError={image.fail}
        />
      ) : image.status === "error" ? (
        <button className={styles.retry} onClick={image.retry}>
          <PreviewState status="error" />
        </button>
      ) : (
        <PreviewState status={image.status} />
      )}
    </div>
  );
}

export function AttachmentCards({
  message,
  deny,
}: {
  message: Message;
  deny: Deny;
}) {
  const t = useTranslations("Mail.readerContent");
  const [selected, select] = useState<Attachment>();
  const dialog = useRef<HTMLDialogElement>(null);
  const opener = useRef<HTMLButtonElement | null>(null);
  const title = useId();
  useEffect(() => {
    if (selected) dialog.current?.showModal();
  }, [selected]);
  if (!message.attachments.length) return null;
  return (
    <section
      className={styles.attachments}
      aria-label={t("attachmentCount", { count: message.attachments.length })}
    >
      <h4>
        <Paperclip size={16} aria-hidden="true" />
        {t("attachmentCount", { count: message.attachments.length })}
      </h4>
      <ul className={styles.grid}>
        {message.attachments.map((attachment) => (
          <FileCard
            key={attachment.id}
            attachment={attachment}
            deny={deny}
            open={(button) => {
              opener.current = button;
              select(attachment);
            }}
          />
        ))}
      </ul>
      <dialog
        ref={dialog}
        className={styles.dialog}
        aria-labelledby={title}
        onClick={(event) => {
          if (event.target !== event.currentTarget) return;
          const bounds = event.currentTarget.getBoundingClientRect();
          if (
            event.clientX < bounds.left ||
            event.clientX > bounds.right ||
            event.clientY < bounds.top ||
            event.clientY > bounds.bottom
          ) {
            event.currentTarget.close();
          }
        }}
        onKeyDown={(event) => {
          if (event.key !== "Tab") return;
          const buttons = [
            ...event.currentTarget.querySelectorAll<HTMLButtonElement>(
              "button:not(:disabled)",
            ),
          ];
          const first = buttons[0],
            last = buttons.at(-1);
          if (
            (!event.shiftKey && document.activeElement === last) ||
            (event.shiftKey && document.activeElement === first)
          ) {
            event.preventDefault();
            (event.shiftKey ? last : first)?.focus();
          }
        }}
        onClose={() => {
          select(undefined);
          opener.current?.focus();
        }}
      >
        <header>
          <h3 id={title}>{selected?.filename || t("unnamedAttachment")}</h3>
          <button
            type="button"
            onClick={() => dialog.current?.close()}
            aria-label={t("closePreview")}
          >
            <X size={20} aria-hidden="true" />
          </button>
        </header>
        {selected && (
          <ExpandedPreview
            key={selected.id}
            attachment={selected}
            deny={deny}
          />
        )}
      </dialog>
    </section>
  );
}
