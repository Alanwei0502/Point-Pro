import { expect, test } from "vitest";

import { visitState } from "./floor";

test.each([
  ["剛入座", { total: 0, pendingQuantity: 0, paid: false, partlyPaid: false }, "ordering"],
  ["點了還沒上完", { total: 500, pendingQuantity: 2, paid: false, partlyPaid: false }, "waiting"],
  ["免費的餐點也要上", { total: 0, pendingQuantity: 1, paid: false, partlyPaid: false }, "waiting"],
  ["都上了，還沒付", { total: 500, pendingQuantity: 0, paid: false, partlyPaid: false }, "served"],
  ["先付款，還沒上完", { total: 500, pendingQuantity: 1, paid: true, partlyPaid: false }, "waiting"],
  ["拆帳，還有人沒付", { total: 500, pendingQuantity: 0, paid: false, partlyPaid: true }, "partlyPaid"],
  ["拆帳付了一部分，餐還沒上完", { total: 500, pendingQuantity: 1, paid: false, partlyPaid: true }, "waiting"],
  ["付清也上完了，可以清桌", { total: 500, pendingQuantity: 0, paid: true, partlyPaid: false }, "paid"],
])("%s", (_, visit, state) => {
  expect(visitState(visit)).toBe(state);
});
