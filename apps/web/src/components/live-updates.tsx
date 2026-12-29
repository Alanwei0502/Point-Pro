"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { coalesce } from "@/lib/coalesce";

const RETRY_MS = 5_000;
// 忙的時候一秒內可能有好幾筆變動，合併成一次重新讀取。
const REFRESH_MS = 1_000;

// 門市的資料有變動時，重新讀取目前的畫面。放在 layout，切換分頁時連線不會中斷。
export function LiveUpdates({ url }: { url: string }) {
  const router = useRouter();

  useEffect(() => {
    let source: EventSource | undefined;
    let retry: ReturnType<typeof setTimeout> | undefined;
    const refresh = coalesce(() => router.refresh(), REFRESH_MS);

    const connect = () => {
      source = new EventSource(url);
      source.addEventListener("changed", refresh.trigger);
      // 還沒連上時的變動不會補送，所以每次連上都要重新讀取。
      // 第一次也一樣：從伺服器產生頁面到連上之間，可能已經有新的訂單。
      source.addEventListener("open", refresh.trigger);
      source.addEventListener("error", () => {
        // 網路中斷時瀏覽器會自動重連；伺服器回應錯誤（例如正在部署）時不會，要自己再試。
        if (source?.readyState === EventSource.CLOSED) {
          retry = setTimeout(connect, RETRY_MS);
        }
      });
    };

    connect();
    return () => {
      clearTimeout(retry);
      refresh.cancel();
      source?.close();
    };
  }, [router, url]);

  return null;
}
