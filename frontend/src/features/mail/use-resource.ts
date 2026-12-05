"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { type APIError, leaveOnExpired } from "@/lib/api/auth";

// Keep the loader stable. A changed key never exposes the preceding resource,
// even in the render before effect cleanup. Obsolete responses are discarded.
export function useResource<T>(
  key: string,
  load: (signal: AbortSignal) => Promise<T>,
) {
  const [version, setVersion] = useState(0);
  const [result, setResult] = useState<{
    key: string;
    version: number;
    data?: T;
    error?: APIError;
  }>();
  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    load(controller.signal).then(
      (data) => {
        if (active) setResult({ key, version, data });
      },
      (error) => {
        if (active) setResult({ key, version, error: leaveOnExpired(error) });
      },
    );
    return () => {
      active = false;
      controller.abort();
    };
  }, [key, load, version]);
  const current =
    result?.key === key && result.version === version ? result : undefined;
  const reload = useCallback(() => setVersion((v) => v + 1), []);
  const refreshing = useRef<{
    key: string;
    version: number;
    controller: AbortController;
    queued: boolean;
  } | null>(null);
  useEffect(
    () => () => {
      refreshing.current?.controller.abort();
      refreshing.current = null;
    },
    [key, load, version],
  );
  const refresh = useCallback(
    async function refresh(): Promise<void> {
      if (
        refreshing.current?.key === key &&
        refreshing.current.version === version
      ) {
        refreshing.current.queued = true;
        return;
      }
      const controller = new AbortController();
      const operation = { key, version, controller, queued: false };
      refreshing.current = operation;
      try {
        const data = await load(controller.signal);
        if (controller.signal.aborted) return;
        setResult((current) =>
          current?.key === key && current.version === version
            ? { key, version, data }
            : current,
        );
      } catch (error) {
        if (controller.signal.aborted) return;
        const failure = leaveOnExpired(error);
        if ([401, 403, 404].includes(failure.status))
          setResult((current) =>
            current?.key === key && current.version === version
              ? { key, version, error: failure }
              : current,
          );
        // Transient failures retain same-resource content and its last scan time;
        // authority failures clear it immediately.
      } finally {
        if (refreshing.current === operation) {
          refreshing.current = null;
          if (operation.queued && !controller.signal.aborted) void refresh();
        }
      }
    },
    [key, load, version],
  );
  return {
    refresh,
    data: current?.data,
    error: current?.error,
    loading: !current,
    reload,
  };
}
