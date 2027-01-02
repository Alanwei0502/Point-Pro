import { expect, test } from "vitest";

import type { Items, MenuItem } from "../cart";
import { lineOf } from "./line";

const option = (id: string, name: string, priceDelta: number) => ({ id, name, priceDelta });
const item = (id: string, name: string, price: number, extra: Partial<MenuItem> = {}): MenuItem =>
  ({ id, name, price, optionGroups: [], setGroups: [], ...extra }) as MenuItem;

const noodle = item("noodle", "牛肉麵", 180, {
  optionGroups: [{ id: "g1", name: "辣度", minSelect: 0, maxSelect: 1, options: [option("mild", "小辣", 0), option("hot", "大辣", 10)] }],
});
const set = item("set", "午餐套餐", 200, {
  setGroups: [{ id: "s1", name: "主食", count: 1, choices: [{ id: "c1", itemId: "noodle", priceDelta: 20 }] }] as MenuItem["setGroups"],
});
const items: Items = new Map([noodle, set].map((i) => [i.id, i]));

test("存下點餐當時的名稱、選項與單價", () => {
  expect(lineOf({ itemId: "noodle", optionIds: ["hot"], quantity: 2, note: "不要蔥" }, items)).toMatchObject({
    itemId: "noodle", name: "牛肉麵", unitPrice: 190, quantity: 2, note: "不要蔥", parts: [],
    options: [{ group: "辣度", name: "大辣", priceDelta: 10 }],
  });
});

test("套餐的單價含每一道的加價，裡面的每一道也寫出選項", () => {
  const line = lineOf({ itemId: "set", optionIds: [], picks: [{ choiceId: "c1", optionIds: ["hot"] }], quantity: 1, note: "" }, items);
  expect(line.unitPrice).toBe(230);
  expect(line.parts).toEqual([{ itemId: "noodle", name: "牛肉麵", options: [{ group: "辣度", name: "大辣", priceDelta: 10 }] }]);
});
