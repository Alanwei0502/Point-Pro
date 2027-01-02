import type { components } from "../api/schema";

type Schemas = components["schemas"];
type Item = Pick<Schemas["OrderItem"], "unitPrice" | "quantity" | "cancelledQuantity">;

// 四捨五入到元。
const percentOf = (amount: number, percent: number) => Math.floor((amount * percent + 50) / 100);

// 應付金額 = 小計 − 折扣 + 服務費。要和 apps/api/internal/order/charge.go 算出來的相同，
// 否則恢復之後會變成「金額不同」。
export function charge(items: Item[], discount: Schemas["OfflineDiscount"] | undefined, serviceChargePercent: number): Schemas["Charges"] {
  const subtotal = items.reduce((sum, i) => sum + i.unitPrice * (i.quantity - i.cancelledQuantity), 0);
  const off = discount
    ? discount.percent !== undefined
      ? percentOf(subtotal, discount.percent)
      : Math.min(discount.amount ?? 0, subtotal)
    : 0;
  const serviceCharge = percentOf(subtotal - off, serviceChargePercent);
  return {
    subtotal,
    discount: discount && { name: discount.name, amount: off },
    serviceChargePercent,
    serviceCharge,
    total: subtotal - off + serviceCharge,
  };
}
