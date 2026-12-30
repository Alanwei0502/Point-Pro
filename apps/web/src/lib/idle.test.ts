import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { watchIdle } from "./idle";

const LIMIT = 10 * 60_000;
let target: EventTarget;
let activity: { at: number };
let onIdle: ReturnType<typeof vi.fn<() => void>>;
let stop: () => void;
const minutes = (n: number) => vi.advanceTimersByTime(n * 60_000);
const watch = (keepAwake = false) =>
  watchIdle({
    target,
    limit: LIMIT,
    keepAwake,
    last: { read: () => activity.at, write: (at) => (activity.at = at) },
    onIdle,
  });

beforeEach(() => {
  vi.useFakeTimers({ now: new Date("2026-12-30T18:00:00+08:00") });
  target = new EventTarget();
  activity = { at: 0 };
  onIdle = vi.fn<() => void>();
  stop = watch();
});
afterEach(() => {
  stop();
  vi.useRealTimers();
});

test("10 分鐘沒有人碰就鎖定", () => {
  minutes(9);
  expect(onIdle).not.toHaveBeenCalled();
  minutes(1.5);
  expect(onIdle).toHaveBeenCalled();
});

test("碰一下就重新計算", () => {
  minutes(9);
  target.dispatchEvent(new Event("pointerdown"));
  minutes(9);
  expect(onIdle).not.toHaveBeenCalled();
});

test("休眠時計時器會停，醒來時用時鐘判斷，馬上鎖定", () => {
  vi.setSystemTime(Date.now() + 60 * 60_000); // 時間過了，但計時器沒有走
  target.dispatchEvent(new Event("visibilitychange"));
  expect(onIdle).toHaveBeenCalledTimes(1);
});

test("休眠醒來的第一下是碰畫面，也不能算成有人在用", () => {
  vi.setSystemTime(Date.now() + 60 * 60_000);
  target.dispatchEvent(new Event("pointerdown"));
  expect(onIdle).toHaveBeenCalledTimes(1);
});

test("廚房畫面不鎖定，同一台裝置的其他分頁也不會把它鎖掉", () => {
  const stopKitchen = watch(true);
  minutes(60);
  expect(onIdle).not.toHaveBeenCalled();
  stopKitchen();
});

test("休眠後瀏覽器重新載入整頁，也要鎖定", () => {
  stop();
  vi.setSystemTime(Date.now() + 60 * 60_000);
  stop = watch();
  expect(onIdle).toHaveBeenCalledTimes(1);
});

test("剛輸入 PIN 進來時沒有紀錄，從現在開始算", () => {
  stop();
  activity.at = 0;
  stop = watch();
  minutes(9);
  expect(onIdle).not.toHaveBeenCalled();
});

test("停止之後不再鎖定", () => {
  stop();
  minutes(60);
  expect(onIdle).not.toHaveBeenCalled();
});
