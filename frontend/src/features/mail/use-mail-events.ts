"use client";

import { useEffect } from "react";

// One content-free stream for the active mailbox. Normal local fetches retain
// authorization, personal reading and pagination; polling remains recovery.
export function useMailEvents(
  inbox: string,
  enabled: boolean,
  changed: () => void,
  unavailable: () => void,
) {
  useEffect(() => {
    if (!enabled || typeof EventSource === "undefined") return;
    let source: EventSource | undefined;
    function visible() {
      source?.close();
      source = undefined;
      if (document.visibilityState !== "visible") return;
      const current = new EventSource(`/api/v1/inboxes/${inbox}/mail-events`);
      source = current;
      current.addEventListener("dirty", () => {
        if (source === current) changed();
      });
      current.addEventListener("unavailable", () => {
        if (source !== current) return;
        source = undefined;
        current.close();
        unavailable();
      });
      // An HTTP auth failure cannot become an SSE event. Recheck through the
      // ordinary API so an expired/revoked session clears private state too.
      current.onerror = () => {
        if (source === current) changed();
      };
    }
    visible();
    document.addEventListener("visibilitychange", visible);
    return () => {
      document.removeEventListener("visibilitychange", visible);
      source?.close();
      source = undefined;
    };
  }, [inbox, enabled, changed, unavailable]);
}
