import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { coalesce } from "./coalesce";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

test("第一次立刻執行，短時間內的其他呼叫合併成一次", () => {
  const run = vi.fn();
  const c = coalesce(run, 1000);
  c.trigger();
  expect(run).toHaveBeenCalledTimes(1);
  for (let i = 0; i < 10; i++) {
    c.trigger();
  }
  expect(run).toHaveBeenCalledTimes(1);
  vi.advanceTimersByTime(1000);
  expect(run).toHaveBeenCalledTimes(2); // 最後的變動不會漏掉
  vi.advanceTimersByTime(5000);
  expect(run).toHaveBeenCalledTimes(2);
  c.trigger();
  expect(run).toHaveBeenCalledTimes(3);
});

test("取消之後不再執行", () => {
  const run = vi.fn();
  const c = coalesce(run, 1000);
  c.trigger();
  c.trigger();
  c.cancel();
  vi.advanceTimersByTime(5000);
  expect(run).toHaveBeenCalledTimes(1);
});
