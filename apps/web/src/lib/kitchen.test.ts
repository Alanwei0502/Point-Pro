import { expect, test } from "vitest";

import { arrivals, inStation, type Order, serveAll, tickets, urgency, waitedMinutes } from "./kitchen";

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
});

test("只列出還要做的餐點，取消的留著讓廚房知道不用做", () => {
  const [ticket] = tickets([order("o1", line("上完了", 1, 1), line("剩兩份", 3, 1), line("取消一份", 2, 0, 1), line("全取消", 1, 0, 1))]);
  expect(ticket.lines.map((l) => [l.name, l.remaining, l.cancelledQuantity])).toEqual([
    ["剩兩份", 2, 0],
    ["取消一份", 1, 1],
    ["全取消", 0, 1],
  ]);
});

test("上完但還沒結帳的外帶，不是廚房的事", () => {
  expect(tickets([order("o1", line("牛肉麵", 1, 1), line("取消", 1, 0, 1))])).toEqual([]);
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

test("只有沒看過的訂單才算新來的，剛打開畫面時不算", () => {
  const first = arrivals(undefined, ["o1", "o2"]);
  expect(first.fresh).toEqual([]);
  expect(arrivals(first.seen, ["o2", "o3"]).fresh).toEqual(["o3"]);
  // 復原之後又出現的舊訂單，不用再提醒一次。
  expect(arrivals(arrivals(first.seen, ["o2"]).seen, ["o1", "o2"]).fresh).toEqual([]);
});

test("全部上菜後可以復原：寫回原本的份數，版本要接著剛剛那一次", () => {
  const [ticket] = tickets([order("o1", line("剩兩份", 3, 1), line("全取消", 1, 0, 1))]);
  expect(serveAll(ticket.lines)).toEqual({
    changes: [{ item: "剩兩份", version: 3, servedQuantity: 3 }],
    undo: [{ item: "剩兩份", version: 4, servedQuantity: 1 }],
  });
});

test("只看一個出餐區時，沒有那一區餐點的訂單不出現；刪除的出餐區算在不分區", () => {
  const at = (id: string, stationId?: string) => ({ ...line(id, 1), stationId });
  const orders = [order("o1", at("牛排", "hot"), at("紅茶", "bar")), order("o2", at("鮭魚"), at("舊的", "deleted"))];
  const stations = [{ id: "hot" }, { id: "bar" }];
  const names = (station: string) => tickets(orders, inStation(station, stations)).map((t) => t.lines.map((l) => l.name));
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
  const [ticket] = tickets([order("o1", set)], inStation("bar", [{ id: "hot" }, { id: "bar" }]));
  expect(ticket.lines.map((l) => [l.name, l.set, l.note, l.remaining])).toEqual([["紅茶", "雙人套餐", "分開裝", 1]]);
});
