"use client";

import { useCallback, useEffect, useId, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { Palette, Check } from "lucide-react";
import { loadStatus, navigateMail, type Inbox } from "./api";
import { useResource } from "./use-resource";
import styles from "./mail.module.css";
import colors from "./inbox-colors.module.css";
import { inboxPalette } from "./inbox-navigation";
import type { InboxRailActions } from "./inbox-rail";

export function InboxAccount({
  inbox,
  selected,
  unread,
  cachedUnread,
  rememberUnread,
  customization,
  positions,
  dragging,
}: {
  inbox: Inbox;
  selected: boolean;
  unread?: number | null;
  cachedUnread?: number;
  rememberUnread: (id: string, count: number | undefined) => void;
  customization: InboxRailActions;
  positions: Inbox[];
  dragging: boolean;
}) {
  const t = useTranslations("Mail");
  const preferences = useTranslations("InboxNavigation");
  const trigger = useRef<HTMLButtonElement>(null);
  const preview = useRef<HTMLDivElement>(null);
  const capsule = useRef<HTMLSpanElement>(null);
  const palette = useRef<HTMLDivElement>(null);
  const paletteID = useId();
  const [paletteOpen, setPaletteOpen] = useState(false);
  const held = useRef(false);
  const holding = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const closing = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const closePreview = useCallback(() => {
    clearTimeout(closing.current);
    preview.current?.hidePopover();
  }, []);
  useEffect(() => {
    const dismiss = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !palette.current?.matches(":popover-open"))
        closePreview();
    };
    const reposition = (event: Event) => {
      closePreview();
      if (
        !(event.target instanceof Node) ||
        !palette.current?.contains(event.target)
      )
        palette.current?.hidePopover();
    };
    window.addEventListener("keydown", dismiss);
    window.addEventListener("resize", reposition);
    window.addEventListener("scroll", reposition, true);
    return () => {
      clearTimeout(closing.current);
      clearTimeout(holding.current);
      window.removeEventListener("keydown", dismiss);
      window.removeEventListener("resize", reposition);
      window.removeEventListener("scroll", reposition, true);
    };
  }, [closePreview]);
  useEffect(closePreview, [closePreview, inbox.id, inbox.address, selected]);
  useEffect(() => {
    if (customization.dragging) {
      clearTimeout(holding.current);
      closePreview();
      palette.current?.hidePopover();
    }
  }, [customization.dragging, closePreview]);
  function showPreview() {
    if (customization.dragging || palette.current?.matches(":popover-open"))
      return;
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
      if (
        document.activeElement !== trigger.current &&
        !preview.current?.contains(document.activeElement)
      )
        closePreview();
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
        data-inbox-id={inbox.id}
        data-dragging={dragging || undefined}
        aria-describedby={`${paletteID}-hint`}
        aria-label={label}
        aria-current={selected ? "page" : undefined}
        onPointerEnter={(event) => {
          if (event.pointerType === "mouse") showPreview();
        }}
        onPointerLeave={leavePreview}
        onFocus={(event) => {
          if (event.currentTarget.matches(":focus-visible")) showPreview();
        }}
        onBlur={(event) => {
          if (!preview.current?.contains(event.relatedTarget as Node))
            closePreview();
        }}
        onPointerDown={(event) => {
          held.current = false;
          clearTimeout(holding.current);
          customization.start(event, inbox.id);
          if (event.pointerType === "touch")
            holding.current = setTimeout(() => {
              held.current = true;
              showPreview();
            }, 500);
        }}
        onPointerUp={() => clearTimeout(holding.current)}
        onPointerCancel={() => clearTimeout(holding.current)}
        onContextMenu={(event) => {
          event.preventDefault();
          held.current = true;
          showPreview();
        }}
        onKeyDown={(event) => customization.keyboard(event, inbox.id)}
        onClick={(event) => {
          if (customization.consumeClick() || held.current) {
            held.current = false;
            event.preventDefault();
            event.stopPropagation();
            return;
          }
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
        onPointerEnter={() => clearTimeout(closing.current)}
        onPointerLeave={leavePreview}
        onBlur={(event) => {
          if (!preview.current?.contains(event.relatedTarget as Node))
            closePreview();
        }}
      >
        <span ref={capsule} className={styles.accountCapsule}>
          <span className={styles.accountAddress}>{inbox.address}</span>
          <button
            type="button"
            className={styles.accountColorAction}
            aria-label={preferences("editColor", { name: inbox.name })}
            aria-haspopup="dialog"
            aria-expanded={paletteOpen}
            aria-controls={paletteID}
            onClick={(event) => {
              event.stopPropagation();
              const panel = palette.current;
              if (!panel) return;
              if (panel.matches(":popover-open")) {
                panel.hidePopover();
                return;
              }
              const bounds = event.currentTarget.getBoundingClientRect();
              panel.style.left = `${Math.max(8, Math.min(bounds.left, window.innerWidth - Math.min(260, window.innerWidth - 16) - 8))}px`;
              panel.showPopover();
              panel.style.top = `${Math.max(8, Math.min(bounds.bottom + 6, window.innerHeight - panel.offsetHeight - 8))}px`;
              closePreview();
              panel.querySelector<HTMLButtonElement>("button")?.focus();
            }}
          >
            <Palette size={18} aria-hidden="true" />
          </button>
        </span>
        <span
          className={`${styles.initial} ${styles.previewInitial} ${colors.circle}`}
          data-color={inbox.color ?? "neutral"}
          aria-hidden="true"
        >
          {(inbox.name || inbox.address).slice(0, 2).toUpperCase()}
          {count !== undefined && count > 0 && (
            <span className={styles.accountUnread}>
              {count > 99 ? "99+" : count}
            </span>
          )}
        </span>
      </div>
      <div
        ref={palette}
        id={paletteID}
        popover="auto"
        role="dialog"
        aria-label={preferences("editColor", { name: inbox.name })}
        className={styles.railPalette}
        onToggle={(event) => setPaletteOpen(event.newState === "open")}
        onKeyDown={(event) => {
          event.stopPropagation();
          if (event.key === "Escape") {
            event.preventDefault();
            palette.current?.hidePopover();
            trigger.current?.focus();
          }
        }}
        onBlur={(event) => {
          if (!palette.current?.contains(event.relatedTarget as Node))
            palette.current?.hidePopover();
        }}
      >
        <h3>{inbox.name}</h3>
        <div
          className={styles.railSwatches}
          role="group"
          aria-label={preferences("colorFor", { name: inbox.name })}
        >
          {inboxPalette.map((color) => (
            <button
              key={color}
              type="button"
              disabled={customization.busy}
              aria-label={preferences(`colors.${color}`)}
              title={preferences(`colors.${color}`)}
              aria-pressed={(inbox.color ?? "neutral") === color}
              onClick={() => {
                if ((inbox.color ?? "neutral") !== color)
                  customization.color(inbox.id, color);
              }}
            >
              <span
                className={`${styles.railSwatch} ${colors.circle}`}
                data-color={color}
              >
                {(inbox.color ?? "neutral") === color && (
                  <Check size={18} aria-hidden="true" />
                )}
              </span>
            </button>
          ))}
        </div>
        <label className={styles.railPosition}>
          {preferences("position")}
          <select
            disabled={customization.busy}
            value={inbox.id}
            onChange={(event) =>
              customization.position(inbox.id, event.target.value)
            }
          >
            {positions.map((item, index) => (
              <option key={item.id} value={item.id}>
                {index + 1} · {item.name}
              </option>
            ))}
          </select>
        </label>
        <p id={`${paletteID}-hint`}>
          {customization.busy
            ? preferences("saving")
            : preferences("sidebarHint")}
        </p>
      </div>
    </>
  );
}
