"use client";

import {
  useEffect,
  useId,
  useRef,
  useState,
  type MouseEvent,
  type ReactNode,
} from "react";
import { useFormatter, useTranslations } from "next-intl";
import {
  Activity,
  Bell,
  CircleCheck,
  CircleX,
  Inbox,
  KeyRound,
  LockKeyhole,
  Plug,
  RefreshCw,
  Settings2,
  ShieldAlert,
  Unplug,
} from "lucide-react";
import { useErrorMessage } from "@/i18n/api-errors";
import type { Connection } from "./api";
import { ConnectionInboxCreation } from "./connection-inbox-creation";
import { HostingerConnection } from "./hostinger-connection";
import styles from "./providers.module.css";

const tabs = ["mailboxes", "credentials", "diagnostics"] as const;
export type ConnectionTab = (typeof tabs)[number];
const tabIcons = {
  mailboxes: Inbox,
  credentials: KeyRound,
  diagnostics: Activity,
};

export function ConnectionIdentity({
  connection,
  titleId,
  focusTitle = false,
}: {
  connection: Connection;
  titleId: string;
  focusTitle?: boolean;
}) {
  const t = useTranslations("Connections");
  const heading = useRef<HTMLHeadingElement>(null);
  const ProviderIcon = connection.provider === "hostinger" ? Plug : Bell;
  const StatusIcon = {
    connected: CircleCheck,
    unavailable: CircleX,
    restricted: ShieldAlert,
    disconnected: Unplug,
  }[connection.status];
  useEffect(() => {
    if (focusTitle) heading.current?.focus();
  }, [focusTitle]);
  return (
    <div className={styles.identity}>
      <span className={styles.providerIcon}>
        <ProviderIcon aria-hidden="true" />
      </span>
      <div>
        <h2 id={titleId} ref={heading} tabIndex={focusTitle ? -1 : undefined}>
          {connection.name}
        </h2>
        <p className={styles.connectionStatus}>
          <StatusIcon aria-hidden="true" />
          {t(`states.${connection.status}`)}
        </p>
      </div>
    </div>
  );
}

export function SavedConnection({
  connection,
  disabled,
  pending,
  onCheck,
  onManage,
  onDisconnect,
  onTabChange,
  feedback,
  children,
}: {
  connection: Connection;
  disabled: boolean;
  pending: boolean;
  onCheck: (event: MouseEvent<HTMLButtonElement>) => void;
  onManage: (event: MouseEvent<HTMLButtonElement>) => void;
  onDisconnect: (event: MouseEvent<HTMLButtonElement>) => void;
  onTabChange: (tab: ConnectionTab) => void;
  feedback: ReactNode;
  children: ReactNode;
}) {
  const t = useTranslations("Connections");
  const common = useTranslations("Common");
  const format = useFormatter();
  const errorMessage = useErrorMessage();
  const id = useId();
  const [tab, setTab] = useState<ConnectionTab>("mailboxes");
  const buttons = useRef<
    Partial<Record<ConnectionTab, HTMLButtonElement | null>>
  >({});
  const mail = connection.provider === "hostinger";
  function selectTab(value: ConnectionTab) {
    setTab(value);
    onTabChange(value);
  }

  return (
    <article aria-labelledby={`${id}-title`}>
      <header className={styles.connectionHeader}>
        <ConnectionIdentity
          connection={connection}
          titleId={`${id}-title`}
          focusTitle
        />
        <button
          className="secondary-button"
          disabled={disabled}
          onClick={(event) => {
            selectTab("credentials");
            onManage(event);
          }}
        >
          <Settings2 aria-hidden="true" />
          {t("manage")}
        </button>
      </header>
      {connection.error_code && (
        <p role="alert" className={styles.connectionError}>
          {errorMessage(connection.error_code)}
        </p>
      )}
      {!mail && <ConnectionInboxCreation connection={connection} />}
      {mail && (
        <div
          className={styles.tabs}
          role="tablist"
          aria-label={t("tabsFor", { name: connection.name })}
        >
          {tabs.map((value, index) => {
            const Icon = tabIcons[value];
            return (
              <button
                key={value}
                type="button"
                role="tab"
                id={`${id}-${value}-tab`}
                aria-controls={`${id}-${value}`}
                aria-selected={tab === value}
                tabIndex={tab === value ? 0 : -1}
                disabled={Boolean(children) && value !== "credentials"}
                ref={(element) => {
                  buttons.current[value] = element;
                }}
                onClick={() => selectTab(value)}
                onKeyDown={(event) => {
                  if (children) return;
                  const next =
                    event.key === "ArrowRight"
                      ? tabs[(index + 1) % tabs.length]
                      : event.key === "ArrowLeft"
                        ? tabs[(index + tabs.length - 1) % tabs.length]
                        : event.key === "Home"
                          ? tabs[0]
                          : event.key === "End"
                            ? tabs[tabs.length - 1]
                            : null;
                  if (next) {
                    event.preventDefault();
                    selectTab(next);
                    buttons.current[next]?.focus();
                  }
                }}
              >
                <Icon aria-hidden="true" />
                {t(value)}
              </button>
            );
          })}
        </div>
      )}
      {mail && (
        <HostingerConnection id={connection.id} tab={tab} panelPrefix={id} />
      )}
      <section
        className={styles.tabPanel}
        id={`${id}-credentials`}
        role={mail ? "tabpanel" : undefined}
        aria-labelledby={mail ? `${id}-credentials-tab` : undefined}
        hidden={mail && tab !== "credentials"}
        tabIndex={mail ? 0 : undefined}
      >
        <h3 className={styles.sectionHeading}>
          <KeyRound aria-hidden="true" />
          {t("credentials")}
        </h3>
        <div className={styles.credentialCard}>
          <div className={styles.credentialVerification}>
            <div className={styles.credentialState}>
              <h4>{t(`states.${connection.status}`)}</h4>
              <p>{t(`credentialStates.${connection.status}`)}</p>
            </div>
            {connection.status !== "disconnected" && (
              <button
                className="secondary-button"
                disabled={disabled}
                aria-busy={pending}
                onClick={onCheck}
              >
                <RefreshCw aria-hidden="true" />
                {t(pending ? "checking" : "check")}
              </button>
            )}
          </div>
          <dl className={styles.credentialMetadata}>
            <div>
              <dt>{t("provider")}</dt>
              <dd>{mail ? "Hostinger" : "Resend"}</dd>
            </div>
            <div>
              <dt>{t("fingerprintLabel")}</dt>
              <dd>
                <code>{connection.fingerprint || common("unavailable")}</code>
              </dd>
            </div>
            <div>
              <dt>{t("lastChecked")}</dt>
              <dd>
                {connection.last_checked_at ? (
                  <time dateTime={connection.last_checked_at}>
                    {format.dateTime(new Date(connection.last_checked_at), {
                      dateStyle: "medium",
                      timeStyle: "short",
                    })}
                  </time>
                ) : (
                  t("neverChecked")
                )}
              </dd>
            </div>
          </dl>
          <div className={styles.credentialFeedback}>{feedback}</div>
          <p className={styles.credentialPrivacy}>
            <LockKeyhole aria-hidden="true" />
            {t("credentialPrivacy")}
          </p>
        </div>
        <section
          className={styles.credentialManagement}
          aria-labelledby={`${id}-management`}
        >
          <div>
            <h4 id={`${id}-management`}>{t("credentialSettings")}</h4>
            <p>{t("credentialSettingsHelp")}</p>
          </div>
          <div className={styles.actions}>
            <button
              className="secondary-button"
              disabled={disabled}
              onClick={onManage}
            >
              <Settings2 aria-hidden="true" />
              {t("editCredentials")}
            </button>
            {connection.status !== "disconnected" && (
              <button
                className="secondary-button"
                disabled={disabled}
                onClick={onDisconnect}
              >
                <Unplug aria-hidden="true" />
                {t("disconnect")}
              </button>
            )}
          </div>
          <p className={styles.disconnectNote}>{t("disconnectHelp")}</p>
        </section>
        {children}
      </section>
    </article>
  );
}
