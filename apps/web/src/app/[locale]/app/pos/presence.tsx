"use client";

import { useEffect } from "react";

import { watchPresence } from "@/lib/presence";

const TIMEOUT_MS = 10_000;

// 讓伺服器知道這台裝置還連得到。斷網時顧客的手機仍然能送單，伺服器要靠它擋下來。
export function Presence() {
  useEffect(
    () =>
      watchPresence({
        target: window,
        isVisible: () => document.visibilityState === "visible",
        report: (watching) => {
          // keepalive：關閉頁面之後仍然會送完。送不出去就是斷線，正是伺服器要知道的，不用處理。
          fetch("/pos/presence", {
            method: "POST",
            body: String(watching),
            keepalive: true,
            signal: AbortSignal.timeout(TIMEOUT_MS),
          }).catch(() => undefined);
        },
      }),
    [],
  );
  return null;
}
