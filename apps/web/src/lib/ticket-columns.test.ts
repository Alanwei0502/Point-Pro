import { expect, test } from "vitest";

import { columnStarts } from "./ticket-columns";

const dish = (height: number) => ({ height, inSet: false });
const part = (height: number) => ({ height, inSet: true });

test("一欄放得下的訂單不分欄", () => {
  expect(columnStarts([dish(100), dish(100)], { first: 200, rest: 250 })).toEqual([]);
});

test("放不下的從下一欄接著排，每一道都完整", () => {
  expect(columnStarts([dish(100), dish(100), dish(100), dish(100), dish(100)], { first: 200, rest: 250 })).toEqual([2, 4]);
});

test("套餐放得進一整欄時不拆開，整份移到下一欄", () => {
  expect(columnStarts([dish(100), dish(50), part(50), part(50), dish(50)], { first: 200, rest: 250 })).toEqual([1]);
});

test("比一整欄還長的套餐才拆開，後面每一欄都留位置重複套餐名稱", () => {
  const set = [dish(50), part(100), part(100), part(100), part(100)];
  expect(columnStarts(set, { first: 200, rest: 250 })).toEqual([2, 4]);
});

test("第一道在標題下面放不下、下一欄放得下時，從下一欄開始", () => {
  expect(columnStarts([dish(220), dish(20)], { first: 200, rest: 250 })).toEqual([0]);
});

test("一道比一整欄還長時不留空欄，後面的從新的一欄開始", () => {
  expect(columnStarts([dish(600), dish(20)], { first: 200, rest: 250 })).toEqual([1]);
});
