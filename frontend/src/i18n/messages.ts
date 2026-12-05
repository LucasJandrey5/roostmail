import english from "../../messages/en.json";
import portuguese from "../../messages/pt-BR.json";
import type { Locale } from "./config";

type Catalog = { [key: string]: string | Catalog };

// Merge by message key so a missing translation never exposes an internal key.
export function mergeMessages(
  base: Catalog,
  translated: Catalog,
  reportMissing?: (key: string) => void,
  prefix = "",
): Catalog {
  return Object.fromEntries(
    Object.entries(base).map(([key, value]) => {
      const override = translated[key];
      const path = prefix ? `${prefix}.${key}` : key;
      if (
        typeof value === "string" &&
        (typeof override !== "string" || !override.trim())
      )
        reportMissing?.(path);
      return [
        key,
        typeof value === "string"
          ? typeof override === "string" && override.trim()
            ? override
            : value
          : mergeMessages(
              value,
              typeof override === "object" ? override : {},
              reportMissing,
              path,
            ),
      ];
    }),
  );
}

// Merging preserves the English key structure; catalog checks verify overrides.
const portugueseMessages = mergeMessages(english, portuguese, (key) => {
  console.warn(`Missing translation: pt-BR:${key}`);
}) as typeof english;

export function messagesFor(locale: Locale) {
  return locale === "en" ? english : portugueseMessages;
}
