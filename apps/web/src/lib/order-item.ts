import type { components } from "./api/schema";

type Schemas = components["schemas"];
export type OrderItem = Schemas["OrderItem"];

// 要做、要上的一道。套餐分成裡面的每一道，set 是所屬的套餐。
export type Dish = Omit<Schemas["OrderItemPart"], "set"> & { note: string; set?: string };

// 備註是寫給整份套餐的，所以每一道都帶著。
export const dishes = (item: OrderItem): Dish[] =>
  item.parts.length === 0 ? [item] : item.parts.map((p) => ({ ...p, note: item.note, set: item.name }));

// 還沒上的份數。
export const remaining = (i: Pick<Dish, "quantity" | "cancelledQuantity" | "servedQuantity">) =>
  i.quantity - i.cancelledQuantity - i.servedQuantity;

// 還可以取消幾份。套餐整份一起取消，已經上了其中一道的那一份不行。
export const cancellable = (item: OrderItem) =>
  item.quantity - item.cancelledQuantity - Math.max(...dishes(item).map((d) => d.servedQuantity));

// 選項，以及套餐裡的每一道，例如「牛排（三分熟）」。
type Named = { name: string };
export const details = (item: { options: Named[]; parts: (Named & { options: Named[] })[] }): string[] => [
  ...item.options.map((o) => o.name),
  ...item.parts.map((p) => withOptions(p.name, p.options.map((o) => o.name))),
];

export const withOptions = (name: string, options: string[]) =>
  options.length > 0 ? `${name}（${options.join("、")}）` : name;
