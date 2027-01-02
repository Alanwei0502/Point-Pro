// 比 API 最慢的操作久：作廢 LINE Pay 的帳單時，退款最久等 25 秒（apps/api/internal/platform/linepay）。
const TIMEOUT_MS = 30_000;

// 讓 Server Action 不會一直等下去。回傳恢復原狀用的函式。
//
// Next.js 一次只執行一個 Server Action，router.refresh() 也排在同一個佇列。Wi-Fi 不穩時請求可能卡住好幾分鐘，
// 這段期間即時更新的連線也許已經恢復，畫面卻不會更新，也不會提示。
// Server Action 沒有設定逾時的方法，只能從 fetch 中止；中止之後由 replyOf 轉成「沒有收到回應」。
export function limitActions(target: { fetch: typeof fetch }): () => void {
  const original = target.fetch;
  target.fetch = (input, init) => {
    if (!new Headers(init?.headers).has("next-action")) {
      return original(input, init);
    }
    const controller = new AbortController();
    setTimeout(() => controller.abort(new DOMException("server action timed out", "TimeoutError")), TIMEOUT_MS);
    return original(input, { ...init, signal: controller.signal });
  };
  return () => {
    target.fetch = original;
  };
}
