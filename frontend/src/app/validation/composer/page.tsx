import { notFound } from "next/navigation";
import EditorValidation from "@/features/mail/composition/editor-validation";

export const dynamic = "force-dynamic";
export const metadata = { robots: { index: false, follow: false } };

export default function ComposerValidationPage() {
  if (process.env.COMPOSER_VALIDATION !== "1") notFound();
  return <EditorValidation />;
}
