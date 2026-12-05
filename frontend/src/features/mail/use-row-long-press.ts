"use client";

import { useEffect, useRef, type PointerEvent } from "react";

export function useRowLongPress(
  enabled: boolean,
  disabled: boolean,
  select: (id: string) => void,
) {
  const gesture = useRef<{
    timer: ReturnType<typeof setTimeout>;
    x: number;
    y: number;
    pointer: number;
  } | null>(null);
  const suppressed = useRef<{ id: string; until: number } | null>(null);
  function cancel() {
    if (gesture.current) clearTimeout(gesture.current.timer);
    gesture.current = null;
  }
  useEffect(() => {
    return () => {
      if (gesture.current) clearTimeout(gesture.current.timer);
      gesture.current = null;
      suppressed.current = null;
    };
  }, [enabled, disabled]);
  return {
    start(event: PointerEvent<HTMLButtonElement>, id: string) {
      cancel();
      if (!enabled || disabled || event.button !== 0 || !event.isPrimary)
        return;
      suppressed.current = null;
      const target = event.currentTarget;
      gesture.current = {
        x: event.clientX,
        y: event.clientY,
        pointer: event.pointerId,
        timer: setTimeout(() => {
          gesture.current = null;
          if (!target.isConnected) return;
          suppressed.current = { id, until: Date.now() + 1500 };
          select(id);
        }, 500),
      };
    },
    move(event: PointerEvent<HTMLButtonElement>) {
      const current = gesture.current;
      if (
        current &&
        (event.pointerId !== current.pointer ||
          Math.hypot(event.clientX - current.x, event.clientY - current.y) > 10)
      )
        cancel();
    },
    cancel,
    consume(id: string) {
      const current = suppressed.current;
      suppressed.current = null;
      return current?.id === id && current.until >= Date.now();
    },
  };
}
