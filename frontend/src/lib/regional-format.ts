export type RegionalFormat = "en-US" | "pt-BR";

export function isRegionalFormat(value: unknown): value is RegionalFormat {
  return value === "en-US" || value === "pt-BR";
}
