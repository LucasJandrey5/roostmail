"use client";

import {
  useEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent,
} from "react";
import { useTranslations } from "next-intl";
import { leaveOnExpired } from "@/lib/api/auth";
import type { Inbox } from "./api";
import { InboxAccount } from "./inbox-account";
import {
  loadNavigationInboxes,
  saveNavigationInboxes,
  moveInbox,
  type InboxColor,
} from "./inbox-navigation";
import styles from "./mail.module.css";

type Intent =
  | { id: string; color: InboxColor }
  | { id: string; before?: string; after?: string };
export type InboxRailActions = {
  busy: boolean;
  dragging: boolean;
  start: (event: PointerEvent<HTMLButtonElement>, id: string) => void;
  keyboard: (event: KeyboardEvent<HTMLButtonElement>, id: string) => void;
  consumeClick: () => boolean;
  color: (id: string, value: InboxColor) => void;
  position: (id: string, target: string) => void;
};

export function InboxRail({
  owner,
  items,
  unread,
  unreadCounts,
  rememberUnread,
  selected,
  onSaved,
  onDenied,
}: {
  owner: string;
  items: Inbox[];
  unread?: number | null;
  unreadCounts: Record<string, number | undefined>;
  rememberUnread: (id: string, count: number | undefined) => void;
  selected: string | null;
  onSaved: (items: Inbox[]) => void;
  onDenied: () => void;
}) {
  const t = useTranslations("InboxNavigation");
  const mail = useTranslations("Mail");
  const nav = useRef<HTMLElement>(null);
  const feedback = useRef<HTMLDivElement>(null);
  const lifetime = useRef<AbortController | null>(null);
  const [preview, setPreview] = useState<Inbox[] | null>(null);
  const [busy, setBusy] = useState(false);
  const saving = useRef(false);
  const [failure, setFailure] = useState<Intent | null>(null);
  useEffect(() => {
    if (failure) feedback.current?.showPopover();
    else feedback.current?.hidePopover();
  }, [failure]);
  const [message, announce] = useState("");
  const [dragging, setDragging] = useState<string | null>(null);
  const current = useRef(items);
  const pointer = useRef<{
    pointer: number;
    id: string;
    x: number;
    y: number;
    startY: number;
    moved: boolean;
    baseline: Inbox[];
  } | null>(null);
  const suppress = useRef<{ id: string; until: number } | null>(null);
  const latest = useRef({ items, onSaved, onDenied });
  useEffect(() => {
    latest.current = { items, onSaved, onDenied };
  }, [items, onSaved, onDenied]);
  useEffect(() => {
    if (!pointer.current && !saving.current) current.current = items;
  }, [items]);
  useEffect(() => {
    const controller = new AbortController();
    lifetime.current = controller;
    return () => controller.abort();
  }, [owner]);

  async function commit(intent: Intent) {
    const controller = lifetime.current;
    if (!controller || controller.signal.aborted || saving.current) return;
    saving.current = true;
    setBusy(true);
    setFailure(null);
    try {
      // Read the entire current order so editing a visible box preserves pages
      // that have not been opened in this rail and colors changed elsewhere.
      const full = await loadNavigationInboxes(controller.signal);
      const source = full.find((item) => item.id === intent.id);
      if (!source) {
        latest.current.onDenied();
        throw new Error("Unavailable inbox");
      }
      let next: Inbox[];
      if ("color" in intent) {
        next = full.map((item) =>
          item.id === intent.id ? { ...item, color: intent.color } : item,
        );
      } else {
        const remaining = full.filter((item) => item.id !== intent.id);
        const target = intent.before ?? intent.after;
        const index = remaining.findIndex((item) => item.id === target);
        if (index < 0) {
          latest.current.onDenied();
          throw new Error("Unavailable destination");
        }
        next = [...remaining];
        next.splice(index + (intent.before ? 0 : 1), 0, source);
      }
      await saveNavigationInboxes(owner, next, controller.signal);
      if (controller.signal.aborted) return;
      latest.current.onSaved(next);
      const position = next.findIndex((item) => item.id === intent.id);
      announce(
        "color" in intent
          ? t("saved")
          : t("moved", {
              name: source.name,
              position: position + 1,
              total: next.length,
            }),
      );
      setPreview(null);
      current.current = next;
    } catch (error) {
      if (!controller.signal.aborted) {
        const problem = leaveOnExpired(error);
        if ([401, 403, 404].includes(problem.status)) latest.current.onDenied();
        setPreview(null);
        current.current = latest.current.items;
        setFailure(intent);
        announce("");
      }
    } finally {
      saving.current = false;
      if (!controller.signal.aborted) setBusy(false);
    }
  }
  const commitRef = useRef(commit);
  useEffect(() => {
    commitRef.current = commit;
  });

  function changePosition(id: string, target: string) {
    if (saving.current || id === target) return;
    const next = moveInbox(latest.current.items, id, target);
    if (next === latest.current.items) return;
    current.current = next;
    setPreview(next);
    requestAnimationFrame(() =>
      nav.current
        ?.querySelector<HTMLElement>(`[data-inbox-id="${id}"]`)
        ?.focus(),
    );
    const index = next.findIndex((item) => item.id === id);
    void commit(
      index + 1 < next.length
        ? { id, before: next[index + 1].id }
        : { id, after: next[index - 1].id },
    );
  }

  useEffect(() => {
    let frame = 0;
    function tick() {
      const drag = pointer.current;
      const scroller = nav.current?.closest<HTMLElement>("aside");
      if (!drag?.moved || !scroller || !nav.current) return;
      const bounds = scroller.getBoundingClientRect();
      if (drag.y < bounds.top + 36) scroller.scrollTop -= 10;
      else if (drag.y > bounds.bottom - 36) scroller.scrollTop += 10;
      const circles = Array.from(
        nav.current.querySelectorAll<HTMLElement>("[data-inbox-id]"),
      );
      let target: HTMLElement | undefined;
      let nearest = Infinity;
      for (const circle of circles) {
        const box = circle.getBoundingClientRect();
        const distance = Math.abs(box.top + box.height / 2 - drag.y);
        if (distance < nearest) {
          target = circle;
          nearest = distance;
        }
      }
      if (target?.dataset.inboxId) {
        const next = moveInbox(
          current.current,
          drag.id,
          target.dataset.inboxId,
        );
        if (next !== current.current) {
          current.current = next;
          setPreview(next);
        }
      }
      frame = requestAnimationFrame(tick);
    }
    function motion(event: globalThis.PointerEvent) {
      const drag = pointer.current;
      if (!drag || event.pointerId !== drag.pointer) return;
      drag.y = event.clientY;
      if (
        !drag.moved &&
        Math.hypot(event.clientX - drag.x, event.clientY - drag.startY) > 6
      ) {
        drag.moved = true;
        setDragging(drag.id);
        frame = requestAnimationFrame(tick);
      }
      if (drag.moved) event.preventDefault();
    }
    function finish(event: globalThis.PointerEvent) {
      const drag = pointer.current;
      if (!drag || event.pointerId !== drag.pointer) return;
      pointer.current = null;
      cancelAnimationFrame(frame);
      setDragging(null);
      if (!drag.moved) return;
      suppress.current = { id: drag.id, until: performance.now() + 1000 };
      const bounds = nav.current
        ?.closest<HTMLElement>("aside")
        ?.getBoundingClientRect();
      if (
        event.type === "pointercancel" ||
        !bounds ||
        event.clientX < bounds.left - 24 ||
        event.clientX > bounds.right + 24 ||
        event.clientY < bounds.top - 16 ||
        event.clientY > bounds.bottom + 16
      ) {
        setPreview(null);
        current.current = latest.current.items;
        return;
      }
      const next = current.current;
      const index = next.findIndex((item) => item.id === drag.id);
      if (
        next.every((item, position) => item.id === drag.baseline[position]?.id)
      ) {
        setPreview(null);
        return;
      }
      void commitRef.current(
        index + 1 < next.length
          ? { id: drag.id, before: next[index + 1].id }
          : { id: drag.id, after: next[index - 1].id },
      );
    }
    function escape(event: globalThis.KeyboardEvent) {
      if (
        event.key === "Escape" &&
        feedback.current?.matches(":popover-open")
      ) {
        event.preventDefault();
        event.stopPropagation();
        setFailure(null);
        return;
      }
      const drag = pointer.current;
      if (event.key !== "Escape" || !drag?.moved) return;
      event.preventDefault();
      event.stopPropagation();
      suppress.current = { id: drag.id, until: performance.now() + 1000 };
      pointer.current = null;
      cancelAnimationFrame(frame);
      setDragging(null);
      setPreview(null);
      current.current = latest.current.items;
    }
    window.addEventListener("pointermove", motion, { passive: false });
    window.addEventListener("pointerup", finish);
    window.addEventListener("pointercancel", finish);
    window.addEventListener("keydown", escape, true);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("pointermove", motion);
      window.removeEventListener("pointerup", finish);
      window.removeEventListener("pointercancel", finish);
      window.removeEventListener("keydown", escape, true);
    };
  }, []);

  const actions: InboxRailActions = {
    busy,
    dragging: dragging !== null,
    start(event, id) {
      if (event.button !== 0 || !event.isPrimary || saving.current) return;
      suppress.current = null;
      current.current = latest.current.items;
      pointer.current = {
        pointer: event.pointerId,
        id,
        x: event.clientX,
        y: event.clientY,
        startY: event.clientY,
        moved: false,
        baseline: latest.current.items,
      };
      event.currentTarget.setPointerCapture(event.pointerId);
    },
    consumeClick() {
      if (suppress.current && performance.now() < suppress.current.until) {
        suppress.current = null;
        return true;
      }
      return false;
    },
    keyboard(event, id) {
      if (
        !event.altKey ||
        !["ArrowUp", "ArrowDown", "Home", "End"].includes(event.key)
      )
        return;
      event.preventDefault();
      event.stopPropagation();
      const index = items.findIndex((item) => item.id === id);
      const target =
        event.key === "Home"
          ? 0
          : event.key === "End"
            ? items.length - 1
            : index + (event.key === "ArrowUp" ? -1 : 1);
      if (items[target]) changePosition(id, items[target].id);
    },
    color(id, color) {
      if (saving.current) return;
      setPreview(
        items.map((item) => (item.id === id ? { ...item, color } : item)),
      );
      void commit({ id, color });
    },
    position: changePosition,
  };
  return (
    <>
      <nav
        ref={nav}
        aria-label={mail("accounts")}
        className={styles.accountList}
        aria-busy={busy}
      >
        {(preview ?? items).map((inbox) => (
          <InboxAccount
            key={inbox.id}
            inbox={inbox}
            selected={selected === inbox.id}
            unread={unread}
            cachedUnread={unreadCounts[inbox.id]}
            rememberUnread={rememberUnread}
            customization={actions}
            positions={items}
            dragging={dragging === inbox.id}
          />
        ))}
      </nav>
      <span className={styles.railAnnouncement} role="status">
        {busy ? t("saving") : message}
      </span>
      <div
        ref={feedback}
        popover="auto"
        className={styles.railFailure}
        role="alert"
      >
        {failure && (
          <>
            <p>{t("saveFailed")}</p>
            <button
              type="button"
              disabled={busy}
              onClick={() => void commit(failure)}
            >
              {t("retryChange")}
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => setFailure(null)}
            >
              {t("cancel")}
            </button>
          </>
        )}
      </div>
    </>
  );
}
