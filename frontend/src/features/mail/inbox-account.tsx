"use client";

import { useCallback, useEffect, useRef } from "react";
import { useTranslations } from "next-intl";
import { loadStatus, navigateMail, type Inbox } from "./api";
import { useResource } from "./use-resource";
import styles from "./mail.module.css";
import colors from "./inbox-colors.module.css";

export function InboxAccount({
  inbox,
  selected,
  unread,
  cachedUnread,
  rememberUnread,
}: {
  inbox: Inbox;
  selected: boolean;
  unread?: number | null;
  cachedUnread?: number;
  rememberUnread: (id: string, count: number | undefined) => void;
}) {
  const t = useTranslations("Mail");
  const trigger = useRef<HTMLButtonElement>(null);
  const preview = useRef<HTMLDivElement>(null);
  const capsule = useRef<HTMLSpanElement>(null);
  const closing = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const closePreview = useCallback(() => {
    clearTimeout(closing.current);
    preview.current?.hidePopover();
  }, []);
  useEffect(() => {
    const dismiss = (event: KeyboardEvent) => {
      if (event.key === "Escape") closePreview();
    };
    window.addEventListener("keydown", dismiss);
    window.addEventListener("resize", closePreview);
    window.addEventListener("scroll", closePreview, true);
    return () => {
      clearTimeout(closing.current);
      window.removeEventListener("keydown", dismiss);
      window.removeEventListener("resize", closePreview);
      window.removeEventListener("scroll", closePreview, true);
    };
  }, [closePreview]);
  useEffect(closePreview, [closePreview, inbox.id, inbox.address, selected]);
  function showPreview() {
    clearTimeout(closing.current);
    const panel = preview.current;
    const button = trigger.current;
    if (!panel || !button || panel.matches(":popover-open")) return;
    const bounds = button.getBoundingClientRect();
    panel.style.left = `${bounds.left}px`;
    panel.style.maxWidth = `${window.innerWidth - bounds.left - 8}px`;
    panel.style.setProperty("--account-width", `${bounds.width}px`);
    panel.dataset.focusVisible = String(button.matches(":focus-visible"));
    document
      .querySelectorAll<HTMLElement>(
        "[data-account-address-preview]:popover-open",
      )
      .forEach((other) => other.hidePopover());
    panel.showPopover();
    panel.style.top = `${Math.max(8, Math.min(bounds.top, window.innerHeight - panel.offsetHeight - 8))}px`;
    if (!window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      capsule.current
        ?.getAnimations()
        .forEach((animation) => animation.cancel());
      capsule.current?.animate(
        [
          {
            clipPath: `inset(0 calc(100% - ${bounds.width}px) 0 0 round 24px)`,
          },
          { clipPath: "inset(0 0 0 0 round 24px)" },
        ],
        { duration: 220, easing: "cubic-bezier(.16,1,.3,1)" },
      );
    }
  }
  function leavePreview() {
    clearTimeout(closing.current);
    closing.current = setTimeout(() => {
      if (document.activeElement !== trigger.current) closePreview();
    }, 140);
  }
  // The active account already refreshes status through SSE and polling.
  const load = useCallback(
    (signal: AbortSignal) =>
      selected ? Promise.resolve(null) : loadStatus(inbox.id, signal),
    [inbox.id, selected],
  );
  const resource = useResource(`${inbox.id}:${selected}`, load);
  const refresh = resource.refresh;
  useEffect(() => {
    if (selected) return;
    const visible = () => {
      if (document.visibilityState === "visible") void refresh();
    };
    const timer = setInterval(visible, 15000);
    document.addEventListener("visibilitychange", visible);
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", visible);
    };
  }, [selected, refresh]);
  const revoked = selected
    ? unread === null
    : !!resource.error && [401, 403, 404].includes(resource.error.status);
  const fresh = selected
    ? (unread ?? undefined)
    : resource.data?.unread_messages;
  const count = revoked ? undefined : (fresh ?? cachedUnread);
  useEffect(() => {
    if (revoked || fresh !== undefined)
      rememberUnread(inbox.id, revoked ? undefined : fresh);
  }, [inbox.id, fresh, revoked, rememberUnread]);
  const label = [
    `${inbox.name} ${inbox.address}`,
    count === undefined ? "" : t("unreadMessages", { count }),
    inbox.active ? "" : t("inactive"),
  ]
    .filter(Boolean)
    .join(" — ");
  return (
    <>
      <button
        ref={trigger}
        className={styles.account}
        data-nav-choice
        aria-label={label}
        aria-current={selected ? "page" : undefined}
        onPointerEnter={(event) => {
          if (event.pointerType === "mouse") showPreview();
        }}
        onPointerLeave={leavePreview}
        onFocus={(event) => {
          if (event.currentTarget.matches(":focus-visible")) showPreview();
        }}
        onBlur={closePreview}
        onClick={() => {
          closePreview();
          navigateMail({ inbox: inbox.id, folder: "inbox", thread: null });
        }}
      >
        <span
          className={`${styles.initial} ${colors.circle}`}
          data-color={inbox.color ?? "neutral"}
          aria-hidden="true"
        >
          {(inbox.name || inbox.address).slice(0, 2).toUpperCase()}
          {count !== undefined && count > 0 && (
            <span className={styles.accountUnread} data-unread-count={count}>
              {count > 99 ? "99+" : count}
            </span>
          )}
        </span>
      </button>
      <div
        ref={preview}
        popover="manual"
        data-account-address-preview
        className={styles.accountPreview}
        data-selected={selected || undefined}
        aria-hidden="true"
        onPointerEnter={() => clearTimeout(closing.current)}
        onPointerLeave={leavePreview}
      >
        <span ref={capsule} className={styles.accountCapsule}>
          <span className={styles.accountAddress}>{inbox.address}</span>
        </span>
        <span
          className={`${styles.initial} ${styles.previewInitial} ${colors.circle}`}
          data-color={inbox.color ?? "neutral"}
        >
          {(inbox.name || inbox.address).slice(0, 2).toUpperCase()}
          {count !== undefined && count > 0 && (
            <span className={styles.accountUnread}>
              {count > 99 ? "99+" : count}
            </span>
          )}
        </span>
      </div>
    </>
  );
}
