"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useTranslations } from "next-intl";
import { Check, KeyRound, ShieldCheck, UsersRound } from "lucide-react";
import {
  authRequest,
  asAPIError,
  leaveOnExpired,
  APIError,
  type MFAState,
  type User,
} from "@/lib/api/auth";
import { AuthFrame, Feedback, Field, SubmitButton } from "./auth-forms";

function requiredProof(
  data: FormData,
  passwordField?: string,
  needsCode = true,
) {
  if (passwordField && !data.get(passwordField))
    return new APIError("Password required.", 400, {}, "mfa_password_required");
  if (needsCode && !String(data.get("code") ?? "").trim())
    return new APIError("Code required.", 400, {}, "mfa_code_required");
  return null;
}

function CodeField({
  name = "mfa-code",
  recovery = true,
}: {
  name?: string;
  recovery?: boolean;
}) {
  const t = useTranslations("MFA");
  return (
    <div className="form-field">
      <label htmlFor={name}>{t(recovery ? "codeOrRecovery" : "code")}</label>
      <input
        id={name}
        name="code"
        type="text"
        autoComplete="one-time-code"
        inputMode={recovery ? "text" : "numeric"}
        maxLength={recovery ? 40 : 6}
        required
      />
    </div>
  );
}

function RecoveryCodes({ codes }: { codes: string[] }) {
  const t = useTranslations("MFA");
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  function download() {
    const blob = new Blob(
      [`${t("recoveryFileTitle")}\n\n${codes.join("\n")}\n`],
      { type: "text/plain" },
    );
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "roostmail-recovery-codes.txt";
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  return (
    <section className="mfa-section" aria-labelledby="recovery-heading">
      <h2 id="recovery-heading" ref={heading} tabIndex={-1}>
        {t("saveCodes")}
      </h2>
      <p>{t("saveCodesHint")}</p>
      <ul className="recovery-codes">
        {codes.map((code) => (
          <li key={code}>
            <code>{code}</code>
          </li>
        ))}
      </ul>
      <div className="mfa-actions">
        <button className="secondary-button" onClick={download}>
          {t("download")}
        </button>
        <button
          className="primary-button"
          onClick={() => window.location.replace("/")}
        >
          {t("saved")}
        </button>
      </div>
    </section>
  );
}

function EnrollmentQR({ uri }: { uri: string }) {
  const t = useTranslations("MFA");
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    let active = true;
    import("qrcode")
      .then((module) => {
        if (active && canvas.current)
          return module.toCanvas(canvas.current, uri, {
            width: 200,
            margin: 4,
            errorCorrectionLevel: "M",
          });
      })
      .catch(() => {
        /* The manual setup key remains available without canvas. */
      });
    return () => {
      active = false;
    };
  }, [uri]);
  return (
    <canvas
      className="enrollment-qr"
      ref={canvas}
      role="img"
      aria-label={t("qrLabel")}
    />
  );
}

function Enrollment({ onCancel }: { onCancel?: () => void }) {
  const t = useTranslations();
  const [enrollment, setEnrollment] = useState<{
    secret: string;
    uri: string;
  } | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);
  const [error, setError] = useState<APIError | null>(null);
  const [pending, setPending] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const form = event.currentTarget;
    const data = new FormData(form);
    const missing = requiredProof(
      data,
      enrollment ? undefined : "mfa-password",
      !!enrollment,
    );
    if (missing) {
      setError(missing);
      return;
    }
    setPending(true);
    setError(null);
    try {
      if (!enrollment) {
        const result = await authRequest<{ secret: string; uri: string }>(
          "/auth/mfa/enroll",
          "POST",
          { password: data.get("mfa-password") },
        );
        form.reset();
        setEnrollment(result);
      } else {
        const result = await authRequest<{ recovery_codes: string[] }>(
          "/auth/mfa/confirm",
          "POST",
          { code: data.get("code") },
        );
        form.reset();
        setEnrollment(null);
        setCodes(result.recovery_codes);
      }
    } catch (e) {
      setError(asAPIError(e));
    } finally {
      setPending(false);
    }
  }
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (enrollment) heading.current?.focus();
  }, [enrollment]);
  if (codes) return <RecoveryCodes codes={codes} />;
  return (
    <div className="mfa-section">
      {enrollment && (
        <>
          <h2 ref={heading} tabIndex={-1}>
            {t("MFA.scanTitle")}
          </h2>
          <p>{t("MFA.scanHint")}</p>
          <EnrollmentQR uri={enrollment.uri} />
          <div className="form-field">
            <label htmlFor="totp-secret">{t("MFA.setupKey")}</label>
            <input
              id="totp-secret"
              readOnly
              value={enrollment.secret}
              autoComplete="off"
            />
          </div>
          <p className="field-hint">{t("MFA.enrollmentExpiry")}</p>
        </>
      )}
      <form className="auth-form" onSubmit={submit} noValidate>
        <Feedback message={error} />
        {error?.code === "unauthenticated" && (
          <a href="/login">{t("Auth.backToLogin")}</a>
        )}
        {enrollment ? (
          <CodeField recovery={false} />
        ) : (
          <Field
            name="mfa-password"
            label={t("Account.currentPassword")}
            type="password"
            autoComplete="current-password"
          />
        )}
        <SubmitButton pending={pending}>
          {t(enrollment ? "MFA.confirm" : "MFA.start")}
        </SubmitButton>
      </form>
      <div className="mfa-actions">
        {enrollment && (
          <button
            className="secondary-button"
            disabled={pending}
            onClick={() => {
              setEnrollment(null);
              setError(null);
            }}
          >
            {t("MFA.restart")}
          </button>
        )}
        {onCancel && (
          <button
            className="secondary-button"
            disabled={pending}
            onClick={onCancel}
          >
            {t("Common.cancel")}
          </button>
        )}
      </div>
    </div>
  );
}

export function MFAGate({ state }: { state: MFAState }) {
  const t = useTranslations();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<APIError | null>(null);
  async function verify(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const data = new FormData(event.currentTarget);
    const missing = requiredProof(data);
    if (missing) {
      setError(missing);
      return;
    }
    const code = data.get("code");
    setPending(true);
    setError(null);
    try {
      await authRequest("/auth/mfa/verify", "POST", { code });
      window.location.replace("/");
    } catch (e) {
      setError(asAPIError(e));
      setPending(false);
    }
  }
  async function signOut() {
    if (pending) return;
    setPending(true);
    setError(null);
    try {
      await authRequest("/auth/logout", "POST");
      window.location.replace("/login");
    } catch (e) {
      setError(asAPIError(e));
      setPending(false);
    }
  }
  return (
    <AuthFrame>
      <section className="auth-content">
        <div className="auth-intro">
          <h1>
            {t(
              state.state === "verify"
                ? "MFA.verifyTitle"
                : "MFA.requiredTitle",
            )}
          </h1>
          {state.state !== "verify" && <p>{t("MFA.requiredHint")}</p>}
        </div>
        {error?.code === "unauthenticated" && (
          <a href="/login">{t("Auth.backToLogin")}</a>
        )}
        {state.state === "verify" ? (
          <form className="auth-form" onSubmit={verify} noValidate>
            <Feedback message={error} />
            <CodeField />
            <SubmitButton pending={pending}>{t("MFA.verify")}</SubmitButton>
          </form>
        ) : (
          <Enrollment />
        )}
        {state.state !== "verify" && <Feedback message={error} />}
        <button
          className="secondary-button mfa-sign-out"
          disabled={pending}
          onClick={signOut}
        >
          {t("Common.signOut")}
        </button>
      </section>
    </AuthFrame>
  );
}

type MFAAction = "regenerate" | "disable" | "policy";

function ProofForm({
  action,
  required,
  pending,
  error,
  onSubmit,
  onCancel,
}: {
  action: MFAAction;
  required: boolean;
  pending: boolean;
  error: APIError | null;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
  onCancel: () => void;
}) {
  const t = useTranslations();
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);
  const title =
    action === "policy"
      ? required
        ? "MFA.requireConfirmTitle"
        : "MFA.optionalConfirmTitle"
      : action === "disable"
        ? "MFA.disableConfirmTitle"
        : "MFA.regenerateConfirmTitle";
  const hint =
    action === "policy"
      ? required
        ? "MFA.requireConfirmHint"
        : "MFA.optionalConfirmHint"
      : action === "disable"
        ? "MFA.disableConfirmHint"
        : "MFA.regenerateConfirmHint";
  const Heading = action === "policy" ? "h3" : "h4";
  return (
    <form
      className="auth-form mfa-proof"
      noValidate
      onSubmit={onSubmit}
      aria-labelledby={`${action}-heading`}
    >
      <div className="mfa-proof-intro">
        <Heading id={`${action}-heading`} ref={heading} tabIndex={-1}>
          {t(title)}
        </Heading>
        <p>{t(hint)}</p>
      </div>
      <Feedback message={error} />
      <Field
        name="mfa-confirm-password"
        label={t("Account.currentPassword")}
        type="password"
        autoComplete="current-password"
      />
      <CodeField name={`${action}-code`} />
      <div className="mfa-actions">
        <SubmitButton pending={pending}>
          {t(
            action === "policy"
              ? "MFA.savePolicy"
              : action === "disable"
                ? "MFA.disable"
                : "MFA.regenerate",
          )}
        </SubmitButton>
        <button
          type="button"
          className="secondary-button"
          disabled={pending}
          onClick={onCancel}
        >
          {t("Common.cancel")}
        </button>
      </div>
    </form>
  );
}

export function MFASettings({ user }: { user: User }) {
  const t = useTranslations();
  const [state, setState] = useState<MFAState | null>(null);
  const [required, setRequired] = useState(false);
  const [version, setVersion] = useState(0);
  const [enrolling, setEnrolling] = useState(false);
  const [action, setAction] = useState<MFAAction | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<APIError | null>(null);
  const [done, setDone] = useState(false);
  const [codes, setCodes] = useState<string[] | null>(null);
  const confirmation = useRef<HTMLParagraphElement>(null);
  const actionOrigin = useRef<HTMLButtonElement | null>(null);
  useEffect(() => {
    let active = true;
    authRequest<MFAState>("/auth/mfa")
      .then((result) => {
        if (active) {
          setState(result);
          setRequired(result.required);
        }
      })
      .catch((e) => {
        if (active) setError(leaveOnExpired(e));
      });
    return () => {
      active = false;
    };
  }, [version]);
  useEffect(() => {
    if (done) confirmation.current?.focus();
  }, [done]);
  useEffect(() => {
    if (enrolling) document.getElementById("mfa-password")?.focus();
  }, [enrolling]);
  function openAction(next: MFAAction, origin: HTMLButtonElement) {
    actionOrigin.current = origin;
    setError(null);
    setDone(false);
    setAction(next);
  }
  function cancelAction() {
    setAction(null);
    setError(null);
    requestAnimationFrame(() => {
      const id = actionOrigin.current?.id;
      if (id) document.getElementById(id)?.focus();
    });
  }
  async function mutate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending || !action) return;
    const form = event.currentTarget;
    const data = new FormData(form);
    const missing = requiredProof(data, "mfa-confirm-password");
    if (missing) {
      setError(missing);
      return;
    }
    setPending(true);
    setError(null);
    setDone(false);
    try {
      const policy = action === "policy";
      const result = await authRequest<{ recovery_codes?: string[] }>(
        policy
          ? "/admin/auth-policy"
          : `/auth/mfa/${action === "disable" ? "disable" : "recovery-codes"}`,
        policy ? "PUT" : "POST",
        {
          password: data.get("mfa-confirm-password"),
          code: data.get("code"),
          ...(policy ? { required } : {}),
        },
      );
      form.reset();
      setAction(null);
      if (result?.recovery_codes) setCodes(result.recovery_codes);
      else {
        setDone(true);
        setVersion((v) => v + 1);
      }
    } catch (e) {
      setError(asAPIError(e));
    } finally {
      setPending(false);
    }
  }
  const proof = (kind: MFAAction) =>
    action === kind && (
      <ProofForm
        action={kind}
        required={required}
        pending={pending}
        error={error}
        onSubmit={mutate}
        onCancel={cancelAction}
      />
    );
  if (codes)
    return (
      <section className="mfa-settings mfa-panel">
        <RecoveryCodes codes={codes} />
      </section>
    );
  return (
    <div className="mfa-settings">
      {!action && <Feedback message={error} />}
      {done && (
        <p
          ref={confirmation}
          role="status"
          tabIndex={-1}
          className="form-success"
        >
          <Check size={17} aria-hidden="true" />
          {t("MFA.savedSettings")}
        </p>
      )}
      <section className="mfa-panel" aria-labelledby="mfa-heading">
        <header className="mfa-panel-header">
          <div>
            <h2 id="mfa-heading">
              <ShieldCheck size={20} aria-hidden="true" />
              {t("MFA.title")}
            </h2>
          </div>
          {state && !enrolling && (
            <span className="mfa-status">
              {state.enrolled && <Check size={14} aria-hidden="true" />}
              {t(state.enrolled ? "MFA.activeStatus" : "MFA.inactiveStatus")}
            </span>
          )}
        </header>
        {!state ? (
          <button
            className="secondary-button"
            disabled={!error}
            aria-busy={!error}
            onClick={() => {
              setError(null);
              setVersion((v) => v + 1);
            }}
          >
            {t(error ? "Common.retry" : "Common.loading")}
          </button>
        ) : enrolling ? (
          <Enrollment
            onCancel={() => {
              setEnrolling(false);
              requestAnimationFrame(() =>
                document.getElementById("mfa-start")?.focus(),
              );
            }}
          />
        ) : (
          <>
            {!state.enrolled ? (
              <button
                id="mfa-start"
                className="primary-button"
                onClick={() => {
                  setError(null);
                  setEnrolling(true);
                }}
              >
                {t("MFA.start")}
              </button>
            ) : (
              <>
                <div className="mfa-setting-row">
                  <div className="mfa-row-summary">
                    <div>
                      <h3>
                        <KeyRound size={17} aria-hidden="true" />
                        {t("MFA.recoveryTitle")}
                      </h3>
                      <p>
                        {t("MFA.codesRemaining", {
                          count: state.recovery_codes_remaining,
                        })}
                      </p>
                    </div>
                    {action !== "regenerate" && (
                      <button
                        id="mfa-regenerate"
                        className="secondary-button"
                        disabled={!!action}
                        onClick={(e) =>
                          openAction("regenerate", e.currentTarget)
                        }
                      >
                        {t("MFA.regenerate")}
                      </button>
                    )}
                  </div>
                  {proof("regenerate")}
                </div>
                <div className="mfa-setting-row">
                  <div className="mfa-row-summary">
                    <div>
                      <h3>{t("MFA.authenticatorTitle")}</h3>
                      {state.required && (
                        <p id="mfa-disable-hint">{t("MFA.cannotDisable")}</p>
                      )}
                    </div>
                    {action !== "disable" && (
                      <button
                        id="mfa-disable"
                        className="secondary-button"
                        disabled={!!action || state.required}
                        aria-describedby={
                          state.required ? "mfa-disable-hint" : undefined
                        }
                        onClick={(e) => openAction("disable", e.currentTarget)}
                      >
                        {t("MFA.disable")}
                      </button>
                    )}
                  </div>
                  {proof("disable")}
                </div>
              </>
            )}
          </>
        )}
      </section>
      {state && user.role === "admin" && !enrolling && (
        <section
          className="mfa-panel mfa-policy"
          aria-labelledby="mfa-policy-heading"
        >
          <header className="mfa-panel-header">
            <div>
              <h2 id="mfa-policy-heading">
                <UsersRound size={20} aria-hidden="true" />
                {t("MFA.policyTitle")}
              </h2>
              <p>{t("MFA.policyHint")}</p>
            </div>
            <span className="mfa-status">
              {t("MFA.currentPolicy", {
                policy: t(
                  state.required ? "MFA.requiredStatus" : "MFA.optionalStatus",
                ),
              })}
            </span>
          </header>
          {action === "policy" ? (
            proof("policy")
          ) : (
            <>
              <fieldset
                className="mfa-policy-options"
                disabled={!state.enrolled || !!action}
              >
                <legend className="sr-only">{t("MFA.requirement")}</legend>
                {[false, true].map((value) => {
                  const name = value ? "required" : "optional";
                  return (
                    <label className="mfa-policy-option" key={name}>
                      <input
                        id={`totp-${name}`}
                        type="radio"
                        name="totp-policy"
                        value={name}
                        checked={required === value}
                        aria-labelledby={`totp-${name}-label`}
                        onChange={() => {
                          setRequired(value);
                          setDone(false);
                          setError(null);
                        }}
                      />
                      <span>
                        <strong id={`totp-${name}-label`}>
                          {t(
                            value ? "MFA.requiredStatus" : "MFA.optionalStatus",
                          )}
                        </strong>
                      </span>
                    </label>
                  );
                })}
              </fieldset>
              {!state.enrolled && (
                <p className="mfa-policy-notice">{t("MFA.enrollFirst")}</p>
              )}
              {state.enrolled && required !== state.required && (
                <div className="mfa-policy-footer">
                  <p>{t("MFA.unsavedPolicy")}</p>
                  <div className="mfa-actions">
                    <button
                      id="mfa-review-policy"
                      className="primary-button"
                      disabled={!!action}
                      onClick={(e) => openAction("policy", e.currentTarget)}
                    >
                      {t("MFA.reviewPolicy")}
                    </button>
                    <button
                      className="secondary-button"
                      disabled={!!action}
                      onClick={() => {
                        setRequired(state.required);
                        document
                          .getElementById(
                            `totp-${state.required ? "required" : "optional"}`,
                          )
                          ?.focus();
                      }}
                    >
                      {t("Common.cancel")}
                    </button>
                  </div>
                </div>
              )}
            </>
          )}
        </section>
      )}
    </div>
  );
}
