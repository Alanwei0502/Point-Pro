"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { reachable } from "@/lib/reachable";

const RETRY_MS = 5_000;

// 放在骨架畫面裡：缺少的內容沒有人在讀取時，由這裡重新讀取。
//
// 送出表單會清掉瀏覽器留著的頁面，之後按上一頁時，Next.js 只找留著的，找不到也不會發出請求，
// 畫面就一直停在骨架。第一次打開網站時骨架是伺服器送來的 HTML，不會執行 effect，所以不會多讀一次。
//
// 先確認連得到伺服器，否則 router.refresh() 會改成整頁載入，變成瀏覽器的錯誤頁。
export function RefreshMissing() {
  const router = useRouter();
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;
    let stopped = false;
    const read = async () => {
      const online = await reachable();
      if (stopped) {
        return;
      }
      if (online) {
        router.refresh();
      }
      timer = setTimeout(read, RETRY_MS);
    };
    void read();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [router]);
  return null;
}
