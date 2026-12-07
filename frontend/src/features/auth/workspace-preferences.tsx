"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import Link from "next/link";
import { ArrowUpRight, Columns2, Rows3, Settings } from "lucide-react";
import { LanguageSwitcher } from "@/components/language-switcher";
import { RegionalFormatSelector } from "./regional-preference";
import { ThemeSwitcher } from "@/features/setup/theme-switcher";
import { changeLayout, useMailLayout } from "@/features/mail/layout-preference";
import { settingsRoutes } from "@/lib/workspace-routes";
import { InboxNavigationSettings } from "@/features/mail/inbox-navigation-settings";
import styles from "./workspace-preferences.module.css";

export function WorkspacePreferences({ userID }: { userID: string }) {
  const t = useTranslations();
  const layout = useMailLayout();
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const openedByHover = useRef(false);
  const closing = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const cancelClose = () => clearTimeout(closing.current);
  useEffect(() => () => clearTimeout(closing.current), []);
  function scheduleClose() {
    cancelClose();
    closing.current = setTimeout(() => {
      if (!root.current?.contains(document.activeElement))
        panel.current?.hidePopover();
    }, 180);
  }
  return (
    <div
      className={styles.root}
      ref={root}
      onPointerEnter={(event) => {
        if (!root.current?.contains(event.target as Node)) return;
        cancelClose();
        if (
          event.pointerType === "mouse" &&
          !panel.current?.matches(":popover-open")
        ) {
          openedByHover.current = true;
          panel.current?.showPopover();
        }
      }}
      onPointerLeave={(event) => {
        if (!root.current?.contains(event.target as Node)) return;
        if (event.pointerType === "mouse") scheduleClose();
      }}
    >
      <button
        ref={trigger}
        className={styles.trigger}
        type="button"
        popoverTarget="workspace-preferences"
        aria-label={t("Common.preferences")}
        title={t("Common.preferences")}
        aria-expanded={open}
        aria-controls="workspace-preferences"
        onClick={(event) => {
          event.preventDefault();
          cancelClose();
          if (openedByHover.current) {
            openedByHover.current = false;
            panel.current?.showPopover();
          } else panel.current?.togglePopover();
        }}
        onKeyDown={(event) => {
          if (event.key === "ArrowDown") {
            event.preventDefault();
            panel.current?.showPopover();
            panel.current
              ?.querySelector<HTMLElement>("select,button,a")
              ?.focus();
          }
        }}
      >
        <Settings size={19} aria-hidden="true" />
      </button>
      <div
        id="workspace-preferences"
        ref={panel}
        popover="auto"
        className={styles.panel}
        role="region"
        aria-label={t("Common.preferences")}
        onToggle={(event) => {
          setOpen(event.newState === "open");
          if (event.newState === "closed") openedByHover.current = false;
        }}
        onKeyDown={(event) => {
          if (!panel.current?.contains(event.target as Node)) return;
          if (event.key === "Escape") {
            event.preventDefault();
            event.stopPropagation();
            panel.current?.hidePopover();
            trigger.current?.focus();
          }
        }}
      >
        <h2>{t("Common.preferences")}</h2>
        <LanguageSwitcher />
        <RegionalFormatSelector />
        <ThemeSwitcher variant="slider" />
        <InboxNavigationSettings
          userID={userID}
          onOpen={() => panel.current?.hidePopover()}
          restoreFocus={() => trigger.current?.focus()}
        />
        <section className={styles.section}>
          <h3>{t("Mail.layout.label")}</h3>
          <div
            className={styles.layout}
            role="group"
            aria-label={t("Mail.layout.label")}
          >
            {(["rows", "split"] as const).map((value) => {
              const Icon = value === "rows" ? Rows3 : Columns2;
              return (
                <button
                  key={value}
                  aria-pressed={layout === value}
                  onClick={() => changeLayout(value)}
                >
                  <Icon size={16} aria-hidden="true" />
                  {t(`Mail.layout.${value}`)}
                </button>
              );
            })}
          </div>
        </section>
        <Link
          className={styles.settingsLink}
          href={settingsRoutes.inboxes}
          onClick={() => panel.current?.hidePopover()}
        >
          {t("Common.openSettings")}
          <ArrowUpRight size={16} aria-hidden="true" />
        </Link>
      </div>
    </div>
  );
}
