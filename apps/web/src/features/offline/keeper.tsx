"use client";

import { useEffect } from "react";

import { coalesce } from "@/lib/coalesce";
import { CHANGED } from "@/lib/live";
import { keepData } from "@/lib/offline/keep";
import { hasShell, removeShell, saveShell, supported } from "@/lib/offline/shell";
import { clearData } from "@/lib/offline/store";

// 沒有收到通知時（例如停在輸入 PIN 的畫面），最慢多久更新一次。
const DATA_MS = 30_000;
// 忙的時候通知很多，合併起來更新。
const CHANGED_MS = 2_000;
// 網站更新後，平板可能好幾天都沒有重新載入。
const SHELL_MS = 60 * 60 * 1000;

// 離線收銀機平常就把畫面與資料存好；不是（或不再是）的平板，把存過的刪掉。
export function OfflineKeeper({ register }: { register: boolean }) {
  useEffect(() => {
    if (!supported()) {
      return;
    }
    if (!register) {
      forget().catch(report);
      return;
    }
    const shell = () => void saveShell().catch(report);
    const data = () => void keepData().catch(report);
    // 瀏覽器空間不夠時，不要先刪我們的。不答應也沒關係。
    void navigator.storage?.persist?.();
    shell();
    data();
    const changed = coalesce(data, CHANGED_MS);
    window.addEventListener(CHANGED, changed.trigger);
    const timers = [setInterval(data, DATA_MS), setInterval(shell, SHELL_MS)];
    return () => {
      timers.forEach(clearInterval);
      window.removeEventListener(CHANGED, changed.trigger);
      changed.cancel();
    };
  }, [register]);
  return null;
}

async function forget() {
  if (await hasShell()) {
    await clearData();
    await removeShell();
  }
}

// 存不起來不影響平常的使用，離線收銀的頁面會寫出還沒準備好。
const report = (error: unknown) => console.warn("離線收銀沒有準備好", error);
