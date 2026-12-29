"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { reachable } from "@/lib/reachable";

// 每隔幾秒重新讀取頁面。切到別的分頁或鎖定手機時暫停，回來時立刻更新。
//
// 先確認連得到伺服器：router.refresh() 讀取失敗時會改成整頁載入，
// 斷線時顧客的菜單和購物車就會變成瀏覽器的錯誤頁。
export function RefreshEvery({ seconds }: { seconds: number }) {
  const router = useRouter();
  useEffect(() => {
    let stopped = false;
    const refresh = async () => {
      if (!document.hidden && (await reachable()) && !stopped) {
        router.refresh();
      }
    };
    const timer = setInterval(refresh, seconds * 1000);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      stopped = true;
      clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [router, seconds]);
  return null;
}
