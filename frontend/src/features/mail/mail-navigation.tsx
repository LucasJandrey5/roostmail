"use client";

import { useEffect, useRef, useSyncExternalStore, type ReactNode } from "react";
import { useTranslations } from "next-intl";
import { X } from "lucide-react";
import Link from "next/link";
import { BrandLogo } from "@/components/brand/brand-logo";
import styles from "./mail.module.css";

const mobileQuery = "(max-width: 759px)";
const subscribe = (changed: () => void) => {
  const media = matchMedia(mobileQuery);
  media.addEventListener("change", changed);
  return () => media.removeEventListener("change", changed);
};

export function useMobileMail() {
  return useSyncExternalStore(
    subscribe,
    () => matchMedia(mobileQuery).matches,
    () => false,
  );
}

export function MailNavigation({
  children,
  open,
  close,
}: {
  children: ReactNode;
  open: boolean;
  close: () => void;
}) {
  const t = useTranslations("Mail");
  const mobile = useMobileMail();
  const panel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!mobile || !open) return;
    const previous = document.activeElement as HTMLElement | null;
    const surroundings = Array.from(
      panel.current?.parentElement?.children ?? [],
    ).filter(
      (node): node is HTMLElement =>
        node instanceof HTMLElement &&
        node !== panel.current &&
        !node.classList.contains(styles.backdrop),
    );
    const header = panel.current
      ?.closest(".main-shell")
      ?.querySelector<HTMLElement>(".topbar");
    if (header) surroundings.push(header);
    const priorInert = surroundings.map((node) => node.inert);
    surroundings.forEach((node) => {
      node.inert = true;
    });
    panel.current
      ?.querySelector<HTMLButtonElement>("[data-close-navigation]")
      ?.focus();
    return () => {
      surroundings.forEach((node, index) => {
        node.inert = priorInert[index];
      });
      previous?.focus({ preventScroll: true });
    };
  }, [mobile, open]);
  return (
    <>
      {mobile && open && (
        <button
          className={styles.backdrop}
          tabIndex={-1}
          aria-label={t("closeNavigation")}
          onClick={close}
        />
      )}
      <div
        ref={panel}
        className={styles.navigation}
        data-open={open}
        role={mobile && open ? "dialog" : undefined}
        aria-modal={mobile && open ? true : undefined}
        aria-label={mobile ? t("navigation") : undefined}
        inert={mobile && !open}
        onClickCapture={(event) => {
          if ((event.target as HTMLElement).closest("[data-nav-choice]"))
            close();
        }}
        onKeyDown={(event) => {
          if (!mobile || !open) return;
          if (event.key === "Escape") {
            event.preventDefault();
            close();
          }
          if (event.key !== "Tab") return;
          const focusable = Array.from(
            panel.current?.querySelectorAll<HTMLElement>(
              'button:not(:disabled),a[href],select,summary,[tabindex="0"]',
            ) ?? [],
          ).filter((node) => node.getClientRects().length > 0);
          const first = focusable[0],
            last = focusable.at(-1);
          if (event.shiftKey && document.activeElement === first) {
            event.preventDefault();
            last?.focus();
          } else if (!event.shiftKey && document.activeElement === last) {
            event.preventDefault();
            first?.focus();
          }
        }}
      >
        <button
          data-close-navigation
          className={styles.closeNavigation}
          onClick={close}
          aria-label={t("closeNavigation")}
        >
          <X size={18} aria-hidden="true" />
        </button>
        <div className={styles.drawerBrand}>
          <Link href="/" aria-label="RoostMail" data-nav-choice>
            <BrandLogo />
          </Link>
        </div>
        {children}
      </div>
    </>
  );
}
