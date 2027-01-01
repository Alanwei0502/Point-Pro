import type { components } from "./api/schema";
import { details } from "./order-item";

type Schemas = components["schemas"];

export const minParts = 2;
export const maxParts = 20;

// 均分時每一份的金額，規則和 API 相同：除不盡的元數放在第一份。
export function evenShares(total: number, parts: number): number[] {
  const each = Math.floor(total / parts);
  return Array.from({ length: parts }, (_, i) => (i === 0 ? total - each * (parts - 1) : each));
}

export type SplitLine = { id: string; name: string; options: string; unitPrice: number; quantity: number };

// 可以分的餐點：沒有取消的。
export const splitLines = (orders: Schemas["Order"][]): SplitLine[] =>
  orders
    .flatMap((o) => o.items)
    .map((i) => ({
      id: i.id,
      name: i.name,
      options: details(i).join("、"),
      unitPrice: i.unitPrice,
      quantity: i.quantity - i.cancelledQuantity,
    }))
    .filter((i) => i.quantity > 0);

// 每一份各拿了幾個餐點，shares[第幾份][餐點 id]。
export type Assignment = Record<string, number>[];

export const unassigned = (line: SplitLine, shares: Assignment) =>
  line.quantity - shares.reduce((sum, s) => sum + (s[line.id] ?? 0), 0);

export const shareSubtotal = (lines: SplitLine[], share: Assignment[number]) =>
  lines.reduce((sum, l) => sum + l.unitPrice * (share[l.id] ?? 0), 0);

// 全部分完，而且每一份都有要付的錢，才能送出。
export const isComplete = (lines: SplitLine[], shares: Assignment) =>
  lines.every((l) => unassigned(l, shares) === 0) && shares.every((s) => shareSubtotal(lines, s) > 0);

export const toShares = (shares: Assignment): Schemas["ShareItem"][][] =>
  shares.map((s) =>
    Object.entries(s)
      .filter(([, quantity]) => quantity > 0)
      .map(([itemId, quantity]) => ({ itemId, quantity })),
  );

// 還沒付的金額：拆帳時只算沒付的那幾份。
export const unpaidTotal = (visit: Pick<Schemas["Visit"], "shares" | "charges">) =>
  visit.shares.length > 0
    ? visit.shares.filter((s) => !s.paid).reduce((sum, s) => sum + s.total, 0)
    : visit.charges.total;
