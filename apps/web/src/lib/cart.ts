import type { components } from "./api/schema";
import { withOptions } from "./order-item";

type Schemas = components["schemas"];
export type MenuItem = Schemas["MenuItem"];
type Group = Schemas["MenuOptionGroup"];
export type SetPick = Schemas["SetPick"];
// 以 ID 為鍵的整份菜單。套餐的內容要從這裡找。
export type Items = ReadonlyMap<string, MenuItem>;

// 購物車的一行。金額一律由最新的菜單算出來，菜單改價之後，畫面上的總額會跟著更新。
// unitPrice 是加入時看到的單價，只用來提示價格變了；以前存下來的購物車沒有。
// picks 是套餐裡選的每一道，不是套餐的沒有內容。
export type CartLine = {
  itemId: string;
  optionIds: string[];
  picks?: SetPick[];
  quantity: number;
  note: string;
  unitPrice?: number;
};
type Chosen = Pick<CartLine, "optionIds" | "picks">;

export const MAX_QUANTITY = 99;

export type Cart = { lines: CartLine[]; requestId: string };

const EMPTY: Cart = { lines: [], requestId: "" };

// 每次改變內容就換一個新的 requestId：同樣的內容重送不會重複點餐，
// 改過的內容則是另一張訂單。
export const newCart = (lines: CartLine[]): Cart => (lines.length > 0 ? { lines, requestId: crypto.randomUUID() } : EMPTY);

// 還原存在瀏覽器裡的購物車。requestId 也要沿用：送出後還沒收到回應就重新整理時，再送一次才不會重複點餐。
export function parseCart(stored: string | null): Cart {
  try {
    const cart = JSON.parse(stored ?? "null") as Cart | null;
    return Array.isArray(cart?.lines) && cart.requestId ? cart : EMPTY;
  } catch {
    return EMPTY;
  }
}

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

// 每個群組選的數量都符合規定，而且沒有已經不存在的選項。
function optionsComplete(item: MenuItem, optionIds: string[]): boolean {
  const known = item.optionGroups.flatMap((g) => g.options.map((o) => o.id));
  return (
    optionIds.every((id) => known.includes(id)) &&
    item.optionGroups.every((g) => {
      const count = chosenIn(g, optionIds).length;
      return count >= g.minSelect && count <= g.maxSelect;
    })
  );
}

// 選的都齊了、也都還能點。套餐的每一組要剛好選滿，裡面的每一道也要選好自己的選項。和 API 的檢查一致。
export function isComplete(item: MenuItem, { optionIds, picks = [] }: Chosen, items: Items, soldOut: ReadonlySet<string>): boolean {
  const resolved = picksOf(item, picks, items);
  return (
    optionsComplete(item, optionIds) &&
    resolved.length === picks.length &&
    item.setGroups.every((g) => resolved.filter((p) => p.groupId === g.id).length === g.count) &&
    resolved.every((p) => !soldOut.has(p.item.id) && optionsComplete(p.item, p.optionIds))
  );
}

// 套餐裡選的每一道，依分組的順序排列。菜單上已經沒有的不列。
export function picksOf(item: MenuItem, picks: SetPick[], items: Items) {
  return item.setGroups.flatMap((g) =>
    picks.flatMap(({ choiceId, optionIds }) => {
      const choice = g.choices.find((c) => c.id === choiceId);
      const picked = choice && items.get(choice.itemId);
      return picked ? [{ groupId: g.id, item: picked, priceDelta: choice.priceDelta, optionIds }] : [];
    }),
  );
}

const optionsPrice = (item: MenuItem, optionIds: string[]) =>
  item.optionGroups.flatMap((g) => chosenIn(g, optionIds)).reduce((sum, o) => sum + o.priceDelta, 0);

// 一份的價格：含選項，套餐再加上每一道的加價與選項。裡面餐點原本的價格不算。
export const linePrice = (item: MenuItem, { optionIds, picks = [] }: Chosen, items: Items): number =>
  picksOf(item, picks, items).reduce(
    (sum, p) => sum + p.priceDelta + optionsPrice(p.item, p.optionIds),
    item.price + optionsPrice(item, optionIds),
  );

const optionNames = (item: MenuItem, optionIds: string[]) =>
  item.optionGroups.flatMap((g) => chosenIn(g, optionIds).map((o) => o.name));

const lineKey = (l: CartLine) => JSON.stringify([l.itemId, [...l.optionIds].sort(), l.picks ?? [], l.note]);

// 加入購物車。內容完全相同的合併成一行，單價用最後一次看到的。
export function addLine(lines: CartLine[], line: CartLine): CartLine[] {
  const index = lines.findIndex((l) => lineKey(l) === lineKey(line));
  if (index < 0) {
    return [...lines, line];
  }
  return lines.map((l, i) =>
    i === index ? { ...line, quantity: Math.min(MAX_QUANTITY, l.quantity + line.quantity) } : l,
  );
}

// 修改其中一行，留在原本的位置；改成和另一行完全相同時合併到那一行。
export function replaceLine(lines: CartLine[], index: number, line: CartLine): CartLine[] {
  const others = lines.filter((_, i) => i !== index);
  return others.some((l) => lineKey(l) === lineKey(line))
    ? addLine(others, line)
    : lines.map((l, i) => (i === index ? line : l));
}

// 用目前的菜單計算購物車。放進購物車之後才售完、刪除或改了選項的餐點，orderable 是 false；
// 只是改了價格的仍然可以點，previousPrice 是加入時的單價。
export function priceCart(lines: CartLine[], items: Items, soldOut: ReadonlySet<string>) {
  const priced = lines.map((line) => {
    const item = items.get(line.itemId);
    const orderable = item !== undefined && !soldOut.has(item.id) && isComplete(item, line, items, soldOut);
    const price = item ? linePrice(item, line, items) : 0;
    return {
      ...line,
      name: item?.name,
      options: item
        ? [
            ...optionNames(item, line.optionIds),
            ...picksOf(item, line.picks ?? [], items).map((p) => withOptions(p.item.name, optionNames(p.item, p.optionIds))),
          ]
        : [],
      subtotal: price * line.quantity,
      orderable,
      previousPrice: orderable && line.unitPrice !== price ? line.unitPrice : undefined,
    };
  });
  return {
    lines: priced,
    total: priced.reduce((sum, l) => sum + l.subtotal, 0),
    orderable: priced.length > 0 && priced.every((l) => l.orderable),
  };
}
