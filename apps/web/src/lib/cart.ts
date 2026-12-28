import type { components } from "./api/schema";

type Schemas = components["schemas"];
export type MenuItem = Schemas["MenuItem"];
type Group = Schemas["MenuOptionGroup"];

// 購物車的一行。只記 ID 不記價格：金額一律由最新的菜單算出來，
// 菜單改價之後，畫面上的總額會跟著更新。
export type CartLine = { itemId: string; optionIds: string[]; quantity: number; note: string };

export const MAX_QUANTITY = 99;

const chosenIn = (group: Group, optionIds: string[]) => group.options.filter((o) => optionIds.includes(o.id));

// 選擇或取消一個選項。只能選一個的群組會直接換成新的；已經選滿的群組不能再選。
export function toggleOption(group: Group, optionIds: string[], optionId: string): string[] {
  if (optionIds.includes(optionId)) {
    return group.minSelect === 1 && group.maxSelect === 1 ? optionIds : optionIds.filter((id) => id !== optionId);
  }
  const chosen = chosenIn(group, optionIds);
  if (group.maxSelect === 1) {
    return [...optionIds.filter((id) => !chosen.some((o) => o.id === id)), optionId];
  }
  return chosen.length < group.maxSelect ? [...optionIds, optionId] : optionIds;
}

// 每個群組選的數量都符合規定，而且沒有已經不存在的選項。和 API 的檢查一致。
export function isComplete(item: MenuItem, optionIds: string[]): boolean {
  const known = item.optionGroups.flatMap((g) => g.options.map((o) => o.id));
  return (
    optionIds.every((id) => known.includes(id)) &&
    item.optionGroups.every((g) => {
      const count = chosenIn(g, optionIds).length;
      return count >= g.minSelect && count <= g.maxSelect;
    })
  );
}

export function unitPrice(item: MenuItem, optionIds: string[]): number {
  return item.optionGroups
    .flatMap((g) => chosenIn(g, optionIds))
    .reduce((sum, o) => sum + o.priceDelta, item.price);
}

// 加入購物車。內容完全相同的合併成一行。
export function addLine(lines: CartLine[], line: CartLine): CartLine[] {
  const key = (l: CartLine) => JSON.stringify([l.itemId, [...l.optionIds].sort(), l.note]);
  const index = lines.findIndex((l) => key(l) === key(line));
  if (index < 0) {
    return [...lines, line];
  }
  return lines.map((l, i) =>
    i === index ? { ...l, quantity: Math.min(MAX_QUANTITY, l.quantity + line.quantity) } : l,
  );
}

// 用目前的菜單計算購物車。放進購物車之後才售完、刪除或改了選項的餐點，orderable 是 false。
export function priceCart(lines: CartLine[], items: Map<string, MenuItem>, soldOut: Set<string>) {
  const priced = lines.map((line) => {
    const item = items.get(line.itemId);
    const orderable = item !== undefined && !soldOut.has(item.id) && isComplete(item, line.optionIds);
    return {
      ...line,
      name: item?.name,
      options: item?.optionGroups.flatMap((g) => chosenIn(g, line.optionIds).map((o) => o.name)) ?? [],
      subtotal: item ? unitPrice(item, line.optionIds) * line.quantity : 0,
      orderable,
    };
  });
  return {
    lines: priced,
    total: priced.reduce((sum, l) => sum + l.subtotal, 0),
    orderable: priced.length > 0 && priced.every((l) => l.orderable),
  };
}
