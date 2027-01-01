import { expect, test } from "vitest";

import { cancellable, details, dishes, type OrderItem, remaining } from "./order-item";

const part = (id: string, served: number, options: string[] = []): OrderItem["parts"][number] => ({
  id,
  name: id,
  options: options.map((name) => ({ group: "選項", name, priceDelta: 0 })),
  quantity: 3,
  servedQuantity: served,
  cancelledQuantity: 1,
  version: 1,
});
const set: OrderItem = {
  id: "set",
  name: "雙人套餐",
  options: [],
  unitPrice: 600,
  note: "分開裝",
  quantity: 3,
  servedQuantity: 0,
  cancelledQuantity: 1,
  version: 1,
  parts: [part("牛排", 1, ["三分熟"]), part("紅茶", 0)],
};
const tea: OrderItem = { ...set, id: "tea", name: "紅茶", note: "", servedQuantity: 1, parts: [] };

test("套餐分成裡面的每一道，帶著套餐的名稱與備註", () => {
  expect(dishes(set).map((d) => [d.name, d.set, d.note, remaining(d)])).toEqual([
    ["牛排", "雙人套餐", "分開裝", 1],
    ["紅茶", "雙人套餐", "分開裝", 2],
  ]);
  expect(dishes(tea)).toEqual([tea]);
});

test("已經上了其中一道的那一份套餐不能取消", () => {
  expect(cancellable(set)).toBe(1);
  expect(cancellable(tea)).toBe(1);
});

test("列出套餐裡的每一道與選項", () => {
  expect(details(set)).toEqual(["牛排（三分熟）", "紅茶"]);
  expect(details(tea)).toEqual([]);
});
