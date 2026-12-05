"use client";

import { useTranslations, useLocale } from "next-intl";

import { useEffect, useState } from "react";
import {
  Activity,
  CircleAlert,
  ArrowUpRight,
  BookOpen,
  Check,
  ChevronRight,
  CircleHelp,
  Database,
  LayoutDashboard,
  ListChecks,
  RefreshCw,
  Server,
  Workflow,
  Zap,
} from "lucide-react";
import { getReadiness, type Readiness } from "@/lib/api/health";
import { ThemeSwitcher } from "./theme-switcher";
import Link from "next/link";
import { BrandLogo } from "@/components/brand/brand-logo";
import { LanguageSwitcher } from "@/components/language-switcher";
import { asAPIError, type APIError } from "@/lib/api/auth";
import { useErrorMessage } from "@/i18n/api-errors";

type State = {
  report: Readiness | null;
  error: APIError | null;
  checking: boolean;
  checkedAt: Date | null;
};

export function SetupWorkspace() {
  const t = useTranslations();
  const locale = useLocale();
  const errorMessage = useErrorMessage();
  const services = [
    {
      key: "application",
      title: t("Status.application"),
      detail: t("Status.applicationDetail"),
      icon: Server,
    },
    {
      key: "postgresql",
      title: t("Status.storage"),
      detail: "PostgreSQL",
      icon: Database,
    },
    { key: "redis", title: t("Status.cache"), detail: "Redis", icon: Zap },
    {
      key: "worker",
      title: t("Status.worker"),
      detail: t("Status.heartbeat"),
      icon: Workflow,
    },
  ] as const;

  const [state, setState] = useState<State>({
    report: null,
    error: null,
    checking: true,
    checkedAt: null,
  });
  const [checkVersion, setCheckVersion] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    getReadiness(controller.signal)
      .then((report) => {
        if (!controller.signal.aborted)
          setState({
            report,
            error: null,
            checking: false,
            checkedAt: new Date(),
          });
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setState({
            report: null,
            error: asAPIError(error),
            checking: false,
            checkedAt: new Date(),
          });
        }
      });
    return () => controller.abort();
  }, [checkVersion]);

  const healthy = state.report?.status === "ok";
  const overall = state.checking
    ? t("Status.checkingAll")
    : healthy
      ? t("Status.connectedAll")
      : t("Status.attention");

  return (
    <div className="workspace">
      <a className="skip-link" href="#main">
        {t("Status.skip")}
      </a>
      <aside className="sidebar" aria-label={t("Common.navigation")}>
        <a className="brand" href="#main">
          <BrandLogo />
        </a>
        <nav aria-label={t("Status.sections")}>
          <a className="nav-link active" href="#main" aria-current="page">
            <LayoutDashboard size={17} aria-hidden="true" />
            {t("Common.overview")}
            <ChevronRight className="nav-arrow" size={14} aria-hidden="true" />
          </a>
          <a className="nav-link secondary" href="#connections">
            <Activity size={17} aria-hidden="true" />
            {t("Status.connections")}
          </a>
          <a className="nav-link secondary" href="#next-steps">
            <ListChecks size={17} aria-hidden="true" />
            {t("Status.nextSteps")}
          </a>
        </nav>
        <div className="sidebar-bottom">
          <a
            className="help-link"
            href="https://resend.com/docs/dashboard/receiving/introduction"
            target="_blank"
            rel="noreferrer"
          >
            <BookOpen size={16} aria-hidden="true" />
            {t("Status.guide")}
            <ArrowUpRight size={13} aria-hidden="true" />
          </a>
          <p>{t("Status.hosting")}</p>
        </div>
      </aside>
      <div className="main-shell">
        <header className="topbar">
          <div className="breadcrumb">
            <span>{t("Common.workspace")}</span>
            <ChevronRight size={13} aria-hidden="true" />
            <strong>{t("Common.setup")}</strong>
          </div>
          <div className="header-actions">
            <span className="preview-label">{t("Status.preview")}</span>
            <LanguageSwitcher />
            <ThemeSwitcher />
          </div>
        </header>
        <main className="main-content" id="main">
          <div className="intro">
            <h1>{t("Status.title")}</h1>
            <p>{t("Status.intro")}</p>
          </div>
          <div className="content-grid">
            <section id="connections" aria-labelledby="connections-heading">
              <div className="connection-panel">
                <div className="panel-heading">
                  <div>
                    <h2 id="connections-heading">
                      {t("Status.workspaceConnections")}
                    </h2>
                    <p>{t("Status.foundation")}</p>
                  </div>
                  <span className="connection-symbol">
                    <Activity size={17} aria-hidden="true" />
                  </span>
                </div>
                <ul
                  className="service-list"
                  aria-label={t("Status.serviceConnections")}
                >
                  {services.map(({ key, title, detail, icon: Icon }) => {
                    const result =
                      key === "application"
                        ? state.report
                          ? "ok"
                          : state.error
                            ? "unavailable"
                            : null
                        : state.report?.checks[key];
                    const label = state.checking
                      ? t("Status.checking")
                      : result === "ok"
                        ? t("Status.connected")
                        : t("Audit.unavailable");
                    return (
                      <li className="service-row" key={key} data-service={key}>
                        <div className="service-info">
                          <Icon
                            className="service-icon"
                            size={18}
                            aria-hidden="true"
                          />
                          <div>
                            <span className="service-name">{title}</span>
                            <span className="service-detail">{detail}</span>
                          </div>
                        </div>
                        <span
                          className={`service-state ${state.checking ? "pending" : result === "ok" ? "" : "failed"}`}
                        >
                          {state.checking ? (
                            <RefreshCw
                              className="checking-icon"
                              size={14}
                              aria-hidden="true"
                            />
                          ) : result === "ok" ? (
                            <Check size={14} aria-hidden="true" />
                          ) : (
                            <CircleAlert size={14} aria-hidden="true" />
                          )}
                          {label}
                        </span>
                      </li>
                    );
                  })}
                </ul>
                {state.error && (
                  <p className="error-message" role="alert">
                    {errorMessage(state.error)}
                  </p>
                )}
                <div className="panel-footer">
                  <p
                    className={`overall-state ${!state.checking && !healthy ? "failed" : ""}`}
                    role="status"
                    aria-live="polite"
                  >
                    {healthy && !state.checking && (
                      <Check size={14} aria-hidden="true" />
                    )}
                    {!healthy && !state.checking && (
                      <CircleAlert size={14} aria-hidden="true" />
                    )}
                    {overall}
                  </p>
                  <button
                    className="refresh-button"
                    disabled={state.checking}
                    aria-busy={state.checking}
                    onClick={() => {
                      setState((current) => ({
                        ...current,
                        checking: true,
                        error: null,
                      }));
                      setCheckVersion((current) => current + 1);
                    }}
                  >
                    <RefreshCw
                      className={state.checking ? "checking-icon" : ""}
                      size={13}
                      aria-hidden="true"
                    />
                    {t("Status.check")}
                  </button>
                </div>
              </div>
              <div className="foundation-note">
                <CircleHelp size={16} aria-hidden="true" />
                <p>{t("Status.note")}</p>
              </div>
            </section>
            <section
              className="next-panel"
              id="next-steps"
              aria-labelledby="next-heading"
            >
              <div className="next-heading">
                <h2 id="next-heading">{t("Status.whatNext")}</h2>
                <p>{t("Status.path")}</p>
              </div>
              <ol className="setup-steps">
                <li className="setup-step">
                  <div>
                    <h3>{t("Status.createAdmin")}</h3>
                    <p>{t("Status.manageHint")}</p>
                  </div>
                </li>
                <li className="setup-step">
                  <div>
                    <h3>{t("Status.connectEmail")}</h3>
                    <p>{t("Status.connectHint")}</p>
                  </div>
                </li>
                <li className="setup-step">
                  <div>
                    <h3>{t("Status.inviteTeam")}</h3>
                    <p>{t("Status.inviteHint")}</p>
                  </div>
                </li>
              </ol>
              <p className="next-note">
                {t.rich("Status.openNote", {
                  link: (chunks) => <Link href="/">{chunks}</Link>,
                })}
              </p>
            </section>
          </div>
          <footer className="main-footer">
            <span>{t("Status.footer")}</span>
            <span>
              {state.checkedAt
                ? t("Status.lastChecked", {
                    time: state.checkedAt.toLocaleTimeString(locale, {
                      hour: "2-digit",
                      minute: "2-digit",
                    }),
                  })
                : t("Status.waiting")}
            </span>
          </footer>
        </main>
      </div>
    </div>
  );
}
