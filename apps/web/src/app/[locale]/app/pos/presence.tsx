"use client";

import { useSelectedLayoutSegments } from "next/navigation";
import { useEffect, useRef } from "react";

import { type Screen, screenOf, watchPresence } from "@/lib/presence";

const TIMEOUT_MS = 10_000;

// 讓伺服器知道這台裝置還連得到、在看哪一頁。斷網時顧客的手機仍然能送單，伺服器要靠它擋下來；
// 廚房的畫面沒有開著時，也靠它提醒櫃台。
export function Presence() {
  const screen = screenOf(useSelectedLayoutSegments());
  const current = useRef(screen);
  // 換頁時立刻回報，不等下一次：剛離開廚房的平板如果接著休眠，才不會被當成廚房的畫面沒有開著。
  useEffect(() => {
    if (current.current !== screen) {
      current.current = screen;
      send(true, screen);
    }
  }, [screen]);
  useEffect(
    () =>
      watchPresence({
        target: window,
        isVisible: () => document.visibilityState === "visible",
        report: (watching) => send(watching, current.current),
      }),
    [],
  );
  return null;
}

function send(watching: boolean, screen?: Screen) {
  // keepalive：關閉頁面之後仍然會送完。送不出去就是斷線，正是伺服器要知道的，不用處理。
  fetch("/pos/presence", {
    method: "POST",
    body: JSON.stringify({ watching, screen }),
    keepalive: true,
    signal: AbortSignal.timeout(TIMEOUT_MS),
  }).catch(() => undefined);
}
