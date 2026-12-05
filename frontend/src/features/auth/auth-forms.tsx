"use client";

import { useTranslations, useLocale } from "next-intl";

import {
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import {
  ArrowRight,
  CircleAlert,
  Eye,
  EyeOff,
  LoaderCircle,
} from "lucide-react";
import {
  APIError,
  asAPIError,
  authRequest,
  type User,
  type FieldErrors,
  type FieldError,
} from "@/lib/api/auth";
import { ThemeSwitcher } from "@/features/setup/theme-switcher";
import Link from "next/link";
import { BrandLogo } from "@/components/brand/brand-logo";
import { LanguageSwitcher } from "@/components/language-switcher";
import { useErrorMessage, useFieldMessage } from "@/i18n/api-errors";

export function AuthFrame({ children }: { children: ReactNode }) {
  const t = useTranslations();
  return (
    <div className="auth-page">
      <a className="skip-link" href="#auth-main">
        {t("Common.skip")}
      </a>
      <header className="auth-header">
        <Link href="/" className="auth-brand">
          <BrandLogo />
        </Link>
        <div className="header-actions">
          <LanguageSwitcher />
          <ThemeSwitcher />
        </div>
      </header>
      <main id="auth-main" className="auth-main">
        {children}
      </main>
      <footer className="auth-footer">{t("Auth.footer")}</footer>
    </div>
  );
}

export function Feedback({
  message,
  id,
}: {
  message: APIError | string | null | undefined;
  id?: string;
}) {
  const errorMessage = useErrorMessage();
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (message) ref.current?.focus();
  }, [message]);
  if (!message) return null;
  return (
    <div id={id} ref={ref} className="form-feedback" role="alert" tabIndex={-1}>
      <CircleAlert size={18} aria-hidden="true" />
      <span>{errorMessage(message)}</span>
    </div>
  );
}

export function Field({
  name,
  label,
  type = "text",
  error: fieldError,
  hint,
  autoComplete,
  defaultValue,
  readOnly = false,
}: {
  name: string;
  label: string;
  type?: string;
  error?: FieldError;
  hint?: string;
  autoComplete?: string;
  defaultValue?: string;
  readOnly?: boolean;
}) {
  const t = useTranslations();
  const fieldMessage = useFieldMessage();
  const error = fieldMessage(fieldError);
  const [visible, setVisible] = useState(false);
  const locale = useLocale();
  const password = type === "password";
  return (
    <div className="form-field">
      <label htmlFor={name}>{label}</label>
      <div className="input-wrap">
        <input
          id={name}
          name={name}
          type={password && visible ? "text" : type}
          required={!readOnly}
          autoComplete={autoComplete}
          defaultValue={defaultValue}
          readOnly={readOnly}
          aria-invalid={Boolean(error)}
          aria-describedby={
            [hint && `${name}-hint`, error && `${name}-error`]
              .filter(Boolean)
              .join(" ") || undefined
          }
          className={password ? "password-input" : undefined}
        />
        {password && (
          <button
            className="password-toggle"
            type="button"
            aria-label={t(visible ? "Auth.hidePassword" : "Auth.showPassword", {
              label: label.toLocaleLowerCase(locale),
            })}
            aria-pressed={visible}
            onClick={() => setVisible(!visible)}
          >
            {visible ? (
              <EyeOff size={18} aria-hidden="true" />
            ) : (
              <Eye size={18} aria-hidden="true" />
            )}
          </button>
        )}
      </div>
      {hint && (
        <p className="field-hint" id={`${name}-hint`}>
          {hint}
        </p>
      )}
      {error && (
        <p className="field-error" id={`${name}-error`}>
          {error}
        </p>
      )}
    </div>
  );
}

export function SubmitButton({
  pending,
  children,
}: {
  pending: boolean;
  children: ReactNode;
}) {
  const t = useTranslations();
  return (
    <button
      className="primary-button"
      type="submit"
      disabled={pending}
      aria-busy={pending}
    >
      {pending ? (
        <>
          <LoaderCircle className="auth-spinner" size={17} aria-hidden="true" />
          {t("Common.wait")}
        </>
      ) : (
        <>
          {children}
          <ArrowRight size={17} aria-hidden="true" />
        </>
      )}
    </button>
  );
}

export function AccountForm({ setup }: { setup: boolean }) {
  const t = useTranslations();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<APIError | null>(null);
  const [fields, setFields] = useState<FieldErrors>({});
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const data = new FormData(event.currentTarget);
    const body = {
      email: data.get("email"),
      password: data.get("password"),
      ...(setup ? { name: data.get("name") } : {}),
    };
    setPending(true);
    setError(null);
    setFields({});
    try {
      await authRequest<{ user: User }>(
        setup ? "/setup/administrator" : "/auth/login",
        "POST",
        body,
      );
      window.location.replace("/");
    } catch (e) {
      setError(asAPIError(e));
      if (e instanceof APIError) setFields(e.fieldErrors);
      setPending(false);
    }
  }
  return (
    <AuthFrame>
      <section className="auth-content" aria-labelledby="account-heading">
        <div className="auth-intro">
          <h1 id="account-heading">
            {setup ? t("Auth.setupTitle") : t("Auth.loginTitle")}
          </h1>
          <p>{setup ? t("Auth.setupIntro") : t("Auth.loginIntro")}</p>
        </div>
        <form
          noValidate
          className="auth-form"
          onSubmit={submit}
          aria-busy={pending}
        >
          <Feedback message={error} />
          {setup && (
            <Field
              name="name"
              label={t("Common.name")}
              autoComplete="name"
              error={fields.name}
            />
          )}
          <Field
            name="email"
            label={t("Common.email")}
            type="email"
            autoComplete="username"
            error={fields.email}
          />
          <Field
            name="password"
            label={t("Common.password")}
            type="password"
            autoComplete={setup ? "new-password" : "current-password"}
            error={fields.password}
            hint={setup ? t("Auth.passwordHint") : undefined}
          />
          <SubmitButton pending={pending}>
            {setup ? t("Auth.createAdmin") : t("Auth.signIn")}
          </SubmitButton>
        </form>
        <p className="auth-note">
          {setup ? t("Auth.setupNote") : t("Auth.loginNote")}
        </p>
        {setup && (
          <a className="auth-status-link" href="/status">
            {t("Auth.checkConnections")}
          </a>
        )}
        {setup && error?.code === "setup_completed" && (
          <a href="/login">{t("Auth.goToLogin")}</a>
        )}
      </section>
    </AuthFrame>
  );
}

export function LinkForm({
  mode,
  token,
}: {
  mode: "invite" | "reset";
  token: string;
}) {
  const t = useTranslations();
  const [email, setEmail] = useState<string | null>(null);
  const [error, setError] = useState<APIError | null>(null);
  const [pending, setPending] = useState(false);
  const [fields, setFields] = useState<FieldErrors>({});
  useEffect(() => {
    let active = true;
    if (mode === "invite" && token) {
      authRequest<{ email: string }>("/auth/invitation", "POST", { token })
        .then((result) => {
          if (active) setEmail(result.email);
        })
        .catch((e) => {
          if (active) setError(asAPIError(e));
        });
    }
    return () => {
      active = false;
    };
  }, [mode, token]);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const data = new FormData(event.currentTarget);
    setPending(true);
    setError(null);
    setFields({});
    try {
      await authRequest(
        mode === "invite" ? "/auth/accept-invitation" : "/auth/reset-password",
        "POST",
        {
          token,
          password: data.get("password"),
          ...(mode === "invite" ? { name: data.get("name") } : {}),
        },
      );
      window.location.replace("/");
    } catch (e) {
      setError(asAPIError(e));
      if (e instanceof APIError) setFields(e.fieldErrors);
      setPending(false);
    }
  }
  const unavailable = !token || (mode === "invite" && !email);
  return (
    <AuthFrame>
      <section className="auth-content" aria-labelledby="link-heading">
        <div className="auth-intro">
          <h1 id="link-heading">
            {mode === "invite" ? t("Auth.joinTitle") : t("Auth.resetTitle")}
          </h1>
          <p>
            {mode === "invite" ? t("Auth.joinIntro") : t("Auth.resetIntro")}
          </p>
        </div>
        <Feedback message={!token ? "incomplete_link" : error} />
        {mode === "invite" && token && !email && !error && (
          <p role="status">{t("Auth.checkInvitation")}</p>
        )}
        {!unavailable && (
          <form
            noValidate
            className="auth-form"
            onSubmit={submit}
            aria-busy={pending}
          >
            {mode === "invite" && (
              <>
                <Field
                  name="email"
                  label={t("Common.email")}
                  type="email"
                  defaultValue={email ?? ""}
                  readOnly
                />
                <Field
                  name="name"
                  label={t("Common.name")}
                  autoComplete="name"
                  error={fields.name}
                />
              </>
            )}
            <Field
              name="password"
              label={t("Common.password")}
              type="password"
              autoComplete="new-password"
              error={fields.password}
              hint={t("Auth.passwordHint")}
            />
            <SubmitButton pending={pending}>
              {mode === "invite"
                ? t("Auth.createAccount")
                : t("Auth.resetPassword")}
            </SubmitButton>
          </form>
        )}
        <a className="auth-status-link" href="/login">
          {t("Auth.backToLogin")}
        </a>
      </section>
    </AuthFrame>
  );
}
