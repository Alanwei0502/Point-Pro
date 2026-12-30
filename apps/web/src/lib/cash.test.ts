import { expect, test } from "vitest";

import { cashSuggestions, countedTotal } from "./cash";

test.each([
  [780, [780, 800, 1000]],
  [1220, [1220, 1300, 1500, 2000]],
  [95, [95, 100, 500, 1000]],
  [500, [500, 1000]],
  [1000, [1000]],
])("應收 %i 時，客人最可能給 %j", (total, expected) => {
  expect(cashSuggestions(total)).toEqual(expected);
});

test("各面額的張數加上其他金額", () => {
  expect(countedTotal({ 1000: "2", 100: "1", 50: "1", 10: "3" }, "400")).toBe(2580);
});

test("還沒填或不是數字的當成 0", () => {
  expect(countedTotal({ 1000: "", 500: "-1", 100: "1.5", 5: "2" })).toBe(10);
});
