"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

// 等外部服務的結果時，每隔幾秒重新讀取頁面。
export function RefreshEvery({ seconds }: { seconds: number }) {
  const router = useRouter();
  useEffect(() => {
    const timer = setInterval(() => router.refresh(), seconds * 1000);
    return () => clearInterval(timer);
  }, [router, seconds]);
  return null;
}
