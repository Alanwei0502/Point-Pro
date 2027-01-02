import { expect, test } from "vitest";

import type { Order } from "./kitchen";
import { boardAt, type Call, callOrder, callsOf } from "./pickup-board";

const NOW = Date.parse("2027-01-02T17:00:00+08:00");

const takeout = (number: number, served: number, more: Partial<Order> = {}): Order => ({
  id: `o${number}`,
  number,
  createdAt: "2027-01-02T16:50:00+08:00",
  tables: [],
  customerName: "陳小姐",
  awaitingPickup: true,
  paid: true,
  items: [
    {
      id: `i${number}`,
      name: "牛肉麵",
      options: [],
      unitPrice: 180,
      note: "",
      quantity: 2,
      servedQuantity: served,
      cancelledQuantity: 0,
      version: 1,
      parts: [],
    },
  ],
  ...more,
});
const online = (startAt: string) => ({ online: { startAt, pickupAt: "2027-01-02T18:00:00+08:00", phone: "0912345678" } });
const calls = (orders: Order[], now: number) => boardAt(callsOf(orders), now);
const numbers = (list: Call[]) => list.map((c) => c.number);

test("只帶單號，不把稱呼、電話與餐點交給客人看得到的畫面", () => {
  expect(callsOf([takeout(7, 2, online("2027-01-02T16:55:00+08:00"))])).toEqual([
    { id: "o7", number: 7, ready: true, since: "2027-01-02T16:55:00+08:00" },
  ]);
});

test("沒做完的在準備中，全部做完才可以取餐", () => {
  const board = calls([takeout(1, 0), takeout(2, 1), takeout(3, 2)], NOW);
  expect(numbers(board.preparing)).toEqual([1, 2]);
  expect(numbers(board.ready)).toEqual([3]);
});

test("內用、已經取餐的都不叫號", () => {
  const dineIn = takeout(1, 0, { customerName: undefined, tables: ["A1"], awaitingPickup: false });
  const pickedUp = takeout(2, 2, { awaitingPickup: false, paid: false });
  expect(calls([dineIn, pickedUp], NOW)).toEqual({ preparing: [], ready: [] });
});

test("取消的部分不用等；套餐要每一道都做完", () => {
  const [item] = takeout(1, 1).items;
  const partly = takeout(1, 0, { items: [{ ...item, cancelledQuantity: 1 }] });
  const part = { id: "p", name: "紅茶", options: [], quantity: 1, servedQuantity: 0, cancelledQuantity: 0, version: 1 };
  const set = takeout(2, 0, { items: [{ ...item, quantity: 1, parts: [{ ...part, servedQuantity: 1 }, { ...part, id: "q" }] }] });
  const board = calls([partly, set], NOW);
  expect(numbers(board.ready)).toEqual([1]);
  expect(numbers(board.preparing)).toEqual([2]);
});

test("線上外帶到了該開始做的時間才出現；提早做好的馬上叫號", () => {
  const later = online("2027-01-02T17:30:00+08:00");
  expect(calls([takeout(1, 0, later)], NOW).preparing).toEqual([]);
  expect(numbers(calls([takeout(1, 0, later)], Date.parse("2027-01-02T17:30:00+08:00")).preparing)).toEqual([1]);
  expect(numbers(calls([takeout(1, 2, later)], NOW).ready)).toEqual([1]);
});

test("一直沒有人拿的，過了 12 小時就不再叫號", () => {
  const old = { createdAt: "2027-01-02T04:59:00+08:00" };
  expect(calls([takeout(1, 2, old), takeout(2, 0, old)], NOW)).toEqual({ preparing: [], ready: [] });
  // 早上點、傍晚才要拿的，從該開始做的時間算起。
  expect(numbers(calls([takeout(3, 0, { ...old, ...online("2027-01-02T16:59:00+08:00") })], NOW).preparing)).toEqual([3]);
});

test("剛好的排在最前面，其他的順序不變；離開的拿掉", () => {
  const first = callOrder([], ["a", "b"]);
  expect(first).toEqual(["b", "a"]);
  const second = callOrder(first, ["a", "b", "c"]);
  expect(second).toEqual(["c", "b", "a"]);
  expect(callOrder(second, ["a", "c"])).toEqual(["c", "a"]);
  // 退回之後再做好，算剛好的。
  expect(callOrder(["c", "a"], ["a", "b", "c"])).toEqual(["b", "c", "a"]);
});
