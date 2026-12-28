"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

const RETRY_MS = 5_000;

// 門市的資料有變動時，重新讀取目前的畫面。放在 layout，切換分頁時連線不會中斷。
export function LiveUpdates({ url }: { url: string }) {
  const router = useRouter();

  useEffect(() => {
    let source: EventSource | undefined;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let connected = false;

    const connect = () => {
      source = new EventSource(url);
      source.addEventListener("changed", () => router.refresh());
      source.addEventListener("open", () => {
        // 斷線期間的變動不會補送，重新連上時要自己重新讀取。
        if (connected) {
          router.refresh();
        }
        connected = true;
      });
      source.addEventListener("error", () => {
        // 網路中斷時瀏覽器會自動重連；伺服器回應錯誤（例如正在部署）時不會，要自己再試。
        if (source?.readyState === EventSource.CLOSED) {
          connected = true;
          retry = setTimeout(connect, RETRY_MS);
        }
      });
    };

    connect();
    return () => {
      clearTimeout(retry);
      source?.close();
    };
  }, [router, url]);

  return null;
}
