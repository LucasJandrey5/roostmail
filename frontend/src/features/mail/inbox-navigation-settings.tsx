"use client";

import { useEffect, useRef, useState, type PointerEvent } from "react";
import { createPortal } from "react-dom";
import { useTranslations } from "next-intl";
import { GripVertical, X } from "lucide-react";
import { authRequest, leaveOnExpired } from "@/lib/api/auth";
import { loadInboxes, type Inbox } from "./api";
import type { components } from "@/lib/api/schema";
import colors from "./inbox-colors.module.css";
import styles from "./inbox-navigation-settings.module.css";

type Color = components["schemas"]["InboxNavigationColor"];
const palette: Color[] = [
  "neutral",
  "blue",
  "violet",
  "green",
  "amber",
  "rose",
  "teal",
  "orange",
  "slate",
];
export const navigationChanged = "roostmail-inbox-navigation-changed";

function move(items: Inbox[], source: string, target: string) {
  const from = items.findIndex((item) => item.id === source);
  const to = items.findIndex((item) => item.id === target);
  if (from < 0 || to < 0 || from === to) return items;
  const next = [...items];
  next.splice(to, 0, next.splice(from, 1)[0]);
  return next;
}

export function InboxNavigationSettings({
  userID,
  onOpen,
  restoreFocus,
}: {
  userID: string;
  onOpen: () => void;
  restoreFocus: () => void;
}) {
  const t = useTranslations("InboxNavigation");
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        className={styles.open}
        type="button"
        onClick={() => {
          onOpen();
          setOpen(true);
        }}
      >
        {t("open")}
      </button>
      {open &&
        createPortal(
          <NavigationEditor
            userID={userID}
            close={() => {
              setOpen(false);
              requestAnimationFrame(restoreFocus);
            }}
          />,
          document.body,
        )}
    </>
  );
}

function NavigationEditor({
  userID,
  close,
}: {
  userID: string;
  close: () => void;
}) {
  const t = useTranslations("InboxNavigation");
  const dialog = useRef<HTMLDialogElement>(null);
  const list = useRef<HTMLOListElement>(null);
  const lifetime = useRef<AbortController | null>(null);
  const [items, setItems] = useState<Inbox[]>([]);
  const current = useRef(items);
  useEffect(() => {
    current.current = items;
  }, [items]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<
    "load" | "save" | "denied" | "tooMany" | null
  >(null);
  const [version, setVersion] = useState(0);
  const [pending, setPending] = useState(false);
  const saving = useRef(false);
  const [dirty, setDirty] = useState(false);
  const [defaults, setDefaults] = useState(false);
  const [picked, setPicked] = useState<string | null>(null);
  const baseline = useRef<Inbox[]>([]);
  const [announcement, announce] = useState("");
  const pointer = useRef<{
    id: number;
    inbox: string;
    x: number;
    y: number;
    moved: boolean;
  } | null>(null);
  const suppressClick = useRef(false);
  const dragY = useRef(0);

  useEffect(() => {
    dialog.current?.showModal();
  }, []);
  useEffect(() => {
    const controller = new AbortController();
    lifetime.current = controller;
    async function load() {
      const all: Inbox[] = [];
      const cursors = new Set<string>();
      let cursor = "";
      do {
        const page = await loadInboxes(cursor, controller.signal);
        all.push(...page.items);
        if (all.length > 1000) throw new Error("tooMany");
        cursor = page.next_cursor ?? "";
        if (cursor && cursors.has(cursor))
          throw new Error("Invalid pagination");
        cursors.add(cursor);
      } while (cursor);
      if (new Set(all.map((item) => item.id)).size !== all.length)
        throw new Error("Invalid pagination");
      if (!controller.signal.aborted) setItems(all);
    }
    load()
      .catch((e) => {
        if (!controller.signal.aborted) {
          leaveOnExpired(e);
          setError(
            e instanceof Error && e.message === "tooMany" ? "tooMany" : "load",
          );
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [userID, version]);

  function reorder(source: string, target: string) {
    const next = move(current.current, source, target);
    if (next === current.current) return;
    current.current = next;
    setItems(next);
    setDirty(true);
    setDefaults(false);
    const index = next.findIndex((item) => item.id === source);
    announce(
      t("moved", {
        name: next[index].name,
        position: index + 1,
        total: next.length,
      }),
    );
  }

  // Pointer events cover mouse, pen and touch. The rest of the list can scroll.
  useEffect(() => {
    let frame = 0;
    function updatePosition() {
      const drag = pointer.current;
      const bounds = list.current?.getBoundingClientRect();
      if (!drag?.moved || !bounds || !list.current) return;
      const delta =
        dragY.current < bounds.top + 40
          ? -12
          : dragY.current > bounds.bottom - 40
            ? 12
            : 0;
      if (delta) list.current.scrollTop += delta;
      const rows = Array.from(
        list.current.querySelectorAll<HTMLElement>("[data-inbox-row]"),
      );
      const target = rows.reduce<HTMLElement | null>((nearest, row) => {
        const distance = Math.abs(
          row.getBoundingClientRect().top +
            row.offsetHeight / 2 -
            dragY.current,
        );
        if (!nearest) return row;
        const other = Math.abs(
          nearest.getBoundingClientRect().top +
            nearest.offsetHeight / 2 -
            dragY.current,
        );
        return distance < other ? row : nearest;
      }, null);
      if (target?.dataset.inboxRow) {
        const next = move(current.current, drag.inbox, target.dataset.inboxRow);
        if (next !== current.current) {
          current.current = next;
          setItems(next);
          setDirty(true);
          setDefaults(false);
        }
      }
      frame = requestAnimationFrame(updatePosition);
    }
    function motion(event: globalThis.PointerEvent) {
      const drag = pointer.current;
      if (!drag || event.pointerId !== drag.id) return;
      dragY.current = event.clientY;
      if (
        !drag.moved &&
        Math.hypot(event.clientX - drag.x, event.clientY - drag.y) > 6
      ) {
        baseline.current = current.current;
        drag.moved = true;
        setPicked(drag.inbox);
        frame = requestAnimationFrame(updatePosition);
      }
      if (drag.moved) event.preventDefault();
    }
    function finish(event: globalThis.PointerEvent) {
      const drag = pointer.current;
      if (!drag || event.pointerId !== drag.id) return;
      cancelAnimationFrame(frame);
      pointer.current = null;
      if (drag.moved) {
        suppressClick.current = true;
        setPicked(null);
        const index = current.current.findIndex(
          (item) => item.id === drag.inbox,
        );
        if (index >= 0)
          announce(
            t("moved", {
              name: current.current[index].name,
              position: index + 1,
              total: current.current.length,
            }),
          );
      }
      if (event.type === "pointercancel") {
        setItems(baseline.current);
        current.current = baseline.current;
        setPicked(null);
      }
    }
    window.addEventListener("pointermove", motion, { passive: false });
    window.addEventListener("pointerup", finish);
    window.addEventListener("pointercancel", finish);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("pointermove", motion);
      window.removeEventListener("pointerup", finish);
      window.removeEventListener("pointercancel", finish);
    };
  }, [t]);

  function startPointer(event: PointerEvent<HTMLButtonElement>, id: string) {
    if (event.button !== 0 || !event.isPrimary) return;
    suppressClick.current = false;
    pointer.current = {
      id: event.pointerId,
      inbox: id,
      x: event.clientX,
      y: event.clientY,
      moved: false,
    };
    dragY.current = event.clientY;
    event.currentTarget.setPointerCapture(event.pointerId);
  }

  async function save() {
    const controller = lifetime.current;
    if (!controller || controller.signal.aborted || saving.current) return;
    saving.current = true;
    setPending(true);
    setError(null);
    try {
      await authRequest<void>(
        "/inboxes/navigation",
        "PUT",
        {
          items: defaults
            ? []
            : items.map((item) => ({
                inbox_id: item.id,
                color: item.color ?? "neutral",
              })),
        },
        controller.signal,
        undefined,
        userID,
      );
      if (!controller.signal.aborted) {
        window.dispatchEvent(
          new CustomEvent(navigationChanged, { detail: userID }),
        );
        close();
      }
    } catch (e) {
      if (!controller.signal.aborted) {
        const failure = leaveOnExpired(e);
        setError([401, 403, 404].includes(failure.status) ? "denied" : "save");
        if ([401, 403, 404].includes(failure.status)) {
          setItems([]);
          setDirty(false);
        }
      }
    } finally {
      saving.current = false;
      if (!controller.signal.aborted) setPending(false);
    }
  }

  return (
    <dialog
      ref={dialog}
      className={styles.dialog}
      aria-labelledby="inbox-navigation-title"
      aria-describedby="inbox-navigation-hint"
      onKeyDown={(event) => event.stopPropagation()}
      onCancel={(event) => {
        event.preventDefault();
        if (pending) return;
        if (picked) {
          pointer.current = null;
          suppressClick.current = true;
          setItems(baseline.current);
          current.current = baseline.current;
          setPicked(null);
          announce(t("moveCancelled"));
          return;
        }
        close();
      }}
    >
      <header className={styles.header}>
        <h2 id="inbox-navigation-title">{t("title")}</h2>
        <button
          type="button"
          className={styles.close}
          disabled={pending}
          aria-label={t("cancel")}
          onClick={close}
        >
          <X size={20} aria-hidden="true" />
        </button>
      </header>
      <p id="inbox-navigation-hint" className={styles.hint}>
        {t("hint")}
      </p>
      <p id="inbox-navigation-keyboard" className={styles.instructions}>
        {t("instructions")}
      </p>
      {loading && <p role="status">{t("loading")}</p>}
      {error && (
        <p role="alert" className={styles.feedback}>
          {t(
            error === "tooMany"
              ? "tooMany"
              : error === "denied"
                ? "denied"
                : error === "load"
                  ? "loadFailed"
                  : "saveFailed",
          )}
          {["load", "denied"].includes(error) && (
            <button
              type="button"
              className="secondary-button"
              onClick={() => {
                setLoading(true);
                setError(null);
                setDirty(false);
                setVersion((v) => v + 1);
              }}
            >
              {t("retry")}
            </button>
          )}
        </p>
      )}
      {!loading && !error && items.length === 0 && <p>{t("empty")}</p>}
      <ol ref={list} className={styles.list} aria-label={t("list")}>
        {items.map((item, index) => (
          <li
            key={item.id}
            data-inbox-row={item.id}
            data-picked={picked === item.id || undefined}
            className={styles.row}
          >
            <button
              type="button"
              className={styles.handle}
              disabled={pending}
              aria-label={t("drag", { name: item.name })}
              aria-pressed={picked === item.id}
              aria-describedby="inbox-navigation-keyboard"
              onPointerDown={(event) => startPointer(event, item.id)}
              onClick={(event) => {
                if (suppressClick.current && event.detail > 0) {
                  suppressClick.current = false;
                  return;
                }
                if (picked) {
                  reorder(picked, item.id);
                  baseline.current = current.current;
                  setPicked(null);
                } else {
                  baseline.current = current.current;
                  setPicked(item.id);
                  announce(t("picked", { name: item.name }));
                }
              }}
              onKeyDown={(event) => {
                if (event.key === " " || event.key === "Enter") {
                  event.preventDefault();
                  if (event.repeat) return;
                  if (picked) {
                    reorder(picked, item.id);
                    baseline.current = current.current;
                    setPicked(null);
                  } else {
                    baseline.current = current.current;
                    setPicked(item.id);
                    announce(t("picked", { name: item.name }));
                  }
                  return;
                }
                if (event.key === "Tab") {
                  setPicked(null);
                  return;
                }
                if (
                  picked !== item.id ||
                  !["ArrowUp", "ArrowDown", "Home", "End"].includes(event.key)
                )
                  return;
                event.preventDefault();
                const next =
                  event.key === "Home"
                    ? 0
                    : event.key === "End"
                      ? items.length - 1
                      : index + (event.key === "ArrowUp" ? -1 : 1);
                if (items[next]) reorder(item.id, items[next].id);
                requestAnimationFrame(() => {
                  list.current
                    ?.querySelector<HTMLElement>(
                      `[data-inbox-row="${item.id}"] button`,
                    )
                    ?.focus();
                });
              }}
            >
              <GripVertical size={20} aria-hidden="true" />
            </button>
            <span
              className={`${styles.preview} ${colors.circle}`}
              data-color={item.color ?? "neutral"}
              aria-hidden="true"
            >
              {(item.name || item.address).slice(0, 2).toUpperCase()}
            </span>
            <span className={styles.identity}>
              <strong title={item.name}>{item.name}</strong>
              <span title={item.address}>{item.address}</span>
            </span>
            <select
              aria-label={t("colorFor", { name: item.name })}
              disabled={pending}
              value={item.color ?? "neutral"}
              onChange={(event) => {
                setItems(
                  items.map((box) =>
                    box.id === item.id
                      ? { ...box, color: event.target.value as Color }
                      : box,
                  ),
                );
                setDirty(true);
                setDefaults(false);
              }}
            >
              {palette.map((color) => (
                <option key={color} value={color}>
                  {t(`colors.${color}`)}
                </option>
              ))}
            </select>
          </li>
        ))}
      </ol>
      <p role="status" aria-live="polite" className={styles.announcement}>
        {announcement}
      </p>
      <footer className={styles.footer}>
        <button
          type="button"
          className={styles.reset}
          disabled={
            loading ||
            pending ||
            error === "load" ||
            error === "denied" ||
            error === "tooMany"
          }
          onClick={() => {
            setItems(
              [...items]
                .sort((a, b) => a.id.localeCompare(b.id))
                .map((item) => ({ ...item, color: "neutral" })),
            );
            setDefaults(true);
            setDirty(true);
            setPicked(null);
            announce(t("resetPreview"));
          }}
        >
          {t("reset")}
        </button>
        <div>
          <button
            type="button"
            className="secondary-button"
            disabled={pending}
            onClick={close}
          >
            {t("cancel")}
          </button>
          <button
            type="button"
            className="primary-button"
            disabled={loading || pending || !dirty || error === "denied"}
            onClick={() => void save()}
          >
            {pending ? t("saving") : t("save")}
          </button>
        </div>
      </footer>
    </dialog>
  );
}
