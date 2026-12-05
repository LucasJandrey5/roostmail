"use client";

import { createPortal } from "react-dom";
import {
  useEffect,
  useId,
  useImperativeHandle,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
  type Ref,
} from "react";
import { useTranslations } from "next-intl";
import { Maximize2, Minimize2, Minus, X } from "lucide-react";
import styles from "../composer.module.css";

const query = "(max-width: 759px)";
const subscribe = (changed: () => void) => {
  const media = matchMedia(query);
  media.addEventListener("change", changed);
  return () => media.removeEventListener("change", changed);
};
const subscribeBody = () => () => {};
export type WindowHandle = { reveal: () => void };

function returnFocus(opener: HTMLElement | null) {
  const usable = (node: HTMLElement | null) =>
    node?.isConnected &&
    node.getClientRects().length &&
    !node.closest("[inert]");
  const target = usable(opener)
    ? opener
    : (document.querySelector<HTMLElement>("[data-list-heading]") ??
      document.querySelector<HTMLElement>("[data-compose-trigger]"));
  target?.focus({ preventScroll: true });
}

// The editor stays mounted while the native dialog is closed/minimized.
// Docked windows are nonmodal; expanded/mobile windows use native modal focus.
export function ComposerWindow({
  title,
  status,
  children,
  onClose,
  closeDisabled,
  ref,
}: {
  title: string;
  status: string;
  children: ReactNode;
  onClose: () => void;
  closeDisabled: boolean;
  ref?: Ref<WindowHandle>;
}) {
  const t = useTranslations("ComposerWindow");
  const d = useTranslations("Drafts");
  const id = useId();
  const container = useSyncExternalStore(
    subscribeBody,
    () => document.body,
    () => null,
  );
  const mobile = useSyncExternalStore(
    subscribe,
    () => matchMedia(query).matches,
    () => false,
  );
  const [mode, setMode] = useState<"normal" | "expanded" | "minimized">(
    "normal",
  );
  const previousMode = useRef<"normal" | "expanded">("normal");
  const dialog = useRef<HTMLDialogElement>(null);
  const opener = useRef<HTMLElement | null>(null);
  const lastField = useRef<HTMLElement | null>(null);
  const reveal = () => {
    setMode(previousMode.current);
    if (dialog.current?.open)
      (
        lastField.current ??
        dialog.current.querySelector<HTMLElement>(
          'input,textarea,select,[contenteditable="true"],button',
        )
      )?.focus({ preventScroll: true });
  };
  useImperativeHandle(ref, () => ({ reveal }));
  useEffect(() => {
    if (!container) return;
    opener.current = document.activeElement as HTMLElement | null;
    const node = dialog.current;
    return () => {
      node?.close();
      returnFocus(opener.current);
    };
  }, [container]);
  useEffect(() => {
    const node = dialog.current;
    if (!node) return;
    const focused = node.contains(document.activeElement)
      ? (document.activeElement as HTMLElement)
      : lastField.current;
    if (node.open) node.close();
    if (mode === "minimized") {
      returnFocus(opener.current);
      return;
    }
    previousMode.current = mode;
    if (mobile || mode === "expanded") node.showModal();
    else node.show();
    if (focused?.isConnected && node.contains(focused))
      focused.focus({ preventScroll: true });
  }, [mode, mobile, container]);
  useEffect(() => {
    if (!container || !mobile) return;
    const viewport = window.visualViewport;
    const update = () => {
      dialog.current?.style.setProperty(
        "--compose-viewport-height",
        `${viewport?.height ?? window.innerHeight}px`,
      );
      dialog.current?.style.setProperty(
        "--compose-viewport-top",
        `${viewport?.offsetTop ?? 0}px`,
      );
    };
    update();
    viewport?.addEventListener("resize", update);
    viewport?.addEventListener("scroll", update);
    return () => {
      viewport?.removeEventListener("resize", update);
      viewport?.removeEventListener("scroll", update);
    };
  }, [container, mobile]);
  if (!container) return null;
  const minimize = () => setMode("minimized");
  return createPortal(
    <>
      <dialog
        ref={dialog}
        className={styles.window}
        data-mode={mode}
        aria-label={t("title")}
        aria-modal={mobile || mode === "expanded" ? true : undefined}
        onFocusCapture={(event) => {
          if (
            event.target.matches(
              'input,textarea,select,[contenteditable="true"]',
            )
          )
            lastField.current = event.target;
        }}
        onCancel={(event) => {
          if (event.target !== event.currentTarget) return;
          event.preventDefault();
          minimize();
        }}
        onKeyDownCapture={(event) => {
          // ProseMirror consumes Escape for its own selection commands. Window
          // Escape takes precedence only in the body, never in nested dialogs.
          if (
            event.key === "Escape" &&
            event.target instanceof HTMLElement &&
            event.target.closest('[contenteditable="true"]') &&
            event.target.closest("dialog") === dialog.current
          ) {
            event.preventDefault();
            event.stopPropagation();
            minimize();
          }
        }}
        onKeyDown={(event) => {
          if (
            event.key === "Tab" &&
            (mobile || mode === "expanded") &&
            event.target instanceof HTMLElement &&
            event.target.closest("dialog") === dialog.current
          ) {
            const controls = Array.from(
              dialog.current?.querySelectorAll<HTMLElement>(
                'button:enabled,input:enabled,textarea:enabled,select:enabled,a[href],[contenteditable="true"],[tabindex="0"]',
              ) ?? [],
            ).filter((node) => node.getClientRects().length > 0);
            const first = controls[0],
              last = controls.at(-1);
            if (event.shiftKey && document.activeElement === first) {
              event.preventDefault();
              last?.focus();
            } else if (!event.shiftKey && document.activeElement === last) {
              event.preventDefault();
              first?.focus();
            }
          }
          if (
            event.key === "Escape" &&
            !event.defaultPrevented &&
            event.target instanceof HTMLElement &&
            event.target.closest("dialog") === dialog.current &&
            !event.target.matches("select")
          ) {
            event.preventDefault();
            event.stopPropagation();
            minimize();
          }
        }}
      >
        <header className={styles.windowHeader}>
          <h2 id={id} title={title}>
            {title}
          </h2>
          <div className={styles.windowControls}>
            <button
              type="button"
              aria-label={t("minimize")}
              title={t("minimize")}
              onClick={minimize}
            >
              <Minus size={17} aria-hidden="true" />
            </button>
            {!mobile && (
              <button
                type="button"
                aria-label={t(mode === "expanded" ? "restoreSize" : "expand")}
                title={t(mode === "expanded" ? "restoreSize" : "expand")}
                onClick={() =>
                  setMode(mode === "expanded" ? "normal" : "expanded")
                }
              >
                {mode === "expanded" ? (
                  <Minimize2 size={17} aria-hidden="true" />
                ) : (
                  <Maximize2 size={17} aria-hidden="true" />
                )}
              </button>
            )}
            <button
              type="button"
              aria-label={d("close")}
              title={d("close")}
              disabled={closeDisabled}
              onClick={onClose}
            >
              <X size={18} aria-hidden="true" />
            </button>
          </div>
        </header>
        {children}
      </dialog>
      {mode === "minimized" && (
        <aside className={styles.minimized} aria-label={t("minimized")}>
          <button
            type="button"
            className={styles.resume}
            onClick={reveal}
            aria-label={t("resume", { title })}
          >
            <strong>{title}</strong>
            <span role="status">{status}</span>
          </button>
          <button
            type="button"
            className={styles.miniClose}
            disabled={closeDisabled}
            onClick={onClose}
            aria-label={d("close")}
            title={d("close")}
          >
            <X size={18} aria-hidden="true" />
          </button>
        </aside>
      )}
    </>,
    container,
  );
}
