import { expect, test } from "vitest";

import { charge } from "./charge";

// 和 apps/api/internal/order/charge_test.go 同一組數字：兩邊算出來的要相同。
test.each([
  ["沒有折扣與服務費", 180, undefined, 0, 0, 0, 180],
  ["加收一成", 180, undefined, 10, 0, 18, 198],
  ["服務費剛好一半時進位", 45, undefined, 10, 0, 5, 50],
  ["服務費不到一半時捨去", 44, undefined, 10, 0, 4, 48],
  ["沒有金額就沒有服務費", 0, undefined, 10, 0, 0, 0],
  ["九折", 180, { percent: 10 }, 0, 18, 0, 162],
  ["折抵金額", 180, { amount: 100 }, 0, 100, 0, 80],
  ["服務費用折扣後的金額計算", 180, { percent: 10 }, 10, 18, 16, 178],
  ["百分比折扣四捨五入", 45, { percent: 10 }, 0, 5, 0, 40],
  ["折抵不會超過小計", 60, { amount: 100 }, 10, 60, 0, 0],
  ["還沒點餐時套用折扣不會變負數", 0, { amount: 100 }, 10, 0, 0, 0],
])("%s", (_, subtotal, discount, service, off, fee, total) => {
  const items = [{ unitPrice: subtotal, quantity: 1, cancelledQuantity: 0 }];
  expect(charge(items, discount && { name: "折扣", ...discount }, service)).toEqual({
    subtotal,
    discount: discount && { name: "折扣", amount: off },
    serviceChargePercent: service,
    serviceCharge: fee,
    total,
  });
});

test("取消的份數不算", () => {
  expect(charge([{ unitPrice: 50, quantity: 3, cancelledQuantity: 1 }], undefined, 0).total).toBe(100);
});
