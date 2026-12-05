"use client";

import { useTranslations } from "next-intl";
import { AuthFrame } from "@/features/auth/auth-forms";

export default function ErrorPage({ reset }: { reset: () => void }) {
  const t = useTranslations();
  return (
    <AuthFrame>
      <section className="auth-content">
        <h1>{t("Pages.error")}</h1>
        <p>{t("Pages.errorHint")}</p>
        <button className="primary-button" onClick={reset}>
          {t("Common.retry")}
        </button>
      </section>
    </AuthFrame>
  );
}
