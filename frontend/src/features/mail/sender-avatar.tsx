"use client";

import { useEffect, useEffectEvent, useRef, useState } from "react";
import { APIError, leaveOnExpired } from "@/lib/api/auth";
import { senderInitials } from "./address-display";
import { requestAvatar } from "./avatar-request";
import styles from "./reader.module.css";

export function SenderAvatar({
  sender,
  src,
  deny,
  list = false,
}: {
  sender: string;
  src?: string;
  deny: (error: APIError) => void;
  list?: boolean;
}) {
  const element = useRef<HTMLSpanElement>(null);
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    if (!list || !element.current || !("IntersectionObserver" in window))
      return;
    let intersecting = false;
    const sync = () =>
      setVisible(intersecting && document.visibilityState === "visible");
    const observer = new IntersectionObserver(([entry]) => {
      intersecting = entry.isIntersecting;
      sync();
    });
    observer.observe(element.current);
    document.addEventListener("visibilitychange", sync);
    return () => {
      observer.disconnect();
      document.removeEventListener("visibilitychange", sync);
    };
  }, [list]);
  const active = !list || visible;
  const [image, setImage] = useState<{ source: string; object: string }>();
  const reject = useEffectEvent((error: APIError) => deny(error));
  useEffect(() => {
    if (!src || !active) return;
    const controller = new AbortController();
    let object: string | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let attempts = 0;
    const load = async () => {
      try {
        const response = await requestAvatar(src, controller.signal);
        if (controller.signal.aborted) return;
        if ([401, 403, 404].includes(response.status)) {
          reject(
            leaveOnExpired(
              new APIError("Mail is unavailable.", response.status),
            ),
          );
          return;
        }
        if (response.status === 202 && ++attempts < 8) {
          timer = setTimeout(load, 2000);
          return;
        }
        if (
          response.status !== 200 ||
          response.headers.get("content-type") !== "image/png"
        )
          return;
        const blob = await response.blob();
        if (controller.signal.aborted || blob.size > 65536 || blob.size === 0)
          return;
        object = URL.createObjectURL(blob);
        setImage({ source: src, object });
      } catch {
        // Decorative image failures keep the immediate initials fallback.
      }
    };
    void load();
    return () => {
      controller.abort();
      clearTimeout(timer);
      if (object) URL.revokeObjectURL(object);
    };
  }, [src, active]);
  const current = active && image?.source === src ? image?.object : undefined;
  return (
    <span
      ref={element}
      className={styles.avatar}
      aria-hidden="true"
      data-sender-avatar
      data-list-sender-avatar={list || undefined}
    >
      {current ? (
        // Authenticated fetch supplies a bounded local blob, not a remote URL.
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={current}
          alt=""
          width={40}
          height={40}
          onError={() => setImage(undefined)}
        />
      ) : (
        senderInitials(sender)
      )}
    </span>
  );
}
