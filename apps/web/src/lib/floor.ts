import type { components } from "@/lib/api/schema";

type Visit = Pick<components["schemas"]["VisitSummary"], "total" | "pendingQuantity" | "paid" | "partlyPaid">;

// 這一桌現在需要什麼：來點餐、等上菜、可以結帳、拆帳還有人沒付、可以清桌。
export type VisitState = "ordering" | "waiting" | "served" | "partlyPaid" | "paid";

export function visitState({ total, pendingQuantity, paid, partlyPaid }: Visit): VisitState {
  if (pendingQuantity > 0) {
    return "waiting"; // 先付款的也要等餐點上完，不能當成可以清桌。
  }
  if (paid) {
    return "paid";
  }
  if (partlyPaid) {
    return "partlyPaid";
  }
  return total > 0 ? "served" : "ordering";
}
