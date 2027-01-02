import { type CartLine, type Items, linePrice, type MenuItem, picksOf } from "../cart";
import type { components } from "../api/schema";
import { uuidv7 } from "./uuid";

type Schemas = components["schemas"];

const optionsOf = (item: MenuItem, optionIds: string[]): Schemas["OrderItemOption"][] =>
  item.optionGroups.flatMap((g) =>
    g.options.filter((o) => optionIds.includes(o.id)).map((o) => ({ group: g.name, name: o.name, priceDelta: o.priceDelta })),
  );

// 把購物車的一行變成點餐當時的內容與價格。平常由伺服器依菜單計算（apps/api/internal/order/price.go），
// 離線時只能自己算。菜單上已經沒有的餐點不會走到這裡：購物車不讓送出。
export function lineOf(line: CartLine, items: Items): Schemas["OfflineLine"] {
  const item = items.get(line.itemId);
  if (!item) {
    throw new Error("餐點不在菜單上");
  }
  return {
    id: uuidv7(),
    itemId: item.id,
    name: item.name,
    options: optionsOf(item, line.optionIds),
    unitPrice: linePrice(item, line, items),
    quantity: line.quantity,
    note: line.note,
    parts: picksOf(item, line.picks ?? [], items).map((p) => ({
      itemId: p.item.id,
      name: p.item.name,
      options: optionsOf(p.item, p.optionIds),
    })),
  };
}
