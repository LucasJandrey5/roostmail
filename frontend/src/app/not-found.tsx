import Link from "next/link";
import { getTranslations } from "next-intl/server";
import { AuthFrame } from "@/features/auth/auth-forms";

export default async function NotFound() {
  const t = await getTranslations("Pages");
  return (
    <AuthFrame>
      <section className="auth-content">
        <h1>{t("notFound")}</h1>
        <p>{t("notFoundHint")}</p>
        <Link className="auth-status-link" href="/">
          {t("return")}
        </Link>
      </section>
    </AuthFrame>
  );
}
