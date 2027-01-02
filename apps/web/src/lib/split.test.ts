import { describe, expect, it } from "vitest";

import { type Assignment, evenShares, isComplete, shareSubtotal, splitLines, toShares, unassigned, unpaidTotal } from "./split";

const item = { options: [], note: "", servedQuantity: 0, version: 1, parts: [] };
const order = { id: "o", number: 1, createdAt: "", tables: [], paid: false, awaitingPickup: false };
const lines = splitLines([
  { ...order, items: [{ ...item, id: "noodles", name: "牛肉麵", unitPrice: 180, quantity: 3, cancelledQuantity: 1 }] },
  {
    ...order,
    items: [
      { ...item, id: "tea", name: "紅茶", unitPrice: 30, quantity: 1, cancelledQuantity: 0, options: [{ group: "冰塊", name: "少冰", priceDelta: 0 }] },
      { ...item, id: "gone", name: "湯", unitPrice: 50, quantity: 1, cancelledQuantity: 1 },
      { ...item, id: "free", name: "小菜", unitPrice: 0, quantity: 1, cancelledQuantity: 0 },
    ],
  },
]);

describe("均分", () => {
  it.each([
    [100, 3, [34, 33, 33]],
    [101, 3, [35, 33, 33]],
    [100, 2, [50, 50]],
  ])("%i 元分 %i 份，除不盡的放在第一份", (total, parts, want) => {
    expect(evenShares(total, parts)).toEqual(want);
  });
});

describe("依品項", () => {
  it("取消的餐點不用分", () => {
    expect(lines.map((l) => [l.id, l.quantity, l.options])).toEqual([
      ["noodles", 2, ""],
      ["tea", 1, "少冰"],
      ["free", 1, ""],
    ]);
  });

  it("分完而且每一份都要付錢才能送出", () => {
    expect(isComplete(lines, [{}, {}])).toBe(false);
    expect(isComplete(lines, [{ noodles: 1 }, { noodles: 1, tea: 1 }])).toBe(false); // 小菜還沒分
    expect(isComplete(lines, [{ noodles: 2, tea: 1 }, { free: 1 }])).toBe(false); // 第二份不用付錢
    expect(isComplete(lines, [{ noodles: 1, free: 1 }, { noodles: 1, tea: 1 }])).toBe(true);
  });

  it("算出還沒分的份數、小計與要送出的內容", () => {
    const shares: Assignment = [{ noodles: 1, tea: 0 }, { tea: 1 }];
    expect(lines.map((l) => unassigned(l, shares))).toEqual([1, 0, 1]);
    expect(shares.map((s) => shareSubtotal(lines, s))).toEqual([180, 30]);
    expect(toShares(shares)).toEqual([[{ itemId: "noodles", quantity: 1 }], [{ itemId: "tea", quantity: 1 }]]);
  });
});

it("未付款的金額只算還沒付的那幾份", () => {
  const charges = { subtotal: 100, serviceChargePercent: 0, serviceCharge: 0, total: 100 };
  const share = (number: number, total: number, paid: boolean) => ({ id: `${number}`, number, total, paid, items: [] });
  expect(unpaidTotal({ charges, shares: [] })).toBe(100);
  expect(unpaidTotal({ charges, shares: [share(1, 34, true), share(2, 33, false), share(3, 33, false)] })).toBe(66);
});
