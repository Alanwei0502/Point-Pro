import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { watchLive } from "./live";

// 代替瀏覽器的 EventSource，由測試決定發生什麼事。
class FakeSource extends EventTarget {
  readonly CLOSED = 2;
  readyState = 0;
  close() {
    this.readyState = this.CLOSED;
  }
  connected() {
    this.readyState = 1;
    this.dispatchEvent(new Event("open"));
  }
  // 網路中斷：瀏覽器會自己重連。
  dropped() {
    this.readyState = 0;
    this.dispatchEvent(new Event("error"));
  }
  // 伺服器回應錯誤：瀏覽器不會再試。
  refused() {
    this.readyState = this.CLOSED;
    this.dispatchEvent(new Event("error"));
  }
}

const start = new Date("2026-12-29T18:00:00+08:00");
let sources: FakeSource[];
let onChange: ReturnType<typeof vi.fn<() => void>>;
let lostSince: Date | undefined;
let stop: () => void;
const latest = () => sources[sources.length - 1];
const after = (seconds: number) => vi.advanceTimersByTime(seconds * 1000);

beforeEach(() => {
  vi.useFakeTimers({ now: start });
  sources = [];
  onChange = vi.fn<() => void>();
  lostSince = undefined;
  stop = watchLive(
    () => {
      sources.push(new FakeSource());
      return latest() as unknown as EventSource;
    },
    { onChange, onLost: (since) => (lostSince = since) },
  );
});
afterEach(() => {
  stop();
  vi.useRealTimers();
});

test("連上時與有變動時重新讀取，heartbeat 不用", () => {
  latest().connected();
  expect(onChange).toHaveBeenCalledTimes(1);
  latest().dispatchEvent(new Event("changed"));
  expect(onChange).toHaveBeenCalledTimes(2);
  latest().dispatchEvent(new Event("ping"));
  expect(onChange).toHaveBeenCalledTimes(2);
});

test("中斷超過 10 秒才提示，說明畫面停在什麼時候；恢復後提示消失並重新讀取", () => {
  latest().connected();
  after(5);
  latest().dispatchEvent(new Event("ping"));
  after(3);
  latest().dropped();
  after(9);
  expect(lostSince).toBeUndefined();
  latest().dropped(); // 每次重試失敗都不能重新計時
  after(1);
  expect(lostSince).toEqual(new Date(start.getTime() + 5_000)); // 最後一次確定連線正常的時間
  latest().connected();
  expect(lostSince).toBeUndefined();
  expect(onChange).toHaveBeenCalledTimes(2);
});

test("很快就恢復時不提示，例如每小時的例行重連", () => {
  latest().connected();
  latest().dropped();
  after(3);
  latest().connected();
  after(30);
  expect(lostSince).toBeUndefined();
});

test("伺服器回應錯誤時，自己每 5 秒再試一次", () => {
  latest().refused();
  after(5);
  expect(sources).toHaveLength(2);
  latest().refused();
  after(5);
  expect(sources).toHaveLength(3);
  expect(lostSince).toEqual(start);
  latest().connected();
  expect(lostSince).toBeUndefined();
});

test("有收到 heartbeat 就不重新連線", () => {
  latest().connected();
  for (let i = 0; i < 20; i++) {
    after(15);
    latest().dispatchEvent(new Event("ping"));
  }
  expect(sources).toHaveLength(1);
  expect(lostSince).toBeUndefined();
});

test("超過 40 秒什麼都沒收到，就關掉重新連線；連不上才提示", () => {
  latest().connected();
  after(39);
  expect(sources).toHaveLength(1);
  after(1);
  expect(sources).toHaveLength(2);
  expect(sources[0].readyState).toBe(2);
  after(9);
  expect(lostSince).toBeUndefined();
  after(1);
  expect(lostSince).toEqual(start);
  after(30); // 新的連線也一直沒有回應
  expect(sources).toHaveLength(3);
  latest().connected();
  expect(lostSince).toBeUndefined();
});

test("停止之後不再連線，也不提示", () => {
  latest().connected();
  latest().dropped();
  stop();
  after(120);
  expect(sources).toHaveLength(1);
  expect(sources[0].readyState).toBe(2);
  expect(lostSince).toBeUndefined();
});
