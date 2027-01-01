import type { components } from "@/lib/api/schema";

type Bill = Pick<components["schemas"]["Bill"], "method" | "methodName" | "total" | "voidedAt">;

// 順序固定，每天對帳時看同一個位置；自訂的排在後面，依名稱排序。
const order: Bill["method"][] = ["cash", "card", "line_pay", "other"];

// 每種付款方式的實收，不含作廢的，也不列出沒有收到錢的。
export function methodSubtotals(bills: Bill[]): Pick<Bill, "method" | "methodName" | "total">[] {
  const totals = new Map<string, Pick<Bill, "method" | "methodName" | "total">>();
  for (const { method, methodName, total, voidedAt } of bills) {
    if (voidedAt) {
      continue;
    }
    const key = `${method}:${methodName ?? ""}`;
    totals.set(key, { method, methodName, total: (totals.get(key)?.total ?? 0) + total });
  }
  return [...totals.values()]
    .filter((s) => s.total > 0)
    .sort(
      (a, b) =>
        order.indexOf(a.method) - order.indexOf(b.method) || (a.methodName ?? "").localeCompare(b.methodName ?? ""),
    );
}
