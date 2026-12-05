import type { RegionalFormat } from "@/lib/regional-format";

// Both classification and formatting use the browser's local calendar/time zone.
export function createMessageDateFormatter(format: RegionalFormat, now: Date) {
  const time = new Intl.DateTimeFormat(format, {
    hour: format === "pt-BR" ? "2-digit" : "numeric",
    minute: "2-digit",
    hour12: format === "en-US",
  });
  const dayMonth = new Intl.DateTimeFormat(format, {
    day: "2-digit",
    month: "2-digit",
  });
  const fullDate = new Intl.DateTimeFormat(format, {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  });
  return (value: string) => {
    const date = new Date(value);
    if (!Number.isFinite(date.getTime())) return "";
    const sameYear = date.getFullYear() === now.getFullYear();
    if (
      sameYear &&
      date.getMonth() === now.getMonth() &&
      date.getDate() === now.getDate()
    )
      return time.format(date);
    return (sameYear ? dayMonth : fullDate).format(date);
  };
}

export function millisecondsUntilNextDay(now: Date) {
  const next = new Date(now);
  next.setHours(24, 0, 0, 0);
  return next.getTime() - now.getTime();
}
