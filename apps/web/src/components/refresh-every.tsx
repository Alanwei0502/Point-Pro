"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { changedSince } from "@/lib/changed";
import { reachable } from "@/lib/reachable";

// 每隔幾秒重新讀取頁面。切到別的分頁或鎖定手機時暫停，回來時立刻更新。
//
// 先確認連得到伺服器：router.refresh() 讀取失敗時會改成整頁載入，
// 斷線時顧客的菜單和購物車就會變成瀏覽器的錯誤頁。
//
// 很多人同時開著的頁面要給 unless：先查詢 url，和 version 不同才重新讀取，伺服器不用一直產生相同的頁面。
// version 要和頁面的內容一起產生，不能由瀏覽器第一次查詢決定，否則會漏掉這之間的變動。
export function RefreshEvery({ seconds, unless }: { seconds: number; unless?: { version: string; url: string } }) {
  const router = useRouter();
  const { version, url } = unless ?? {};
  useEffect(() => {
    let stopped = false;
    const needed = () => (version !== undefined && url !== undefined ? changedSince(version, url) : reachable());
    const refresh = async () => {
      if (!document.hidden && (await needed()) && !stopped) {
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
  }, [router, seconds, version, url]);
  return null;
}
