"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { Mail } from "lucide-react";
import { APIError, authRequest, leaveOnExpired } from "@/lib/api/auth";
import type { components } from "@/lib/api/schema";
import {
  all,
  base,
  type Connection,
  type Domain,
  sendingReady,
} from "@/features/providers/api";

import { Feedback, Field } from "./auth-forms";

type Mailbox = components["schemas"]["NotificationMailbox"];
type Settings = components["schemas"]["NotificationSenderSettings"];
const path = "/admin/notification-sender";

export function NotificationSettings({
  onProviders,
}: {
  onProviders: () => void;
}) {
  const t = useTranslations("Notifications");
  const common = useTranslations("Common");
  const [saved, setSaved] = useState<Settings | null>(null);
  const [connections, setConnections] = useState<Connection[] | null>(null);
  const [domains, setDomains] = useState<Domain[] | null>(null);
  const [connection, setConnection] = useState("");
  const [mailboxes, setMailboxes] = useState<Mailbox[] | null>(null);
  const [source, setSource] = useState("");
  const [domain, setDomain] = useState("");
  const [name, setName] = useState("");
  const [mode, setMode] = useState<"edit" | "disable" | null>(null);
  const [review, setReview] = useState(false);
  const [error, setError] = useState<APIError | null>(null);
  const [domainError, setDomainError] = useState<APIError | null>(null);
  const [pending, setPending] = useState(false);
  const [passwordMissing, setPasswordMissing] = useState(false);
  const [version, setVersion] = useState(0);
  const [domainVersion, setDomainVersion] = useState(0);
  const [done, setDone] = useState("");
  const busy = useRef(false);
  const trigger = useRef<HTMLButtonElement | null>(null);
  const success = useRef<HTMLParagraphElement | null>(null);
  const form = useRef<HTMLFormElement | null>(null);

  useEffect(() => {
    let active = true;
    Promise.all([authRequest<Settings>(path), all<Connection>(base)])
      .then(([settings, items]) => {
        if (active) {
          setSaved(settings);
          setConnections(items.filter((c) => c.status === "connected"));
          setError(null);
        }
      })
      .catch((e) => {
        if (active) setError(leaveOnExpired(e));
      });
    return () => {
      active = false;
    };
  }, [version]);

  const mailboxMode =
    connections?.find((c) => c.id === connection)?.provider !== "resend";
  useEffect(() => {
    if (!connection || mode !== "edit") return;
    if (mailboxMode) {
      let active = true;
      all<Mailbox>(`${base}/${connection}/notification-mailboxes`)
        .then((items) => {
          if (active) {
            setMailboxes(items);
            setDomainError(null);
          }
        })
        .catch((e) => {
          if (active) setDomainError(leaveOnExpired(e));
        });
      return () => {
        active = false;
      };
    }
    let active = true;
    all<Domain>(`${base}/${connection}/sender-domains`)
      .then((items) => {
        if (active) {
          setDomains(
            items.filter(
              (d) =>
                d.lifecycle === "active" && !d.error_code && sendingReady(d),
            ),
          );
          setDomainError(null);
        }
      })
      .catch((e) => {
        if (active) setDomainError(leaveOnExpired(e));
      });
    return () => {
      active = false;
    };
  }, [connection, mode, domainVersion, mailboxMode]);

  useEffect(() => {
    if (mode === "disable" || review)
      document.getElementById("notification-password")?.focus();
    else if (mode === "edit")
      (
        document.getElementById("notification-connection") ?? form.current
      )?.focus();
  }, [mode, review]);
  useEffect(() => {
    if (done) success.current?.focus();
  }, [done]);

  const address = mailboxMode
    ? (mailboxes?.find((b) => b.source_id === source)?.address ?? "")
    : name.trim().toLowerCase() && domains?.find((d) => d.id === domain)
      ? `${name.trim().toLowerCase()}@${domains.find((d) => d.id === domain)!.name}`
      : "";

  function open(next: "edit" | "disable", button: HTMLButtonElement) {
    trigger.current = button;
    const available = connections?.some((c) => c.id === saved?.connection_id);
    setConnection(available ? (saved?.connection_id ?? "") : "");
    setSource(available ? (saved?.source_id ?? "") : "");
    setMailboxes(null);
    setDomain(available ? (saved?.domain_id ?? "") : "");
    setName(saved?.local_part ?? "");
    setDomains(null);
    setDomainError(null);
    setError(null);
    setDone("");
    setReview(false);
    setPasswordMissing(false);
    setMode(next);
  }
  function cancel() {
    setMode(null);
    setReview(false);
    setError(null);
    setPasswordMissing(false);
    requestAnimationFrame(() =>
      document.getElementById(trigger.current?.id ?? "")?.focus(),
    );
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!saved || busy.current) return;
    if (mode === "edit" && !review) {
      if (
        !connection ||
        !address ||
        (!mailboxMode &&
          (!domain ||
            !/^[a-z0-9_%\-]+(?:\.[a-z0-9_%\-]+)*$/.test(
              name.trim().toLowerCase(),
            ) ||
            name.trim().length > 64))
      ) {
        setError(
          new APIError(
            "Invalid sender",
            400,
            {},
            "notification_sender_invalid",
          ),
        );
        return;
      }
      setError(null);
      setReview(true);
      return;
    }
    const password =
      new FormData(event.currentTarget)
        .get("notification-password")
        ?.toString() ?? "";
    if (!password) {
      setPasswordMissing(true);
      document.getElementById("notification-password")?.focus();
      return;
    }
    busy.current = true;
    setPending(true);
    setError(null);
    setPasswordMissing(false);
    try {
      const settings = await authRequest<Settings>(path, "PUT", {
        enabled: mode !== "disable",
        connection_id: connection,
        ...(mailboxMode
          ? { source_id: source }
          : { domain_id: domain, local_part: name }),
        version: saved.version,
        password,
      });
      setSaved(settings);
      setMode(null);
      setReview(false);
      setDone(mode === "disable" ? t("disabledSaved") : t("saved"));
    } catch (e) {
      setError(leaveOnExpired(e));
    } finally {
      busy.current = false;
      setPending(false);
    }
  }

  return (
    <div className="mfa-settings notification-settings">
      <section className="mfa-panel" aria-labelledby="notification-heading">
        <header className="mfa-panel-header">
          <h2 id="notification-heading">
            <Mail size={20} aria-hidden />
            {t("title")}
          </h2>
          {saved && (
            <span className="mfa-status">
              {t(
                saved.enabled
                  ? saved.ready
                    ? "enabled"
                    : "unavailable"
                  : "disabled",
              )}
            </span>
          )}
        </header>
        <Feedback
          message={
            mode === "edit" &&
            !review &&
            error?.code === "notification_sender_invalid"
              ? null
              : error
          }
        />
        {error?.code === "notification_settings_changed" && (
          <button
            className="secondary-button"
            onClick={() => {
              setMode(null);
              setSaved(null);
              setConnections(null);
              setError(null);
              setVersion((v) => v + 1);
            }}
          >
            {t("reload")}
          </button>
        )}
        {done && (
          <p ref={success} className="form-success" role="status" tabIndex={-1}>
            {done}
          </p>
        )}
        {!saved && !error && <p role="status">{common("loading")}</p>}
        {error && !saved && (
          <button
            className="secondary-button"
            onClick={() => {
              setError(null);
              setVersion((v) => v + 1);
            }}
          >
            {common("retry")}
          </button>
        )}
        {saved && !mode && (
          <>
            {saved.from_address && (
              <div className="notification-summary">
                <p className="notification-address">{saved.from_address}</p>
                <p className="muted">{saved.connection_name}</p>
              </div>
            )}
            {saved.enabled && !saved.ready && (
              <p className="muted">{t("checkConnection")}</p>
            )}
            <div className="notification-actions">
              <button
                id="notification-edit"
                className="secondary-button"
                onClick={(e) => open("edit", e.currentTarget)}
              >
                {t(saved.from_address ? "change" : "configure")}
              </button>
              {saved.enabled && (
                <button
                  id="notification-disable"
                  className="secondary-button"
                  onClick={(e) => open("disable", e.currentTarget)}
                >
                  {t("disable")}
                </button>
              )}
            </div>
          </>
        )}
        {mode && (
          <form
            ref={form}
            tabIndex={-1}
            noValidate
            className="auth-form"
            onSubmit={submit}
          >
            {mode === "edit" && !review ? (
              <>
                {connections?.length === 0 ? (
                  <>
                    <p>{t("noConnections")}</p>
                    <button
                      type="button"
                      className="secondary-button"
                      onClick={onProviders}
                    >
                      {t("manageConnections")}
                    </button>
                  </>
                ) : (
                  <>
                    <div className="form-field">
                      <label htmlFor="notification-connection">
                        {t("connection")}
                      </label>
                      <select
                        id="notification-connection"
                        value={connection}
                        onChange={(e) => {
                          setConnection(e.target.value);
                          setDomain("");
                          setSource("");
                          setMailboxes(null);
                          setDomains(null);
                          setDomainError(null);
                        }}
                      >
                        <option value="">{t("chooseConnection")}</option>
                        {connections?.map((c) => (
                          <option key={c.id} value={c.id}>
                            {c.name}
                          </option>
                        ))}
                      </select>
                    </div>
                    {connection && mailboxMode && (
                      <div className="form-field">
                        <label htmlFor="notification-mailbox">
                          {t("mailbox")}
                        </label>
                        <select
                          id="notification-mailbox"
                          value={source}
                          disabled={!mailboxes}
                          onChange={(e) => setSource(e.target.value)}
                        >
                          <option value="">
                            {!mailboxes
                              ? common("loading")
                              : t("chooseMailbox")}
                          </option>
                          {mailboxes?.map((b) => (
                            <option key={b.source_id} value={b.source_id}>
                              {b.address}
                            </option>
                          ))}
                        </select>
                        {mailboxes?.length === 0 && (
                          <p className="muted">{t("noMailboxes")}</p>
                        )}
                      </div>
                    )}
                    {connection && !mailboxMode && (
                      <>
                        <div className="form-field">
                          <label htmlFor="notification-domain">
                            {t("domain")}
                          </label>
                          <select
                            id="notification-domain"
                            value={domain}
                            disabled={!domains}
                            onChange={(e) => setDomain(e.target.value)}
                          >
                            <option value="">
                              {!domains ? common("loading") : t("chooseDomain")}
                            </option>
                            {domains?.map((d) => (
                              <option key={d.id} value={d.id}>
                                {d.name}
                              </option>
                            ))}
                          </select>
                        </div>
                        {domains?.length === 0 && (
                          <p className="muted">{t("noDomains")}</p>
                        )}
                      </>
                    )}
                    <Feedback message={domainError} />
                    {domainError && (
                      <button
                        type="button"
                        className="secondary-button"
                        onClick={() => {
                          setDomainError(null);
                          setDomainVersion((v) => v + 1);
                        }}
                      >
                        {common("retry")}
                      </button>
                    )}
                    {!mailboxMode && (
                      <div className="form-field">
                        <label htmlFor="notification-name">{t("name")}</label>
                        <input
                          id="notification-name"
                          value={name}
                          onChange={(e) => {
                            setName(e.target.value);
                            if (error?.code === "notification_sender_invalid")
                              setError(null);
                          }}
                          aria-invalid={
                            error?.code === "notification_sender_invalid"
                          }
                          aria-describedby={
                            error?.code === "notification_sender_invalid"
                              ? "notification-name-error"
                              : undefined
                          }
                          autoComplete="off"
                          autoCapitalize="none"
                          spellCheck={false}
                          maxLength={64}
                          placeholder="security"
                        />
                        <Feedback
                          id="notification-name-error"
                          message={
                            error?.code === "notification_sender_invalid"
                              ? error
                              : null
                          }
                        />
                      </div>
                    )}
                    {address && (
                      <output
                        className="notification-address"
                        htmlFor={
                          mailboxMode
                            ? "notification-mailbox"
                            : "notification-name notification-domain"
                        }
                      >
                        {address}
                      </output>
                    )}
                  </>
                )}
              </>
            ) : (
              <>
                <h3>{t(mode === "disable" ? "disable" : "confirm")}</h3>
                <p
                  className={
                    mode === "disable" ? "muted" : "notification-address"
                  }
                >
                  {mode === "disable" ? t("disableConsequence") : address}
                </p>
                <Field
                  name="notification-password"
                  label={t("password")}
                  type="password"
                  autoComplete="current-password"
                  error={
                    passwordMissing ? { code: "current_password" } : undefined
                  }
                />
              </>
            )}
            <div className="notification-actions">
              {(mode === "disable" || review || !!connections?.length) && (
                <button
                  id="notification-review"
                  type="submit"
                  className="primary-button"
                  aria-busy={pending}
                  disabled={pending || (mode === "edit" && !review && !address)}
                >
                  {pending
                    ? common("saving")
                    : t(
                        mode === "disable"
                          ? "disable"
                          : review
                            ? "save"
                            : "review",
                      )}
                </button>
              )}
              <button
                type="button"
                className="secondary-button"
                disabled={pending}
                onClick={() => {
                  if (review) {
                    setReview(false);
                    setError(null);
                    setPasswordMissing(false);
                    requestAnimationFrame(() =>
                      document.getElementById("notification-review")?.focus(),
                    );
                  } else cancel();
                }}
              >
                {common("cancel")}
              </button>
            </div>
          </form>
        )}
      </section>
    </div>
  );
}
