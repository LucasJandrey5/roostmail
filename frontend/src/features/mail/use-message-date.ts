"use client";

import { useEffect, useMemo, useState } from "react";
import { useRegionalPreference } from "@/features/auth/regional-preference";
import {
  createMessageDateFormatter,
  millisecondsUntilNextDay,
} from "./message-date";

function calendar() {
  const now = new Date();
  return {
    now,
    key: [
      now.getFullYear(),
      now.getMonth(),
      now.getDate(),
      now.getTimezoneOffset(),
      Intl.DateTimeFormat().resolvedOptions().timeZone,
    ].join(":"),
  };
}

export function useMessageDate() {
  const { format } = useRegionalPreference();
  const [current, setCurrent] = useState(calendar);
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;
    function update() {
      clearTimeout(timer);
      const next = calendar();
      setCurrent((previous) => (previous.key === next.key ? previous : next));
      // Recheck clock/zone changes, with an exact local-midnight deadline.
      timer = setTimeout(
        update,
        Math.min(60_000, millisecondsUntilNextDay(next.now)),
      );
    }
    function visible() {
      if (document.visibilityState === "visible") update();
    }
    timer = setTimeout(update, 0);
    window.addEventListener("focus", update);
    document.addEventListener("visibilitychange", visible);
    return () => {
      clearTimeout(timer);
      window.removeEventListener("focus", update);
      document.removeEventListener("visibilitychange", visible);
    };
  }, []);
  return useMemo(
    () => createMessageDateFormatter(format, current.now),
    [format, current],
  );
}
