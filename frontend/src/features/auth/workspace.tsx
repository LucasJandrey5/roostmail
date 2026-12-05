"use client";

import { clearDraftRecovery, keepOnlyDraftOwner } from "@/lib/draft-recovery";

import { useTranslations, useLocale } from "next-intl";

import { usePathname, useRouter } from "next/navigation";
import {
  settingsRoutes,
  settingsView,
  type SettingsView,
} from "@/lib/workspace-routes";
import { MailWorkspace } from "@/features/mail/mail-workspace";
import mailStyles from "@/features/mail/mail.module.css";
import { MailSearchTarget } from "@/features/mail/search-controls";

import { InboxWorkspace } from "@/features/inboxes/inbox-workspace";
import { ProviderWorkspace } from "@/features/providers/provider-workspace";

import { useEffect, useState, type FormEvent } from "react";
import {
  Check,
  ChevronRight,
  Copy,
  Inbox,
  KeyRound,
  ListChecks,
  Mail,
  Plug,
  LogOut,
  Settings,
  Users,
  X,
} from "lucide-react";
import {
  APIError,
  type FieldErrors,
  authRequest,
  leaveOnExpired,
  type Invitation,
  type LoginAttempt,
  type User,
} from "@/lib/api/auth";
import { WorkspacePreferences } from "./workspace-preferences";
import { LanguageSwitcher } from "@/components/language-switcher";
import { ThemeSwitcher } from "@/features/setup/theme-switcher";
import Link from "next/link";
import { BrandLogo } from "@/components/brand/brand-logo";
import type messages from "../../../messages/en.json";
import { Feedback, Field, SubmitButton } from "./auth-forms";
import { MFASettings } from "./totp";
import { NotificationSettings } from "./notification-settings";

type View = "mail" | SettingsView;

function date(value: string, locale: string) {
  return new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(value));
}

export function Workspace({ user }: { user: User }) {
  useEffect(() => {
    keepOnlyDraftOwner(user.id);
  }, [user.id]);
  const t = useTranslations();
  const router = useRouter();
  const requested = settingsView(usePathname());
  const view: View =
    requested === "inboxes" ||
    requested === "account" ||
    (user.role === "admin" &&
      (requested === "team" ||
        requested === "audit" ||
        requested === "providers"))
      ? requested
      : requested
        ? "inboxes"
        : "mail";
  function navigate(next: View) {
    const url = new URL(window.location.href);
    url.pathname = next === "mail" ? "/" : settingsRoutes[next];
    url.searchParams.delete("settings");
    url.searchParams.delete("view");
    url.searchParams.delete("folder");
    url.searchParams.delete("thread");
    if (next !== "providers") url.searchParams.delete("connection");
    url.searchParams.delete("inbox");
    router.push(url.pathname + url.search);
  }
  const [error, setError] = useState<APIError | null>(null);
  const [signingOut, setSigningOut] = useState(false);
  const [searchTarget, setSearchTarget] = useState<HTMLDivElement | null>(null);
  const titles = {
    mail: t("Mail.title"),
    inboxes: t("Common.inboxes"),
    team: t("Common.team"),
    audit: t("Common.audit"),
    account: t("Common.account"),
    providers: t("Connections.title"),
  };
  async function logout() {
    if (signingOut) return;
    setSigningOut(true);
    setError(null);
    try {
      await authRequest("/auth/logout", "POST");
      clearDraftRecovery();
      window.location.replace("/login");
    } catch (e) {
      setError(leaveOnExpired(e));
      setSigningOut(false);
    }
  }
  const navigation = [
    { id: "mail" as View, title: t("Mail.title"), icon: Mail },
    { id: "inboxes" as View, title: t("Common.inboxes"), icon: Inbox },
    ...(user.role === "admin"
      ? [
          { id: "team" as View, title: t("Common.team"), icon: Users },
          { id: "audit" as View, title: t("Common.audit"), icon: ListChecks },
          {
            id: "providers" as View,
            title: t("Connections.title"),
            icon: Plug,
          },
        ]
      : []),
    { id: "account" as View, title: t("Common.account"), icon: Settings },
  ];
  return (
    <div
      className={`workspace signed-in-workspace ${view === "mail" ? mailStyles.shell : ""}`}
    >
      <a className="skip-link" href="#workspace-main">
        {t("Common.skip")}
      </a>
      {view === "mail" && (
        <div className={mailStyles.sidebarBrand}>
          <Link href="/" aria-label="RoostMail">
            <BrandLogo />
          </Link>
        </div>
      )}
      {view !== "mail" && (
        <aside className="sidebar" aria-label={t("Common.navigation")}>
          <Link href="/" className="brand">
            <BrandLogo />
          </Link>
          <nav aria-label={t("Common.sections")}>
            {navigation.map((item) => (
              <button
                key={item.id}
                className={`nav-link ${view === item.id ? "active" : ""}`}
                aria-current={view === item.id ? "page" : undefined}
                onClick={() => navigate(item.id)}
              >
                <item.icon size={17} aria-hidden="true" />
                {item.title}
                {view === item.id && (
                  <ChevronRight
                    size={14}
                    className="nav-arrow"
                    aria-hidden="true"
                  />
                )}
              </button>
            ))}
          </nav>
          <div className="sidebar-bottom account-summary">
            <strong>{user.name}</strong>
            <span>{user.email}</span>
            <span>
              {user.role === "admin"
                ? t("Common.admin")
                : t("Common.teamMember")}
            </span>
            <button className="sign-out" onClick={logout} disabled={signingOut}>
              <LogOut size={16} aria-hidden="true" />
              {signingOut ? t("Common.signingOut") : t("Common.signOut")}
            </button>
          </div>
        </aside>
      )}
      <div className="main-shell">
        <header className="topbar">
          {view === "mail" ? (
            <div ref={setSearchTarget} className={mailStyles.topbarSearch} />
          ) : (
            <div className="breadcrumb">
              <strong>{titles[view]}</strong>
            </div>
          )}
          <div
            className={`header-actions ${view === "mail" ? "" : "workspace-controls"}`}
          >
            <button
              className="mobile-sign-out"
              onClick={logout}
              disabled={signingOut}
              aria-label={t("Common.signOut")}
              title={t("Common.signOut")}
            >
              <LogOut size={18} aria-hidden="true" />
            </button>
            {view === "mail" ? (
              <WorkspacePreferences />
            ) : (
              <>
                <LanguageSwitcher compact />
                <ThemeSwitcher />
                <Link
                  href={settingsRoutes.inboxes}
                  className="workspace-settings"
                  aria-label={t("Common.settings")}
                  title={t("Common.settings")}
                >
                  <Settings size={19} aria-hidden="true" />
                </Link>
              </>
            )}
          </div>
        </header>
        <main id="workspace-main" className="main-content account-content">
          <Feedback message={error} />
          {view === "mail" && (
            <MailSearchTarget.Provider value={searchTarget}>
              <MailWorkspace
                user={user}
                configure={() => navigate("inboxes")}
              />
            </MailSearchTarget.Provider>
          )}
          {view === "inboxes" && <InboxWorkspace user={user} />}
          {view === "team" && user.role === "admin" && <Team />}
          {view === "audit" && user.role === "admin" && <Audit />}
          {view === "account" && (
            <Account user={user} onProviders={() => navigate("providers")} />
          )}
          {view === "providers" && user.role === "admin" && (
            <ProviderWorkspace />
          )}
        </main>
      </div>
    </div>
  );
}

function Team() {
  const t = useTranslations();
  const locale = useLocale();
  const [data, setData] = useState<{
    users: User[];
    invitations: Invitation[];
  } | null>(null);
  const [error, setError] = useState<APIError | null>(null);
  const [version, setVersion] = useState(0);
  const [pending, setPending] = useState(false);
  const [loading, setLoading] = useState(true);
  const [fields, setFields] = useState<FieldErrors>({});
  const [link, setLink] = useState("");
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    let active = true;
    Promise.all([
      authRequest<{ users: User[] }>("/admin/users"),
      authRequest<{ invitations: Invitation[] }>("/admin/invitations"),
    ])
      .then(([users, invitations]) => {
        if (active) setData({ ...users, ...invitations });
      })
      .catch((e) => {
        if (active) setError(leaveOnExpired(e));
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [version]);
  function refresh() {
    setLoading(true);
    setError(null);
    setVersion((v) => v + 1);
  }
  async function invite(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const form = event.currentTarget;
    const email = new FormData(form).get("email");
    setPending(true);
    setError(null);
    setLink("");
    setFields({});
    setCopied(false);
    try {
      const result = await authRequest<{ token: string }>(
        "/admin/invitations",
        "POST",
        { email },
      );
      setLink(
        `${window.location.origin}/invite#token=${encodeURIComponent(result.token)}`,
      );
      form.reset();
      refresh();
    } catch (e) {
      setError(leaveOnExpired(e));
      if (e instanceof APIError) setFields(e.fieldErrors);
    } finally {
      setPending(false);
    }
  }
  async function update(path: string, method: string, body?: unknown) {
    if (pending) return;
    setPending(true);
    setError(null);
    try {
      await authRequest(path, method, body);
      refresh();
      setLink("");
    } catch (e) {
      setError(leaveOnExpired(e));
      if (e instanceof APIError) setFields(e.fieldErrors);
    } finally {
      setPending(false);
    }
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(link);
      setCopied(true);
    } catch {
      setError(
        new APIError("Copy invitation manually.", 0, {}, "copy_invitation"),
      );
    }
  }
  return (
    <>
      <div className="intro">
        <h1>{t("Team.title")}</h1>
        <p>{t("Team.intro")}</p>
      </div>
      <Feedback message={error} />
      <section className="team-invite" aria-labelledby="invite-heading">
        <h2 id="invite-heading">{t("Team.invite")}</h2>
        <form noValidate onSubmit={invite} className="invite-form">
          <Field
            name="email"
            label={t("Common.email")}
            type="email"
            autoComplete="email"
            error={fields.email}
          />
          <SubmitButton pending={pending}>
            {t("Team.createInvitation")}
          </SubmitButton>
        </form>
        <p className="field-hint">{t("Team.expiryHint")}</p>
      </section>
      {link && (
        <section
          className="invitation-result"
          aria-labelledby="invitation-result-heading"
        >
          <div className="section-title">
            <h2 id="invitation-result-heading">{t("Team.linkReady")}</h2>
            <button
              className="icon-button"
              aria-label={t("Team.dismiss")}
              onClick={() => setLink("")}
            >
              <X size={17} aria-hidden="true" />
            </button>
          </div>
          <p>{t("Team.oneTimeLink")}</p>
          <label htmlFor="invitation-link">{t("Team.link")}</label>
          <div className="copy-row">
            <input
              id="invitation-link"
              value={link}
              readOnly
              onFocus={(event) => event.currentTarget.select()}
            />
            <button className="secondary-button" onClick={copy}>
              {copied ? (
                <Check size={16} aria-hidden="true" />
              ) : (
                <Copy size={16} aria-hidden="true" />
              )}
              {copied ? t("Team.copied") : t("Team.copy")}
            </button>
          </div>
        </section>
      )}
      {!data && loading && <p role="status">{t("Team.loading")}</p>}
      {!data && error && (
        <button
          className="secondary-button"
          onClick={refresh}
          disabled={loading}
        >
          {t("Common.retry")}
        </button>
      )}
      {data && (
        <>
          <section className="data-section" aria-labelledby="members-heading">
            <div className="section-title">
              <h2 id="members-heading">{t("Team.members")}</h2>
              <button
                className="secondary-button"
                disabled={pending || loading}
                onClick={refresh}
              >
                {loading ? t("Team.refreshing") : t("Team.refresh")}
              </button>
            </div>
            <div className="table-scroll">
              <table>
                <caption className="sr-only">{t("Team.tableCaption")}</caption>
                <thead>
                  <tr>
                    <th scope="col">{t("Common.member")}</th>
                    <th scope="col">{t("Common.role")}</th>
                    <th scope="col">{t("Common.status")}</th>
                    <th scope="col">
                      <span className="sr-only">{t("Common.actions")}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {data.users.map((user) => (
                    <tr key={user.id}>
                      <td>
                        <strong>{user.name}</strong>
                        <span className="table-secondary">{user.email}</span>
                      </td>
                      <td>
                        {user.role === "admin"
                          ? t("Common.admin")
                          : t("Common.member")}
                      </td>
                      <td>
                        {user.active
                          ? t("Common.active")
                          : t("Common.inactive")}
                      </td>
                      <td>
                        {user.role === "member" && (
                          <button
                            className="secondary-button"
                            disabled={pending}
                            onClick={() =>
                              update(`/admin/users/${user.id}`, "PATCH", {
                                active: !user.active,
                              })
                            }
                          >
                            {user.active
                              ? t("Team.deactivate")
                              : t("Team.reactivate")}
                          </button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
          <section
            className="data-section"
            aria-labelledby="invitations-heading"
          >
            <h2 id="invitations-heading">{t("Team.recent")}</h2>
            {data.invitations.length === 0 ? (
              <p className="muted">{t("Team.empty")}</p>
            ) : (
              <ul className="invitation-list">
                {data.invitations.map((invite) => (
                  <li key={invite.id}>
                    <div>
                      <strong>{invite.email}</strong>
                      <span className="table-secondary">
                        {invite.accepted_at
                          ? t("Team.accepted")
                          : invite.revoked_at
                            ? t("Team.revoked")
                            : t("Team.expires", {
                                date: date(invite.expires_at, locale),
                              })}
                      </span>
                    </div>
                    {!invite.accepted_at && !invite.revoked_at && (
                      <button
                        className="secondary-button"
                        disabled={pending}
                        aria-label={t("Team.revokeLabel", {
                          email: invite.email,
                        })}
                        onClick={() =>
                          update(`/admin/invitations/${invite.id}`, "DELETE")
                        }
                      >
                        {t("Team.revoke")}
                      </button>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </section>
        </>
      )}
    </>
  );
}

function Audit() {
  const t = useTranslations();
  const locale = useLocale();
  const [attempts, setAttempts] = useState<LoginAttempt[] | null>(null);
  const [error, setError] = useState<APIError | null>(null);
  const [pending, setPending] = useState(false);
  const [hasMore, setHasMore] = useState(false);
  const [version, setVersion] = useState(0);
  useEffect(() => {
    let active = true;
    authRequest<{ attempts: LoginAttempt[] }>("/admin/login-attempts")
      .then((result) => {
        if (active) {
          setAttempts(result.attempts);
          setHasMore(result.attempts.length === 50);
        }
      })
      .catch((e) => {
        if (active) setError(leaveOnExpired(e));
      });
    return () => {
      active = false;
    };
  }, [version]);
  async function earlier() {
    if (!attempts?.length || pending) return;
    setPending(true);
    setError(null);
    try {
      const result = await authRequest<{ attempts: LoginAttempt[] }>(
        `/admin/login-attempts?before=${attempts.at(-1)?.id}`,
      );
      setAttempts([...attempts, ...result.attempts]);
      setHasMore(result.attempts.length === 50);
    } catch (e) {
      setError(leaveOnExpired(e));
    } finally {
      setPending(false);
    }
  }
  return (
    <>
      <div className="intro">
        <h1>{t("Audit.title")}</h1>
        <p>{t("Audit.intro")}</p>
      </div>
      <Feedback message={error} />
      <section className="data-section" aria-labelledby="attempts-heading">
        <div className="section-title">
          <h2 id="attempts-heading">{t("Audit.recent")}</h2>
          <button
            className="secondary-button"
            onClick={() => {
              setError(null);
              setVersion((v) => v + 1);
            }}
            disabled={pending}
          >
            {t("Common.refresh")}
          </button>
        </div>
        {!attempts && !error && <p role="status">{t("Audit.loading")}</p>}
        {attempts && attempts.length === 0 && (
          <p className="muted">{t("Audit.empty")}</p>
        )}
        {attempts && attempts.length > 0 && (
          <div className="table-scroll">
            <table>
              <caption className="sr-only">{t("Audit.caption")}</caption>
              <thead>
                <tr>
                  <th scope="col">{t("Audit.time")}</th>
                  <th scope="col">{t("Common.email")}</th>
                  <th scope="col">{t("Audit.result")}</th>
                  <th scope="col">{t("Audit.client")}</th>
                </tr>
              </thead>
              <tbody>
                {attempts.map((attempt) => (
                  <tr key={attempt.id}>
                    <td className="time-cell">
                      <time dateTime={attempt.occurred_at}>
                        {date(attempt.occurred_at, locale)}
                      </time>
                    </td>
                    <td>
                      {attempt.attempted_email ?? t("Audit.notProvided")}
                      <span className="table-secondary">
                        {t.has(
                          `Audit.reasons.${attempt.reason_code}` as `Audit.reasons.${keyof typeof messages.Audit.reasons}`,
                        )
                          ? t(
                              `Audit.reasons.${attempt.reason_code}` as `Audit.reasons.${keyof typeof messages.Audit.reasons}`,
                            )
                          : t("Audit.reasons.unknown")}
                      </span>
                    </td>
                    <td>
                      <span className="outcome">
                        {t.has(
                          `Audit.outcomes.${attempt.outcome}` as `Audit.outcomes.${keyof typeof messages.Audit.outcomes}`,
                        )
                          ? t(
                              `Audit.outcomes.${attempt.outcome}` as `Audit.outcomes.${keyof typeof messages.Audit.outcomes}`,
                            )
                          : t("Audit.outcomes.unknown")}
                      </span>
                    </td>
                    <td>
                      {attempt.ip_address ?? t("Audit.unavailable")}
                      <span
                        className="table-secondary agent-cell"
                        title={attempt.user_agent}
                      >
                        {attempt.user_agent || t("Audit.unknownClient")}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {hasMore && (
          <button
            className="secondary-button load-earlier"
            disabled={pending}
            onClick={earlier}
          >
            {pending ? t("Common.loading") : t("Audit.earlier")}
          </button>
        )}
      </section>
    </>
  );
}

function Account({
  user,
  onProviders,
}: {
  user: User;
  onProviders: () => void;
}) {
  const t = useTranslations();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<APIError | null>(null);
  const [fields, setFields] = useState<FieldErrors>({});
  const [done, setDone] = useState(false);
  async function change(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const form = event.currentTarget;
    const data = new FormData(form);
    setPending(true);
    setError(null);
    setFields({});
    setDone(false);
    try {
      await authRequest("/auth/change-password", "POST", {
        current_password: data.get("current_password"),
        password: data.get("password"),
      });
      form.reset();
      setDone(true);
    } catch (e) {
      setError(leaveOnExpired(e));
      if (e instanceof APIError) setFields(e.fieldErrors);
    } finally {
      setPending(false);
    }
  }
  return (
    <>
      <div className="intro">
        <h1>{t("Account.title")}</h1>
        <p>
          {user.name} · {user.email}
        </p>
      </div>
      <section className="account-password" aria-labelledby="password-heading">
        <h2 id="password-heading">
          <KeyRound size={19} aria-hidden="true" />
          {t("Account.change")}
        </h2>
        <p className="muted">{t("Account.sessionsHint")}</p>
        <form noValidate className="auth-form" onSubmit={change}>
          <Feedback message={error} />
          {done && (
            <p className="form-success" role="status">
              <Check size={17} aria-hidden="true" />
              {t("Account.updated")}
            </p>
          )}
          <Field
            name="current_password"
            label={t("Account.currentPassword")}
            type="password"
            autoComplete="current-password"
            error={fields.current_password}
          />
          <Field
            name="password"
            label={t("Account.newPassword")}
            type="password"
            autoComplete="new-password"
            error={fields.password}
            hint={t("Auth.passwordHint")}
          />
          <SubmitButton pending={pending}>{t("Account.update")}</SubmitButton>
        </form>
      </section>
      <MFASettings user={user} />
      {user.role === "admin" && (
        <NotificationSettings onProviders={onProviders} />
      )}
    </>
  );
}
