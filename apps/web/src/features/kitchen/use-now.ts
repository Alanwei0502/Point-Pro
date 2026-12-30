import { useEffect, useState } from "react";

const TICK_MS = 10_000;

// 會自己前進的現在時間。以伺服器的時間為準：廚房的舊平板時間常常不準，等候分鐘數不能跟著錯。
export function useNow(serverNow: number): number {
  const [now, setNow] = useState(serverNow);
  useEffect(() => {
    const skew = serverNow - Date.now();
    const timer = setInterval(() => setNow(Date.now() + skew), TICK_MS);
    return () => clearInterval(timer);
  }, [serverNow]);
  return Math.max(now, serverNow);
}
