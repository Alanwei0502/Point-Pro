import { expect, test } from "vitest";

import { moved } from "./order";

test("往前或往後移一格", () => {
  expect(moved(["a", "b", "c"], 1, -1)).toEqual(["b", "a", "c"]);
  expect(moved(["a", "b", "c"], 1, 1)).toEqual(["a", "c", "b"]);
});

test("已經在邊界時不能再移動", () => {
  expect(moved(["a", "b"], 0, -1)).toBeUndefined();
  expect(moved(["a", "b"], 1, 1)).toBeUndefined();
});

test("不修改原本的陣列", () => {
  const list = ["a", "b"];
  moved(list, 0, 1);
  expect(list).toEqual(["a", "b"]);
});
