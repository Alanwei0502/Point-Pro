import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { limitActions } from "./action-timeout";

// 和瀏覽器的 fetch 一樣：一直沒有回應，直到被中止。
const hanging = vi.fn<typeof fetch>(
  (_, init) => new Promise((_, reject) => init?.signal?.addEventListener("abort", () => reject(init.signal!.reason))),
);
const target = { fetch: hanging as typeof fetch };
const action = { method: "POST", headers: { "next-action": "abc" } };
let stop: () => void;

beforeEach(() => {
  vi.useFakeTimers();
  stop = limitActions(target);
});
afterEach(() => {
  stop();
  vi.useRealTimers();
});

// 送出之後過了幾秒，結束了沒有。
async function endedAfter(seconds: number, init?: RequestInit) {
  let ended = false;
  target.fetch("/pos/kitchen", init).catch(() => (ended = true));
  await vi.advanceTimersByTimeAsync(seconds * 1000);
  return ended;
}

test("操作一直沒有回應就放棄，後面排隊的操作與自動更新才能繼續", async () => {
  expect(await endedAfter(31, action)).toBe(true);
});

test("作廢 LINE Pay 的帳單要等退款，最久 25 秒，不能提早放棄", async () => {
  expect(await endedAfter(28, action)).toBe(false);
});

test("其他請求不受影響", async () => {
  expect(await endedAfter(300)).toBe(false);
  expect(hanging).toHaveBeenLastCalledWith("/pos/kitchen", undefined);
});

test("離開門市裝置的畫面後恢復原狀", () => {
  stop();
  expect(target.fetch).toBe(hanging);
});
