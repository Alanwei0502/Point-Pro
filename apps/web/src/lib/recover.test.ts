import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { recover } from "./recover";

const retry = vi.fn();
const reachable = vi.fn<() => Promise<boolean>>();
let stop: () => void;
const after = (seconds: number) => vi.advanceTimersByTimeAsync(seconds * 1000);

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  reachable.mockResolvedValue(true);
  stop = recover(retry, reachable);
});
afterEach(() => {
  stop();
  vi.useRealTimers();
});

test("沒有人按也會自己再試，一直到恢復", async () => {
  await after(5);
  expect(retry).toHaveBeenCalledTimes(1);
  await after(10);
  expect(retry).toHaveBeenCalledTimes(3);
});

test("連不到網站時不試：讀取失敗會變成瀏覽器的錯誤頁，就回不來了", async () => {
  reachable.mockResolvedValue(false);
  await after(60);
  expect(retry).not.toHaveBeenCalled();
  reachable.mockResolvedValue(true);
  await after(5);
  expect(retry).toHaveBeenCalledOnce();
});

test("畫面恢復後就停止，正在確認的那一次也不算", async () => {
  let answer: (ok: boolean) => void = () => {};
  reachable.mockReturnValue(new Promise((resolve) => (answer = resolve)));
  await after(5);
  stop();
  answer(true);
  await after(60);
  expect(retry).not.toHaveBeenCalled();
});
