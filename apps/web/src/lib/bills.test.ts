import { describe, expect, it } from "vitest";

import { methodSubtotals } from "./bills";

describe("每種付款方式的小計", () => {
  it("順序固定，自訂的分開列在後面", () => {
    expect(
      methodSubtotals([
        { method: "other", methodName: "街口支付", total: 180 },
        { method: "card", total: 60 },
        { method: "other", methodName: "Apple", total: 50 },
        { method: "cash", total: 100 },
        { method: "other", methodName: "街口支付", total: 20 },
      ]),
    ).toEqual([
      { method: "cash", total: 100 },
      { method: "card", total: 60 },
      { method: "other", methodName: "Apple", total: 50 },
      { method: "other", methodName: "街口支付", total: 200 },
    ]);
  });

  it("不算作廢的，也不列出沒有收到錢的", () => {
    expect(
      methodSubtotals([
        { method: "other", methodName: "禮券", total: 90, voidedAt: "2027-01-01T00:00:00Z" },
        { method: "cash", total: 0 },
      ]),
    ).toEqual([]);
  });
});
