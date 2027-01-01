import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { watchPresence } from "./presence";

let target: EventTarget;
let visible: boolean;
let reports: boolean[];
let stop: () => void;
const after = (seconds: number) => vi.advanceTimersByTime(seconds * 1000);
const setVisible = (value: boolean) => {
  visible = value;
  target.dispatchEvent(new Event("visibilitychange"));
};

beforeEach(() => {
  vi.useFakeTimers();
  target = new EventTarget();
  visible = true;
  reports = [];
  stop = watchPresence({ target, isVisible: () => visible, report: (watching) => reports.push(watching) });
});
afterEach(() => {
  stop();
  vi.useRealTimers();
});

test("畫面開著時，一打開就回報，之後每 20 秒一次", () => {
  expect(reports).toEqual([true]);
  after(59);
  expect(reports).toEqual([true, true, true]);
});

test("螢幕關掉之前先說不看了，之後不再回報；醒來立刻恢復", () => {
  setVisible(false);
  after(300);
  expect(reports).toEqual([true, false]);
  setVisible(true);
  expect(reports).toEqual([true, false, true]);
  after(20);
  expect(reports).toEqual([true, false, true, true]);
});

test("關閉頁面只說一次；按上一頁回來時恢復", () => {
  target.dispatchEvent(new Event("pagehide"));
  setVisible(false);
  after(60);
  expect(reports).toEqual([true, false]);
  visible = true;
  target.dispatchEvent(new Event("pageshow"));
  expect(reports).toEqual([true, false, true]);
});

test("在背景打開的分頁不回報", () => {
  stop();
  reports = [];
  visible = false;
  stop = watchPresence({ target, isVisible: () => visible, report: (watching) => reports.push(watching) });
  after(60);
  expect(reports).toEqual([]);
});

test("離開門市的畫面時也說不看了，之後不再回報", () => {
  stop();
  after(60);
  setVisible(false);
  setVisible(true);
  expect(reports).toEqual([true, false]);
});
