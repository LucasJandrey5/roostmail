"use client";

import {
  createContext,
  useContext,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import { createPortal } from "react-dom";
import { useTranslations } from "next-intl";
import { Search, SlidersHorizontal, X } from "lucide-react";
import { type SearchInput, mailViews } from "./api";
import styles from "./mail.module.css";

export const MailSearchTarget = createContext<HTMLElement | null>(null);

export function SearchControls({
  submit,
  active,
}: {
  submit: (input: SearchInput | null) => void;
  active: boolean;
}) {
  const t = useTranslations("Mail.search");
  const common = useTranslations("Mail");
  const form = useRef<HTMLFormElement>(null);
  const bar = useRef<HTMLDivElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const target = useContext(MailSearchTarget);

  function positionPanel() {
    if (!bar.current || !panel.current) return;
    const rect = bar.current.getBoundingClientRect();
    const viewport = window.visualViewport;
    const bottom =
      (viewport?.height ?? window.innerHeight) + (viewport?.offsetTop ?? 0);
    Object.assign(panel.current.style, {
      top: `${rect.bottom + 8}px`,
      left: `${Math.max(12, Math.min(rect.left, window.innerWidth - 412))}px`,
      width: `${Math.min(400, window.innerWidth - 24)}px`,
      maxHeight: `${Math.max(0, bottom - rect.bottom - 20)}px`,
    });
  }

  useEffect(() => {
    if (!open) return;
    window.addEventListener("resize", positionPanel);
    window.visualViewport?.addEventListener("resize", positionPanel);
    return () => {
      window.removeEventListener("resize", positionPanel);
      window.visualViewport?.removeEventListener("resize", positionPanel);
    };
  }, [open]);

  function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const value = (key: string) => String(data.get(key) ?? "").trim();
    const input: SearchInput = {
      q: value("q"),
      from: value("from"),
      to: value("to"),
      folder: value("folder"),
      unread: data.has("unread"),
      attachments: data.has("attachments"),
      sort: value("sort") === "newest" ? "newest" : "relevance",
    };
    if (value("after"))
      input.after = new Date(`${value("after")}T00:00:00`).toISOString();
    if (value("before")) {
      const end = new Date(`${value("before")}T00:00:00`);
      end.setDate(end.getDate() + 1);
      input.before = end.toISOString();
    }
    submit(
      Object.entries(input).some(([key, v]) => key !== "sort" && Boolean(v))
        ? input
        : null,
    );
    panel.current?.hidePopover();
  }
  if (!target) return null;
  return createPortal(
    <form
      ref={form}
      role="search"
      className={styles.searchControls}
      onSubmit={search}
      onInvalidCapture={(event) => {
        if (panel.current?.contains(event.target as Node)) {
          positionPanel();
          panel.current.showPopover();
        }
      }}
    >
      <div ref={bar} className={styles.searchLine}>
        <button
          type="submit"
          className={styles.searchIconButton}
          aria-label={t("submit")}
          title={t("submit")}
        >
          <Search size={18} aria-hidden="true" />
        </button>
        <input
          id="mail-search-query"
          aria-label={t("label")}
          name="q"
          type="search"
          maxLength={256}
          placeholder={t("placeholder")}
          aria-describedby="mail-search-hint"
          autoComplete="off"
          onKeyDown={(e) => {
            if (e.key === "Enter" && e.nativeEvent.isComposing)
              e.preventDefault();
          }}
        />
        {active && (
          <button
            className={styles.searchIconButton}
            type="button"
            aria-label={t("clear")}
            title={t("clear")}
            onClick={() => {
              form.current?.reset();
              submit(null);
              form.current?.querySelector<HTMLInputElement>("input")?.focus();
            }}
          >
            <X size={16} aria-hidden="true" />
          </button>
        )}
        <button
          type="button"
          className={styles.searchFilterButton}
          popoverTarget="mail-search-filters"
          aria-label={t("filters")}
          title={t("filters")}
          aria-expanded={open}
          aria-controls="mail-search-filters"
          onClick={positionPanel}
        >
          <SlidersHorizontal size={18} aria-hidden="true" />
        </button>
      </div>
      <p id="mail-search-hint" hidden>
        {t("hint")}
      </p>
      <div
        id="mail-search-filters"
        ref={panel}
        popover="auto"
        role="group"
        aria-label={t("filters")}
        className={styles.searchPopover}
        onToggle={(event) => setOpen(event.newState === "open")}
        onBlur={(event) => {
          if (
            event.relatedTarget &&
            !form.current?.contains(event.relatedTarget)
          ) {
            panel.current?.hidePopover();
          }
        }}
      >
        <div className={styles.searchFilters}>
          <label>
            {t("from")}
            <input name="from" type="email" maxLength={254} />
          </label>
          <label>
            {t("to")}
            <input name="to" type="email" maxLength={254} />
          </label>
          <label>
            {t("after")}
            <input name="after" type="date" />
          </label>
          <label>
            {t("before")}
            <input name="before" type="date" />
          </label>
          <label>
            {t("scope")}
            <select name="folder" defaultValue="">
              <option value="">{t("defaultScope")}</option>
              {mailViews.map((f) => (
                <option key={f} value={f}>
                  {common(`foldersNames.${f}`)}
                </option>
              ))}
            </select>
          </label>
          <label>
            {t("sort")}
            <select name="sort">
              <option value="relevance">{t("relevance")}</option>
              <option value="newest">{t("newest")}</option>
            </select>
          </label>
          <label className={styles.searchCheck}>
            <input type="checkbox" name="unread" />
            {t("unread")}
          </label>
          <label className={styles.searchCheck}>
            <input type="checkbox" name="attachments" />
            {t("attachments")}
          </label>
        </div>
        <div className={styles.searchActions}>
          <button className="primary-button" type="submit">
            {t("submit")}
          </button>
        </div>
      </div>
    </form>,
    target,
  );
}
