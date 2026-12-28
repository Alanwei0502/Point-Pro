"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

// 每隔幾秒重新讀取頁面。切到別的分頁或鎖定手機時暫停，回來時立刻更新。
export function RefreshEvery({ seconds }: { seconds: number }) {
  const router = useRouter();
  useEffect(() => {
    const refresh = () => {
      if (!document.hidden) {
        router.refresh();
      }
    };
    const timer = setInterval(refresh, seconds * 1000);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [router, seconds]);
  return null;
}
