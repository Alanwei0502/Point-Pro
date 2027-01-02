import { expect, test } from "vitest";

import { inStation, opensSet, type Order, serveAll, tickets, urgency, waitedMinutes } from "./kitchen";

const NOW = Date.parse("2026-12-30T18:05:00+08:00");

const line = (id: string, quantity: number, served = 0, cancelled = 0): Order["items"][number] => ({
  id,
  name: id,
  options: [],
  unitPrice: 100,
  note: "",
  quantity,
  servedQuantity: served,
  cancelledQuantity: cancelled,
  version: 3,
  parts: [],
});
const order = (id: string, ...items: Order["items"]): Order => ({
  id,
  number: 1,
  createdAt: "2026-12-30T18:00:00+08:00",
  tables: ["A1"],
  items,
  paid: false,
  awaitingPickup: false,
});

test("只列出還要做的餐點，取消的留著讓廚房知道不用做", () => {
  const [ticket] = tickets([order("o1", line("上完了", 1, 1), line("剩兩份", 3, 1), line("取消一份", 2, 0, 1), line("全取消", 1, 0, 1))], NOW);
  expect(ticket.lines.map((l) => [l.name, l.remaining, l.cancelledQuantity])).toEqual([
    ["剩兩份", 2, 0],
    ["取消一份", 1, 1],
    ["全取消", 0, 1],
  ]);
});

test("上完但還沒結帳的外帶，不是廚房的事", () => {
  expect(tickets([order("o1", line("牛肉麵", 1, 1), line("取消", 1, 0, 1))], NOW)).toEqual([]);
});

test("等候時間以伺服器的時間為準，不到一分鐘算 0", () => {
  const created = "2026-12-30T18:00:00+08:00";
  expect(waitedMinutes(created, Date.parse("2026-12-30T18:00:59+08:00"))).toBe(0);
  expect(waitedMinutes(created, Date.parse("2026-12-30T18:12:30+08:00"))).toBe(12);
  expect(waitedMinutes(created, Date.parse("2026-12-30T17:59:00+08:00"))).toBe(0);
});

test.each([
  [9, "normal"],
  [10, "late"],
  [19, "late"],
  [20, "overdue"],
])("等了 %i 分鐘是 %s", (minutes, level) => {
  expect(urgency(minutes)).toBe(level);
});

test("全部上菜後可以復原：寫回原本的份數，版本要接著剛剛那一次", () => {
  const [ticket] = tickets([order("o1", line("剩兩份", 3, 1), line("全取消", 1, 0, 1))], NOW);
  expect(serveAll(ticket.lines)).toEqual({
    changes: [{ item: "剩兩份", version: 3, servedQuantity: 3 }],
    undo: [{ item: "剩兩份", version: 4, servedQuantity: 1 }],
  });
});

test("只看一個出餐區時，那一區有上過菜才算開始做", () => {
  const at = (id: string, stationId: string, served = 0) => ({ ...line(id, 2, served), stationId });
  const stations = [{ id: "hot" }, { id: "bar" }];
  const orders = [order("o1", at("牛排", "hot"), at("紅茶", "bar", 2))]; // 紅茶上完了，不會列在 lines 裡
  const started = (station?: string) => tickets(orders, NOW, station === undefined ? undefined : inStation(station, stations)).map((t) => t.started);
  expect(started("hot")).toEqual([false]);
  expect(started()).toEqual([true]);
  // 外場取消其中一份，不代表廚房看到了。
  expect(tickets([order("o2", line("牛肉麵", 2, 0, 1))], NOW)[0].started).toBe(false);
});

test("只看一個出餐區時，沒有那一區餐點的訂單不出現；刪除的出餐區算在不分區", () => {
  const at = (id: string, stationId?: string) => ({ ...line(id, 1), stationId });
  const orders = [order("o1", at("牛排", "hot"), at("紅茶", "bar")), order("o2", at("鮭魚"), at("舊的", "deleted"))];
  const stations = [{ id: "hot" }, { id: "bar" }];
  const names = (station: string) => tickets(orders, NOW, inStation(station, stations)).map((t) => t.lines.map((l) => l.name));
  expect(names("hot")).toEqual([["牛排"]]);
  expect(names("")).toEqual([["鮭魚", "舊的"]]);
});

test("套餐分成裡面的每一道，各自出現在自己的出餐區", () => {
  const set = {
    ...line("雙人套餐", 1),
    note: "分開裝",
    parts: [
      { ...line("牛排", 1), stationId: "hot" },
      { ...line("紅茶", 1), stationId: "bar" },
    ],
  };
  const [ticket] = tickets([order("o1", set)], NOW, inStation("bar", [{ id: "hot" }, { id: "bar" }]));
  expect(ticket.lines.map((l) => [l.name, l.set, l.note, l.remaining])).toEqual([["紅茶", "雙人套餐", "分開裝", 1]]);
});

test("線上外帶到了該開始做的時間才出現，等候時間也從那時候算起", () => {
  const online = (id: string, startAt: string, createdAt = "2026-12-30T11:00:00+08:00"): Order => ({
    ...order(id, line("牛肉麵", 1)),
    createdAt,
    online: { startAt, pickupAt: "2026-12-30T18:30:00+08:00", phone: "0912-345-678" },
  });
  const orders = [
    order("內用", line("紅茶", 1)),
    online("還沒到", "2026-12-30T18:05:01+08:00"),
    online("剛好到", "2026-12-30T18:05:00+08:00"),
    online("早該做了", "2026-12-30T17:55:00+08:00"),
    online("付款拖了一下", "2026-12-30T17:50:00+08:00", "2026-12-30T18:02:00+08:00"),
  ];
  expect(tickets(orders, NOW).map((t) => [t.id, waitedMinutes(t.since, NOW)])).toEqual([
    ["早該做了", 10],
    ["內用", 5],
    ["付款拖了一下", 3],
    ["剛好到", 0],
  ]);
});

test("套餐的名稱與備註只寫在第一道前面；備註不同的是另一份", () => {
  const set = (id: string, note: string) => ({ ...line("雙人套餐", 1), id, note, parts: [line(`${id}牛排`, 1), line(`${id}紅茶`, 1)] });
  const [ticket] = tickets([order("o1", line("白飯", 1), set("甲", "少鹽"), set("乙", ""), line("炒麵", 1))], NOW);
  expect(ticket.lines.map((l, i) => [l.name, opensSet(l, ticket.lines[i - 1])])).toEqual([
    ["白飯", false],
    ["甲牛排", true],
    ["甲紅茶", false],
    ["乙牛排", true],
    ["乙紅茶", false],
    ["炒麵", false],
  ]);
});
