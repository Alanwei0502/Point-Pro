"use client";

import { useEffect } from "react";

import { limitActions } from "@/lib/action-timeout";

// 門市裝置的操作卡住時自動放棄。顧客頁不用：LINE Pay 扣款最久要等 45 秒。
export function ActionTimeout() {
  useEffect(() => limitActions(window), []);
  return null;
}
