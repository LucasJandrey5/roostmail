"use client";

import { useEffect, useState } from "react";
import { APIError, authRequest, leaveOnExpired } from "@/lib/api/auth";
import type { operations } from "@/lib/api/schema";

export type HostingerSummary =
  operations["getHostingerConnectionStatus"]["responses"][200]["content"]["application/json"];
type Snapshot = {
  id: string;
  data?: HostingerSummary;
  error: APIError | null;
  refreshedAt?: Date;
};

export function useHostingerSummary(id: string) {
  const [snapshot, setSnapshot] = useState<Snapshot>({ id, error: null });
  useEffect(() => {
    let active = true;
    let inFlight = false;
    let pending = false;
    let failures = 0;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let controller: AbortController | undefined;
    async function load() {
      if (!active || document.hidden) return;
      if (inFlight) {
        pending = true;
        return;
      }
      clearTimeout(timer);
      inFlight = true;
      controller = new AbortController();
      let delay = 30_000;
      let denied = false;
      try {
        const data = await authRequest<HostingerSummary>(
          `/admin/connections/${id}/hostinger`,
          "GET",
          undefined,
          controller.signal,
        );
        if (!active || controller.signal.aborted) return;
        failures = 0;
        setSnapshot({ id, data, error: null, refreshedAt: new Date() });
        if (
          data.mailboxes.some((box) =>
            [
              "running",
              "verifying",
              "retrying",
              "waiting",
              "pending",
              "failed",
            ].includes(box.progress?.phase ?? box.history),
          )
        )
          delay = 5000;
      } catch (e) {
        if (!active || controller.signal.aborted) return;
        const error = leaveOnExpired(e);
        denied = [401, 403, 404].includes(error.status);
        failures++;
        delay = Math.min(60_000, 5000 * 2 ** Math.min(failures, 4));
        setSnapshot((previous) => ({
          id,
          error,
          ...(previous.id === id && !denied
            ? { data: previous.data, refreshedAt: previous.refreshedAt }
            : {}),
        }));
      } finally {
        inFlight = false;
        if (active && !document.hidden && !denied) {
          timer = setTimeout(load, pending ? 0 : delay);
          pending = false;
        }
      }
    }
    function visibility() {
      clearTimeout(timer);
      if (document.hidden) controller?.abort();
      else void load();
    }
    document.addEventListener("visibilitychange", visibility);
    void load();
    return () => {
      active = false;
      clearTimeout(timer);
      controller?.abort();
      document.removeEventListener("visibilitychange", visibility);
    };
  }, [id]);
  return snapshot.id === id ? snapshot : { id, error: null };
}
