"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { ArrowLeft, Bell, ChevronRight, Plus } from "lucide-react";
import { APIError, authRequest, leaveOnExpired } from "@/lib/api/auth";
import { Feedback } from "@/features/auth/auth-forms";
import {
  ConnectionIdentity,
  SavedConnection,
  type ConnectionTab,
} from "./saved-connection";
import { HostingerMailboxSetup } from "./hostinger-mailbox-setup";
import { all, base, type Connection } from "./api";
import styles from "./providers.module.css";

type WorkspaceProps = {
  embedded?: boolean;
  refreshVersion?: number;
  onChanged?: () => void;
};

export function ProviderWorkspace(props: WorkspaceProps) {
  const selectedId = useSearchParams().get("connection");
  return (
    <ConnectionWorkspace
      key={selectedId ?? "list"}
      selectedId={selectedId}
      {...props}
    />
  );
}

function ConnectionWorkspace({
  selectedId,
  embedded = false,
  refreshVersion = 0,
  onChanged,
}: WorkspaceProps & { selectedId: string | null }) {
  const guidePage = usePathname() === "/settings/hostinger/add-mailbox";
  const t = useTranslations("Connections");
  const common = useTranslations("Common");
  const searchParams = useSearchParams();
  function destination(connectionId?: string) {
    const query = new URLSearchParams(searchParams.toString());
    query.delete("inbox");
    query.delete("connection");
    if (connectionId) query.set("connection", connectionId);
    return `/settings${query.size ? `?${query}` : ""}`;
  }
  const [items, setItems] = useState<Connection[] | null>(null);
  const [error, setError] = useState<APIError | null>(null);
  const [configured, setConfigured] = useState(false);
  const [version, setVersion] = useState(0);
  const [editing, setEditing] = useState<Connection | "new" | null>(null);
  const [pending, setPending] = useState(false);
  const [done, setDone] = useState("");
  const [activeTab, setActiveTab] = useState<ConnectionTab>("mailboxes");
  const [disconnecting, setDisconnecting] = useState(false);
  const busy = useRef(false);
  const trigger = useRef<HTMLButtonElement | null>(null);
  const feedback = useRef<HTMLParagraphElement | null>(null);
  const restoredFocus = useRef(false);
  const selected = items?.find((item) => item.id === selectedId);
  const inlineFeedback =
    selected &&
    (selected.provider !== "hostinger" || activeTab === "credentials");
  useEffect(() => {
    if (
      items &&
      !selectedId &&
      !restoredFocus.current &&
      window.location.hash
    ) {
      document.getElementById(window.location.hash.slice(1))?.focus();
      restoredFocus.current = true;
    }
  }, [items, selectedId]);
  useEffect(() => {
    let active = true;
    Promise.all([
      all<Connection>(base),
      authRequest<{ configured: boolean }>(base),
    ])
      .then(([connections, meta]) => {
        if (active) {
          setItems(connections);
          setConfigured(meta.configured);
          setError(null);
        }
      })
      .catch((e) => {
        if (active) setError(leaveOnExpired(e));
      });
    return () => {
      active = false;
    };
  }, [version, refreshVersion]);
  useEffect(() => {
    if (done) feedback.current?.focus();
    else if (editing === null) trigger.current?.focus();
  }, [done, editing]);
  function finish(message: string) {
    setEditing(null);
    setDone(message);
    setVersion((v) => v + 1);
    onChanged?.();
  }
  async function check(connection: Connection) {
    if (busy.current) return;
    busy.current = true;
    setPending(true);
    setError(null);
    setDone("");
    try {
      await authRequest(`${base}/${connection.id}/check`, "POST", {});
      finish(t("checked"));
    } catch (e) {
      setError(leaveOnExpired(e));
      setVersion((v) => v + 1);
    } finally {
      busy.current = false;
      setPending(false);
    }
  }
  if (guidePage)
    return (
      <HostingerMailboxSetup
        connection={selected?.provider === "hostinger" ? selected : undefined}
        loading={items === null && !error}
        error={error}
        retry={() => setVersion((value) => value + 1)}
      />
    );
  const Heading = embedded ? "h2" : "h1";
  return (
    <div className={`${styles.workspace} ${embedded ? styles.embedded : ""}`}>
      <header className={styles.pageHeader}>
        <Heading>{t("title")}</Heading>
        {configured && !selectedId && (
          <button
            className={embedded ? "secondary-button" : "primary-button"}
            disabled={pending || editing !== null}
            onClick={(event) => {
              trigger.current = event.currentTarget;
              setDone("");
              setEditing("new");
            }}
          >
            <Plus aria-hidden="true" />
            {t("add")}
          </button>
        )}
      </header>
      {selectedId && (
        <Link
          className={styles.backLink}
          href={`${destination()}#connection-${encodeURIComponent(selectedId)}`}
        >
          <ArrowLeft aria-hidden="true" />
          {t("backToInboxes")}
        </Link>
      )}
      <div className={styles.feedback}>
        {!inlineFeedback && <Feedback message={error} />}
        {done && !inlineFeedback && (
          <p ref={feedback} role="status" tabIndex={-1}>
            {done}
          </p>
        )}
        {items === null && !error && <p role="status">{common("loading")}</p>}
        {items === null && error && (
          <button
            className="secondary-button"
            onClick={() => setVersion((v) => v + 1)}
          >
            {common("retry")}
          </button>
        )}
        {items !== null && !configured && <p>{t("keyMissing")}</p>}
        {!selectedId && items?.length === 0 && <p>{t("empty")}</p>}
        {selectedId && items !== null && !selected && (
          <p role="status">{t("connectionMissing")}</p>
        )}
      </div>
      {editing === "new" && (
        <section className={styles.newConnection} aria-label={t("add")}>
          <ConnectionForm
            saved={finish}
            cancel={() => {
              setEditing(null);
            }}
          />
        </section>
      )}
      {selected && (
        <SavedConnection
          connection={selected}
          disabled={pending || editing !== null}
          pending={pending}
          onTabChange={setActiveTab}
          feedback={
            inlineFeedback && (
              <>
                <Feedback message={error} />
                {done && (
                  <p ref={feedback} role="status" tabIndex={-1}>
                    {done}
                  </p>
                )}
              </>
            )
          }
          onCheck={(event) => {
            trigger.current = event.currentTarget;
            void check(selected);
          }}
          onManage={(event) => {
            trigger.current = event.currentTarget;
            setDone("");
            setDisconnecting(false);
            setEditing(selected);
          }}
          onDisconnect={(event) => {
            trigger.current = event.currentTarget;
            setDone("");
            setDisconnecting(true);
            setEditing(selected);
          }}
        >
          {typeof editing === "object" && editing?.id === selected.id && (
            <ConnectionForm
              key={selected.id}
              connection={selected}
              initialDisconnect={disconnecting}
              saved={finish}
              cancel={() => setEditing(null)}
            />
          )}
        </SavedConnection>
      )}
      {!selectedId && items && items.length > 0 && (
        <p className={styles.selectionPrompt}>{t("selectConnection")}</p>
      )}
      {!selectedId &&
        (["hostinger", "resend"] as const).map((provider) => {
          const connections = items?.filter(
            (item) => item.provider === provider,
          );
          if (!connections?.length) return null;
          return (
            <section
              className={styles.connectionGroup}
              key={provider}
              aria-label={t(provider === "resend" ? "notices" : "mailTitle")}
            >
              {provider === "resend" && (
                <h2 className={styles.sectionHeading}>
                  <Bell aria-hidden="true" />
                  {t("notices")}
                </h2>
              )}
              <ul className={styles.connectionList}>
                {connections.map((connection) => (
                  <li key={connection.id}>
                    <Link
                      id={`connection-${connection.id}`}
                      className={styles.connectionChoice}
                      href={destination(connection.id)}
                      aria-labelledby={`choice-${connection.id}`}
                    >
                      <ConnectionIdentity
                        connection={connection}
                        titleId={`choice-${connection.id}`}
                      />
                      <span className={styles.choiceProvider}>
                        {provider === "hostinger" ? "Hostinger" : "Resend"}
                      </span>
                      <ChevronRight aria-hidden="true" />
                    </Link>
                  </li>
                ))}
              </ul>
            </section>
          );
        })}
    </div>
  );
}
function ConnectionForm({
  connection,
  initialDisconnect = false,
  saved,
  cancel,
}: {
  connection?: Connection;
  initialDisconnect?: boolean;
  saved: (message: string) => void;
  cancel: () => void;
}) {
  const t = useTranslations("Connections");
  const common = useTranslations("Common");
  const [error, setError] = useState<APIError | null>(null);
  const [pending, setPending] = useState(false);
  const [provider, setProvider] = useState<"hostinger" | "resend">(
    connection?.provider ?? "hostinger",
  );
  const [disconnecting, setDisconnecting] = useState(initialDisconnect);
  const [replacingKey, setReplacingKey] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const busy = useRef(false);
  useEffect(() => {
    form.current?.querySelector<HTMLInputElement>("input")?.focus();
  }, []);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy.current) return;
    busy.current = true;
    setPending(true);
    setError(null);
    const element = event.currentTarget;
    const data = new FormData(element);
    try {
      if (disconnecting) {
        await authRequest(`${base}/${connection!.id}/disconnect`, "POST", {
          password: data.get("password"),
        });
        saved(t("disconnected"));
      } else {
        await authRequest<Connection>(
          `${base}${connection ? `/${connection.id}` : ""}`,
          connection ? "PATCH" : "POST",
          {
            provider,
            name: data.get("name"),
            api_key: data.get("api_key"),
            password: data.get("password") || "",
          },
        );
        saved(t(provider === "hostinger" ? "hostingerSaved" : "saved"));
      }
    } catch (e) {
      setError(leaveOnExpired(e));
    } finally {
      for (const name of ["api_key", "password"]) {
        const input = element.elements.namedItem(name);
        if (input instanceof HTMLInputElement) {
          input.value = "";
          setReplacingKey(false);
        }
      }
      busy.current = false;
      setPending(false);
    }
  }
  return (
    <form ref={form} className={styles.form} onSubmit={submit}>
      <h3>
        {t(
          disconnecting ? "disconnectTitle" : connection ? "editTitle" : "add",
        )}
      </h3>
      {disconnecting ? (
        <p>{t("disconnectHelp")}</p>
      ) : (
        <>
          {!connection && (
            <label className={styles.field}>
              <span>{t("provider")}</span>
              <select
                value={provider}
                disabled={pending}
                onChange={(e) =>
                  setProvider(e.target.value as "hostinger" | "resend")
                }
              >
                <option value="hostinger">Hostinger</option>
                <option value="resend">{t("resendNotices")}</option>
              </select>
            </label>
          )}
          <label className={styles.field}>
            <span>{t("name")}</span>
            <input
              name="name"
              defaultValue={connection?.name ?? ""}
              placeholder={provider === "hostinger" ? "Hostinger" : undefined}
              required={provider === "resend"}
              maxLength={100}
              disabled={pending}
            />
          </label>
          <label className={styles.field}>
            <span>
              {t(
                connection
                  ? "replacementKey"
                  : provider === "hostinger"
                    ? "hostingerToken"
                    : "apiKey",
              )}
            </span>
            <input
              name="api_key"
              type="password"
              autoComplete="new-password"
              required={!connection}
              onChange={(event) =>
                setReplacingKey(Boolean(event.currentTarget.value))
              }
              maxLength={provider === "hostinger" ? 4096 : 512}
              disabled={pending}
            />
          </label>
          <details className={styles.formHelp}>
            <summary>{t("credentialHelp")}</summary>
            <p>{t(provider === "hostinger" ? "hostingerHelp" : "keyHelp")}</p>
          </details>
        </>
      )}
      {connection && (
        <label className={styles.field}>
          <span>{t("password")}</span>
          <input
            name="password"
            type="password"
            autoComplete="current-password"
            required={disconnecting || replacingKey}
            disabled={pending}
          />
        </label>
      )}
      <Feedback message={error} />
      <div className={styles.actions}>
        <button className="primary-button" disabled={pending}>
          {pending
            ? common("saving")
            : t(disconnecting ? "disconnect" : "save")}
        </button>
        <button
          type="button"
          className="secondary-button"
          disabled={pending}
          onClick={cancel}
        >
          {common("cancel")}
        </button>
        {connection &&
          connection.status !== "disconnected" &&
          !disconnecting && (
            <button
              type="button"
              className="secondary-button"
              disabled={pending}
              onClick={() => {
                setDisconnecting(true);
                setError(null);
                form.current?.reset();
                setTimeout(
                  () =>
                    form.current
                      ?.querySelector<HTMLInputElement>('[name="password"]')
                      ?.focus(),
                  0,
                );
              }}
            >
              {t("disconnect")}
            </button>
          )}
      </div>
    </form>
  );
}
