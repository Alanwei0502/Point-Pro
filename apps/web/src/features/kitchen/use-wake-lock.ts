import { useEffect } from "react";

// 畫面開著時不讓裝置休眠。切到別的分頁時瀏覽器會自己放掉，回來要再要一次。
// 裝置不支援或電量太低時會被拒絕，那就照原本的設定休眠。
export function useWakeLock() {
  useEffect(() => {
    let lock: WakeLockSentinel | undefined;
    let stopped = false;
    const request = async () => {
      if (document.hidden || !("wakeLock" in navigator)) {
        return;
      }
      try {
        lock = await navigator.wakeLock.request("screen");
        if (stopped) {
          void lock.release();
        }
      } catch {}
    };
    void request();
    document.addEventListener("visibilitychange", request);
    return () => {
      stopped = true;
      document.removeEventListener("visibilitychange", request);
      void lock?.release();
    };
  }, []);
}
