"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { type APIError, leaveOnExpired } from "@/lib/api/auth";
import { markDisplayedRead, type Thread } from "./api";

export function useDisplayedRead({
  inbox,
  thread,
  version,
  enabled,
  update,
  deny,
  conflict,
}: {
  inbox: string;
  thread: string;
  version: string;
  enabled: boolean;
  update: (thread: Thread) => void;
  deny: (error: APIError) => void;
  conflict: () => void;
}) {
  const currentVersion = useRef(version);
  const confirmed = useRef(new Set<string>());
  const [saved, setSaved] = useState<ReadonlySet<string>>(new Set());
  const controller = useRef<AbortController | null>(null);
  const busy = useRef(false);
  const [displayed, setDisplayed] = useState<string[]>([]);
  const [error, setError] = useState<APIError | null>(null);
  const [wake, setWake] = useState(0);
  const shown = useCallback((id: string) => {
    setDisplayed((ids) => (ids.includes(id) ? ids : [...ids, id]));
  }, []);
  const canSend = useCallback(() => {
    const selection = new URLSearchParams(window.location.search);
    return (
      document.visibilityState === "visible" &&
      window.location.pathname === "/" &&
      selection.get("inbox") === inbox &&
      selection.get("thread") === thread &&
      !selection.has("settings")
    );
  }, [inbox, thread]);

  useEffect(() => {
    const active = new AbortController();
    controller.current = active;
    const visible = () => {
      if (document.visibilityState === "visible") setWake((v) => v + 1);
    };
    document.addEventListener("visibilitychange", visible);
    return () => {
      active.abort();
      controller.current = null;
      busy.current = false;
      document.removeEventListener("visibilitychange", visible);
    };
  }, [enabled]);

  useEffect(() => {
    const active = controller.current;
    if (
      !enabled ||
      error ||
      busy.current ||
      !active ||
      active.signal.aborted ||
      !canSend()
    )
      return;
    const ids = displayed
      .filter((id) => !confirmed.current.has(id))
      .slice(0, 100);
    if (!ids.length) return;
    busy.current = true;
    // One write at a time. A page fetched concurrently cannot replace this CAS
    // version. A conflict reloads state and suspends automatic reading this open.
    markDisplayedRead(
      inbox,
      thread,
      ids,
      currentVersion.current,
      active.signal,
      canSend,
    )
      .then(
        (result) => {
          if (controller.current !== active || active.signal.aborted) return;
          currentVersion.current = result.read_version;
          ids.forEach((id) => confirmed.current.add(id));
          setSaved(new Set(confirmed.current));
          update(result.thread);
        },
        (failure) => {
          if (controller.current !== active || active.signal.aborted) return;
          if (failure instanceof DOMException && failure.name === "AbortError")
            return;
          const problem = leaveOnExpired(failure);
          if ([401, 403, 404].includes(problem.status)) deny(problem);
          else if (problem.code === "mail_state_conflict") conflict();
          else setError(problem);
        },
      )
      .finally(() => {
        if (controller.current !== active || active.signal.aborted) return;
        busy.current = false;
        setWake((v) => v + 1);
      });
  }, [
    inbox,
    thread,
    enabled,
    displayed,
    error,
    wake,
    update,
    deny,
    conflict,
    canSend,
  ]);

  return {
    shown,
    error,
    confirmed: saved,
    retry: () => setError(null),
  };
}
