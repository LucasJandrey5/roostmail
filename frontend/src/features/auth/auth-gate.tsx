"use client";

import { useTranslations } from "next-intl";

import { useEffect, useRef, useState } from "react";
import {
  getAuthContext,
  asAPIError,
  type APIError,
  type AuthContext,
} from "@/lib/api/auth";
import { AccountForm, AuthFrame, Feedback, LinkForm } from "./auth-forms";
import { Workspace } from "./workspace";
import { MFAGate } from "./totp";
import { RegionalPreferenceProvider } from "./regional-preference";

export function AuthGate({
  mode = "entry",
}: {
  mode?: "entry" | "invite" | "reset";
}) {
  const t = useTranslations();
  const [state, setState] = useState<{
    context?: AuthContext;
    error?: APIError;
    token?: string;
  }>({});
  const [version, setVersion] = useState(0);
  const linkToken = useRef<string | null>(null);
  useEffect(() => {
    let active = true;
    if (mode !== "entry" && linkToken.current === null) {
      linkToken.current =
        new URLSearchParams(window.location.hash.slice(1)).get("token") ?? "";
      // Keep invitation/recovery credentials out of referrers and URL history.
      if (window.location.hash)
        window.history.replaceState(
          null,
          "",
          window.location.pathname + window.location.search,
        );
    }
    const token = linkToken.current ?? "";
    getAuthContext()
      .then((context) => {
        if (active)
          setState((previous) => ({ context, token: previous.token || token }));
      })
      .catch((e) => {
        if (active)
          setState((previous) => ({
            ...previous,
            token: previous.token || token,
            error: asAPIError(e),
          }));
      });
    return () => {
      active = false;
    };
  }, [mode, version]);
  if (state.error)
    return (
      <AuthFrame>
        <section className="auth-content">
          <h1>{t("Auth.unavailable")}</h1>
          <Feedback message={state.error} />
          <button
            className="primary-button"
            onClick={() => setVersion(version + 1)}
          >
            {t("Common.retry")}
          </button>
        </section>
      </AuthFrame>
    );
  if (!state.context)
    return (
      <AuthFrame>
        <p role="status" className="auth-loading">
          {t("Auth.opening")}
        </p>
      </AuthFrame>
    );
  if (mode !== "entry")
    return <LinkForm mode={mode} token={state.token ?? ""} />;
  if (
    state.context.user &&
    state.context.mfa &&
    state.context.mfa.state !== "ready"
  )
    return <MFAGate state={state.context.mfa} />;
  if (state.context.user)
    return (
      <RegionalPreferenceProvider
        key={state.context.user.id}
        userID={state.context.user.id}
      >
        <Workspace user={state.context.user} />
      </RegionalPreferenceProvider>
    );
  return <AccountForm setup={!state.context.initialized} />;
}
