"use client";

import { useMessages, useTranslations } from "next-intl";
import type messages from "../../messages/en.json";
import type { APIError, FieldError } from "@/lib/api/auth";

export function useErrorMessage() {
  const t = useTranslations("Errors");
  const catalog = useMessages().Errors;
  return (error: APIError | string | null | undefined) => {
    if (!error) return "";
    const code = (
      typeof error === "string" ? error : error.code
    ) as keyof typeof messages.Errors;
    return catalog &&
      typeof catalog === "object" &&
      Object.hasOwn(catalog, code)
      ? t(code)
      : t("request_failed");
  };
}

export function useFieldMessage() {
  const t = useTranslations("Validation");
  const catalog = useMessages().Validation;
  return (error?: FieldError) => {
    if (!error) return "";
    const code = error.code as keyof typeof messages.Validation;
    if (
      !catalog ||
      typeof catalog !== "object" ||
      !Object.hasOwn(catalog, code)
    )
      return t("unknown");
    // Bound numeric parameters before interpolation, including errors from
    // independently deployed API versions. These are never user input values.
    const min = error.params?.min;
    const max = error.params?.max;
    if (
      ["invalid_length", "inbox_name", "password_policy"].includes(code) &&
      (typeof min !== "number" ||
        typeof max !== "number" ||
        min < 0 ||
        max > 10000 ||
        min > max)
    )
      return t("unknown");
    return t(code, error.params);
  };
}
