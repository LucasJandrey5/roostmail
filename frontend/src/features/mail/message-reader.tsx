"use client";

import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { useLocale, useTranslations } from "next-intl";
import { ChevronDown, ChevronRight, Paperclip, Reply } from "lucide-react";
import { APIError } from "@/lib/api/auth";
import { Feedback } from "@/features/auth/auth-forms";
import {
  loadHeaders,
  loadMessageBody,
  headerPageSize,
  type MessageHeader,
  type Message,
  type HeaderPage,
  type Thread,
} from "./api";
import { FavoriteButton } from "./favorite-button";
import { useResource } from "./use-resource";
import { useDisplayedRead } from "./use-displayed-read";
import { prepareHTML } from "./safe-body";
import { addressDisplay, fullAddressDisplay } from "./address-display";
import { splitTextQuote } from "./quoted-content";
import styles from "./reader.module.css";
import { SenderAvatar } from "./sender-avatar";
import { AttachmentCards } from "./attachment-cards";

function FormattedBody({
  title,
  prepared,
  loaded,
}: {
  title: string;
  prepared: ReturnType<typeof prepareHTML>;
  loaded: () => void;
}) {
  const frame = useRef<HTMLIFrameElement>(null);
  const [height, setHeight] = useState(1);
  useEffect(() => {
    const receive = (event: MessageEvent) => {
      const data = event.data;
      if (
        event.source !== frame.current?.contentWindow ||
        event.origin !== "null" ||
        data?.type !== "roostmail:body-size" ||
        data.token !== prepared.token ||
        typeof data.height !== "number" ||
        !Number.isFinite(data.height)
      )
        return;
      // Pathological sender dimensions must not allocate an unbounded page.
      setHeight(Math.max(1, Math.min(200_000, Math.ceil(data.height))));
      if (data.ready === true && data.readable === true) loaded();
    };
    window.addEventListener("message", receive);
    return () => window.removeEventListener("message", receive);
  }, [prepared.token, loaded]);
  return (
    <iframe
      ref={frame}
      title={title}
      srcDoc={prepared.document}
      sandbox="allow-scripts allow-popups allow-popups-to-escape-sandbox"
      referrerPolicy="no-referrer"
      className={styles.html}
      style={{ height }}
    />
  );
}

export function MessageReader({
  anchor,
  inbox,
  thread,
  subject,
  canRead,
  readRevision = 0,
  onReply,
  update,
  deny,
}: {
  anchor?: string;
  inbox: string;
  thread: string;
  subject?: string | null;
  canRead: boolean;
  readRevision?: number;
  onReply?: (message: Message) => void;
  update: (thread: Thread) => void;
  deny: (error: APIError) => void;
}) {
  const t = useTranslations("Mail.readerContent");
  const common = useTranslations("Mail");
  const [openingAnchor] = useState(anchor);
  const load = useCallback(
    (signal: AbortSignal) =>
      loadHeaders(inbox, thread, signal, "", 0, openingAnchor),
    [inbox, thread, openingAnchor],
  );
  const resource = useResource(
    `${inbox}:${thread}:${openingAnchor ?? ""}:${readRevision}`,
    load,
  );
  const reloadResource = resource.reload;
  const [paused, setPaused] = useState(false);
  const [generation, setGeneration] = useState(0);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus({ preventScroll: true });
  }, []);
  const reload = useCallback(() => {
    setGeneration((v) => v + 1);
    reloadResource();
  }, [reloadResource]);
  const conflict = useCallback(() => {
    setPaused(true);
    reload();
  }, [reload]);
  useEffect(() => {
    if (resource.error && [401, 403, 404].includes(resource.error.status))
      deny(resource.error);
  }, [resource.error, deny]);
  return (
    <div className={styles.conversation}>
      <h2 className={styles.subject} tabIndex={-1} ref={heading}>
        {resource.data
          ? resource.data.thread.subject || common("noSubject")
          : subject || common("selectedConversation")}
      </h2>
      {paused && (
        <p className={styles.notice} role="status">
          {t("readConflict")}
        </p>
      )}
      {resource.loading && <p role="status">{t("loading")}</p>}
      {resource.error && (
        <div>
          <Feedback message={resource.error} />
          <button className="secondary-button" onClick={reload}>
            {common("retry")}
          </button>
        </div>
      )}
      {resource.data && (
        <LoadedMessages
          key={generation}
          initial={resource.data}
          anchor={openingAnchor}
          inbox={inbox}
          thread={thread}
          canRead={canRead && !paused}
          onReply={onReply}
          update={update}
          deny={deny}
          conflict={conflict}
          reload={reload}
        />
      )}
    </div>
  );
}

function LoadedMessages({
  initial,
  anchor,
  inbox,
  thread,
  canRead,
  onReply,
  update,
  deny,
  conflict,
  reload,
}: {
  initial: HeaderPage;
  anchor?: string;
  inbox: string;
  thread: string;
  canRead: boolean;
  onReply?: (message: Message) => void;
  update: (thread: Thread) => void;
  deny: (error: APIError) => void;
  conflict: () => void;
  reload: () => void;
}) {
  const t = useTranslations("Mail.readerContent");
  const [expanded, setExpanded] = useState(() => new Set([initial.focus_id]));
  // Store only explicit choices; the final header is also initially expanded.
  const [collapsed, setCollapsed] = useState(() => new Set<string>());
  const list = useRef<HTMLDivElement>(null);
  const read = useDisplayedRead({
    inbox,
    thread,
    version: initial.read_version,
    enabled: canRead,
    update,
    deny,
    conflict,
  });
  useEffect(() => {
    update(initial.thread);
  }, [initial, update]);
  useLayoutEffect(() => {
    const target = list.current?.querySelector(
      `[data-message="${CSS.escape(initial.focus_id)}"]`,
    );
    target?.scrollIntoView({ block: "start" });
  }, [initial.focus_id]);
  function toggle(id: string, open: boolean) {
    setExpanded((current) => {
      const next = new Set(current);
      if (open) next.add(id);
      else next.delete(id);
      return next;
    });
    setCollapsed((current) => {
      const next = new Set(current);
      if (open) next.delete(id);
      else next.add(id);
      return next;
    });
  }
  return (
    <>
      {read.error && (
        <div className={styles.notice} role="alert">
          <p>{t("readFailed")}</p>
          <button className="secondary-button" onClick={read.retry}>
            {t("retryRead")}
          </button>
        </div>
      )}
      {!initial.total && <p>{t("empty")}</p>}
      <div className={styles.messages} ref={list}>
        {Array.from(
          { length: Math.ceil(initial.total / headerPageSize) },
          (_, index) => {
            const offset = index * headerPageSize;
            return (
              <HeaderRange
                key={offset}
                initial={initial}
                offset={offset}
                inbox={inbox}
                thread={thread}
                deny={deny}
                reload={reload}
              >
                {(headers) =>
                  headers.map((header, index) => (
                    <MessageContent
                      key={header.id}
                      header={
                        read.confirmed.has(header.id)
                          ? { ...header, is_read: true }
                          : header
                      }
                      snapshot={initial.snapshot_token}
                      expanded={
                        !collapsed.has(header.id) &&
                        (expanded.has(header.id) ||
                          offset + index === initial.total - 1)
                      }
                      toggle={toggle}
                      revealQuotes={header.id === anchor}
                      onReply={onReply}
                      shown={read.shown}
                      deny={deny}
                      reload={reload}
                    />
                  ))
                }
              </HeaderRange>
            );
          },
        )}
      </div>
      {initial.total > 0 && <p className={styles.end}>{t("end")}</p>}
    </>
  );
}

// Only nearby ranges mount their headers and bodies. Measured placeholders keep
// ordinary scrolling stable; focused ranges stay mounted for keyboard users.
function HeaderRange({
  initial,
  offset,
  inbox,
  thread,
  deny,
  reload,
  children,
}: {
  initial: HeaderPage;
  offset: number;
  inbox: string;
  thread: string;
  deny: (error: APIError) => void;
  reload: () => void;
  children: (items: MessageHeader[]) => React.ReactNode;
}) {
  const t = useTranslations("Mail.readerContent");
  const element = useRef<HTMLDivElement>(null);
  const [near, setNear] = useState(offset === initial.offset);
  const [focused, setFocused] = useState(false);
  const [height, setHeight] = useState(
    Math.min(headerPageSize, initial.total - offset) * 112,
  );
  useEffect(() => {
    const node = element.current;
    if (!node) return;
    const observer = new IntersectionObserver(
      ([entry]) => setNear(entry.isIntersecting),
      { rootMargin: "1200px 0px" },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, []);
  const mounted = near || focused;
  useEffect(() => {
    const node = element.current;
    if (!node || !mounted) return;
    const observer = new ResizeObserver(() => {
      setHeight(node.getBoundingClientRect().height);
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, [mounted]);
  return (
    <div
      ref={element}
      className={styles.headerRange}
      data-header-range={offset}
      tabIndex={mounted ? -1 : 0}
      aria-label={
        !mounted
          ? t("headerRange", {
              first: offset + 1,
              last: Math.min(initial.total, offset + headerPageSize),
            })
          : undefined
      }
      onFocusCapture={() => setFocused(true)}
      onBlurCapture={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget))
          setFocused(false);
      }}
    >
      {mounted ? (
        <LoadedRange
          key={offset}
          height={height}
          initial={initial}
          offset={offset}
          inbox={inbox}
          thread={thread}
          deny={deny}
          reload={reload}
        >
          {children}
        </LoadedRange>
      ) : (
        <div
          aria-hidden="true"
          className={styles.rangePlaceholder}
          style={{ height }}
        />
      )}
    </div>
  );
}

function LoadedRange({
  initial,
  height,
  offset,
  inbox,
  thread,
  deny,
  reload,
  children,
}: {
  initial: HeaderPage;
  height: number;
  offset: number;
  inbox: string;
  thread: string;
  deny: (error: APIError) => void;
  reload: () => void;
  children: (items: MessageHeader[]) => React.ReactNode;
}) {
  const t = useTranslations("Mail.readerContent");
  const common = useTranslations("Mail");
  const load = useCallback(
    (signal: AbortSignal) =>
      offset === initial.offset
        ? Promise.resolve(initial)
        : loadHeaders(
            inbox,
            thread,
            signal,
            initial.snapshot_token,
            offset,
          ).then((page) => {
            if (page.total !== initial.total)
              throw new APIError(
                "Changed range",
                502,
                {},
                "unexpected_response",
              );
            return page;
          }),
    [initial, inbox, thread, offset],
  );
  const resource = useResource(`${initial.snapshot_token}:${offset}`, load);
  useEffect(() => {
    if (resource.error && [401, 403, 404].includes(resource.error.status))
      deny(resource.error);
  }, [resource.error, deny]);
  // Opening metadata is already available before effects and scroll positioning.
  const data = offset === initial.offset ? initial : resource.data;
  return data ? (
    children(data.items)
  ) : (
    <div className={styles.rangeLoading} style={{ minHeight: height }}>
      {resource.loading && <p role="status">{t("loadingHeaders")}</p>}
      <Feedback message={resource.error} />
      {resource.error && (
        <button
          className="secondary-button"
          onClick={
            resource.error.code === "mail_invalid_snapshot" ||
            resource.error.code === "unexpected_response"
              ? reload
              : resource.reload
          }
        >
          {resource.error.code === "mail_invalid_snapshot" ||
          resource.error.code === "unexpected_response"
            ? t("reload")
            : common("retry")}
        </button>
      )}
    </div>
  );
}

function MessageContent({
  header,
  snapshot,
  expanded,
  toggle,
  reload,
  revealQuotes,
  onReply,
  shown,
  deny,
}: {
  header: MessageHeader;
  snapshot: string;
  expanded: boolean;
  toggle: (id: string, open: boolean) => void;
  reload: () => void;
  revealQuotes: boolean;
  onReply?: (message: Message) => void;
  shown: (id: string) => void;
  deny: (error: APIError) => void;
}) {
  const t = useTranslations("Mail.readerContent");
  const common = useTranslations("Mail");
  const compose = useTranslations("Compose");
  const locale = useLocale();
  const load = useCallback(
    (signal: AbortSignal) =>
      expanded
        ? loadMessageBody(
            header.inbox_id,
            header.thread_id,
            header.id,
            snapshot,
            signal,
          )
        : Promise.resolve(null),
    [expanded, header.inbox_id, header.thread_id, header.id, snapshot],
  );
  const resource = useResource(`${header.id}:${expanded}`, load);
  useEffect(() => {
    if (resource.error && [401, 403, 404].includes(resource.error.status))
      deny(resource.error);
  }, [resource.error, deny]);
  const message: Message = resource.data
    ? { ...resource.data, is_read: header.is_read }
    : {
        ...header,
        to: [],
        cc: [],
        bcc: [],
        reply_to: [],
        internet_message_id: null,
        content_state: "unavailable",
        content_error_code: null,
        text: null,
        html: null,
        attachments: [],
      };
  const [showQuotes, setShowQuotes] = useState(revealQuotes);
  const contentID = useId();
  const quoteParts = splitTextQuote(message.text ?? "");
  const [prepared, setPrepared] = useState<ReturnType<
    typeof prepareHTML
  > | null>(null);
  const [failed, setFailed] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const markLoaded = useCallback(() => setLoaded(true), []);
  const body = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let active = true;
    // Promise boundary keeps browser-only sanitization out of SSR and catches
    // unsupported/failed sanitization without ever displaying the raw markup.
    Promise.resolve()
      .then(() =>
        message.html
          ? prepareHTML(message.html, locale, t("imageUnavailable"), showQuotes)
          : null,
      )
      .then(
        (value) => {
          if (active) setPrepared(value);
        },
        () => {
          if (active) setFailed(true);
        },
      );
    return () => {
      active = false;
    };
  }, [message.html, locale, t, showQuotes]);
  const text = message.text?.trim()
    ? showQuotes
      ? message.text
      : quoteParts.visible
    : (prepared?.text ?? "");
  const rich = Boolean(
    message.html && !failed && (!prepared || prepared.hasContent),
  );
  const ready =
    expanded &&
    Boolean(resource.data) &&
    message.content_state === "available" &&
    (rich
      ? loaded && Boolean(prepared?.hasReadableContent)
      : Boolean(text.trim()));
  useEffect(() => {
    const element = body.current;
    if (
      !element ||
      !ready ||
      message.is_read ||
      message.direction !== "inbound"
    )
      return;
    let visible = false;
    let frame = 0;
    const mark = () => {
      cancelAnimationFrame(frame);
      if (visible && document.visibilityState === "visible")
        frame = requestAnimationFrame(() => {
          if (visible && document.visibilityState === "visible")
            shown(message.id);
        });
    };
    const observer = new IntersectionObserver(
      ([entry]) => {
        visible = entry.isIntersecting;
        mark();
      },
      { threshold: 0.01 },
    );
    observer.observe(element);
    document.addEventListener("visibilitychange", mark);
    return () => {
      observer.disconnect();
      cancelAnimationFrame(frame);
      document.removeEventListener("visibilitychange", mark);
    };
  }, [ready, expanded, message.id, message.is_read, message.direction, shown]);
  const date = new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(message.occurred_at));
  const senderAddress = addressDisplay(message.from);
  const sender = senderAddress.label || common("unknownSender");
  return (
    <article className={styles.message} data-message={message.id}>
      <header className={styles.header}>
        <SenderAvatar
          sender={sender}
          src={message.sender_avatar_url}
          deny={deny}
        />
        <h3>
          {sender}
          {!message.is_read && message.direction === "inbound" && (
            <span className={styles.unread}>{common("unread")}</span>
          )}
          {header.has_attachments && (
            <span
              className={styles.attachmentHint}
              title={common("attachments")}
            >
              <Paperclip size={14} aria-label={common("attachments")} />
            </span>
          )}
          {expanded &&
            senderAddress.address &&
            sender !== senderAddress.address && (
              <span
                className={styles.senderEmail}
              >{` <${senderAddress.address}>`}</span>
            )}
        </h3>
        <div className={styles.headerActions}>
          <time dateTime={message.occurred_at}>{date}</time>
          <FavoriteButton
            inbox={message.inbox_id}
            thread={message.thread_id}
            message={message.id}
            marked={message.is_favorite === true}
            subject={message.subject || common("noSubject")}
          />
          {onReply && expanded && resource.data && (
            <button
              className={styles.headerButton}
              onClick={() => onReply(message)}
              aria-label={compose("reply")}
              title={compose("reply")}
            >
              <Reply size={18} aria-hidden="true" />
            </button>
          )}
          <button
            className={styles.messageToggle}
            aria-expanded={expanded}
            aria-controls={contentID}
            aria-label={t(expanded ? "collapseMessage" : "expandMessage", {
              sender,
            })}
            onClick={() => {
              setLoaded(false);
              toggle(header.id, !expanded);
            }}
          >
            {expanded ? (
              <ChevronDown size={16} aria-hidden="true" />
            ) : (
              <ChevronRight size={16} aria-hidden="true" />
            )}
          </button>
        </div>
      </header>
      {!expanded && (
        <p className={styles.preview}>
          {(header.preview || t("expand")).replace(/\s+/g, " ").slice(0, 160)}
        </p>
      )}
      <div id={contentID} hidden={!expanded}>
        {expanded && resource.loading && (
          <p className={styles.notice} role="status">
            {t("loadingBody")}
          </p>
        )}
        {expanded && resource.error && (
          <div className={styles.notice}>
            <Feedback message={resource.error} />
            <button
              className="secondary-button"
              onClick={
                resource.error.code === "mail_invalid_snapshot"
                  ? reload
                  : resource.reload
              }
            >
              {resource.error.code === "mail_invalid_snapshot"
                ? t("reload")
                : common("retry")}
            </button>
          </div>
        )}
        {expanded && resource.data && (
          <>
            <p className={styles.recipients}>
              {t("to")}:{" "}
              {message.to.map(fullAddressDisplay).join(", ") ||
                t("noRecipients")}
            </p>
            {message.content_state === "unavailable" ? (
              <p className={styles.notice}>
                {t(message.content_error_code ?? "mail_content_missing")}
              </p>
            ) : (
              <>
                <div ref={body} className={styles.body} data-body={message.id}>
                  {rich && prepared?.hasContent ? (
                    <FormattedBody
                      key={prepared.token}
                      title={t("htmlTitle", {
                        subject: message.subject || common("noSubject"),
                      })}
                      prepared={prepared}
                      loaded={markLoaded}
                    />
                  ) : rich && !prepared ? (
                    <p role="status">{t("preparing")}</p>
                  ) : text ? (
                    <div className={styles.text}>{text}</div>
                  ) : failed ? (
                    <p role="alert">{t("renderFailed")}</p>
                  ) : message.html && !prepared ? (
                    <p role="status">{t("preparing")}</p>
                  ) : (
                    <p>{t("emptyBody")}</p>
                  )}
                </div>
                {(prepared?.hasQuotedContent ||
                  (!rich && quoteParts.quoted)) && (
                  <button
                    className={styles.quoteToggle}
                    aria-expanded={showQuotes}
                    onClick={() => {
                      setLoaded(false);
                      setShowQuotes((value) => !value);
                    }}
                  >
                    {t(showQuotes ? "hideQuoted" : "showQuoted")}
                  </button>
                )}
              </>
            )}
            <AttachmentCards message={message} deny={deny} />
          </>
        )}
      </div>
    </article>
  );
}
