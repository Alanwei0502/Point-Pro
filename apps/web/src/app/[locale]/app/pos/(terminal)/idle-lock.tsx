"use client";

import { useSelectedLayoutSegment } from "next/navigation";
import { startTransition, useEffect } from "react";

import { watchIdle } from "@/lib/idle";
import { lastActivity } from "@/lib/last-activity";
import { replyOf } from "@/lib/reply";

import { endOperator } from "../actions";

const LIMIT_MS = 10 * 60_000;

// 10 分鐘沒有人碰就回到輸入 PIN 的畫面，否則走過來的任何人都能用前一位的身分操作。
// 廚房的畫面整天沒有人碰，鎖定就看不到新訂單，所以不鎖。
export function IdleLock() {
  const kitchen = useSelectedLayoutSegment() === "kitchen";
  useEffect(
    () =>
      watchIdle({
        target: document,
        limit: LIMIT_MS,
        keepAwake: kitchen,
        last: lastActivity,
        // 斷線時會失敗，下一次檢查再試。
        onIdle: () => startTransition(async () => void (await replyOf(endOperator()))),
      }),
    [kitchen],
  );
  return null;
}
