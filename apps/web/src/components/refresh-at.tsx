"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { reachable } from "@/lib/reachable";

const RETRY_MS = 15_000;

// 到了指定的時間重新讀取頁面。用在時間到就會改變、但沒有人改資料的內容。
// 讀取後還在畫面上，代表裝置的時鐘比伺服器快，或剛好斷線，過一會兒再試。
export function RefreshAt({ time }: { time: string }) {
  const router = useRouter();
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;
    const wait = (ms: number) => {
      timer = setTimeout(async () => {
        if (await reachable()) {
          router.refresh();
        }
        wait(RETRY_MS);
      }, ms);
    };
    wait(Math.max(0, Date.parse(time) - Date.now()) + 1_000);
    return () => clearTimeout(timer);
  }, [router, time]);
  return null;
}
