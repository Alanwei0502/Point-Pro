import { reachable } from "./reachable";

const RETRY_MS = 5_000;

// 錯誤頁定期自己再試，直到畫面恢復。回傳停止用的函式。
// 先確認連得到網站：讀取失敗時 Next.js 會改成整頁載入，斷線時就變成瀏覽器的錯誤頁，不會再自己恢復。
export function recover(retry: () => void, check: () => Promise<boolean> = reachable): () => void {
  let stopped = false;
  const timer = setInterval(async () => {
    if ((await check()) && !stopped) {
      retry();
    }
  }, RETRY_MS);
  return () => {
    stopped = true;
    clearInterval(timer);
  };
}
