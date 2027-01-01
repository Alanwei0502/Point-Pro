"use server";

import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { attempt, change, refreshPages, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { apiVia } from "@/lib/auth/via";

// 自訂的付款方式用 id 當選項的值，其他的用名稱。
function paymentMethod(form: FormData): Pick<components["schemas"]["CheckoutInput"], "method" | "customMethodId"> {
  const method = text(form, "method");
  return method === "cash" || method === "card" ? { method } : { method: "other", customMethodId: method };
}

const payment = (form: FormData) => ({
  expectedTotal: Number(text(form, "total")),
  ...paymentMethod(form),
  printReceipt: form.has("printReceipt"),
  // 沒有勾選補登時沒有這一欄。
  receivedAt: text(form, "receivedAt") || undefined,
});
const approval = (form: FormData) => ({ employeeNumber: text(form, "employeeNumber"), pin: text(form, "pin") });

export async function checkoutVisit(
  brand: string,
  location: string,
  visit: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits/{visit}/checkout", {
        params: { path: { brand, location, visit } },
        body: payment(form),
      }),
    );
  }, "/pos");
}

// 對話框把選好的拆法放在 split：{ parts } 或 { shares }。
export async function splitBill(
  brand: string,
  location: string,
  visit: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    const split = JSON.parse(text(form, "split")) as Omit<components["schemas"]["SplitInput"], "expectedTotal">;
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/visits/{visit}/split", {
        params: { path: { brand, location, visit } },
        body: { ...split, expectedTotal: Number(text(form, "total")) },
      }),
    );
  }, "/pos");
}

export async function cancelSplit(brand: string, location: string, visit: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/visits/{visit}/split", {
        params: { path: { brand, location, visit } },
      }),
    );
  }, "/pos");
}

export async function checkoutShare(
  brand: string,
  location: string,
  visit: string,
  share: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits/{visit}/split/{share}/checkout", {
        params: { path: { brand, location, visit, share } },
        body: payment(form),
      }),
    );
  }, "/pos");
}

export async function checkoutOrder(
  brand: string,
  location: string,
  order: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/orders/{order}/checkout", {
        params: { path: { brand, location, order } },
        body: payment(form),
      }),
    );
  }, "/pos");
}

// 沒有選折扣（空字串）就是取消。
const choice = (form: FormData) => ({ discountId: text(form, "discountId") || undefined });

export async function setVisitDiscount(
  brand: string,
  location: string,
  visit: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/visits/{visit}/discount", {
        params: { path: { brand, location, visit } },
        body: choice(form),
      }),
    );
  }, "/pos");
}

export async function setOrderDiscount(
  brand: string,
  location: string,
  order: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/orders/{order}/discount", {
        params: { path: { brand, location, order } },
        body: choice(form),
      }),
    );
  }, "/pos");
}

// 外帶訂單的 LINE Pay 付款網址，由顧客掃描。
export async function payOrderByLinePay(
  brand: string,
  location: string,
  order: string,
  expectedTotal: number,
): Promise<ActionState> {
  const api = await apiVia("operator");
  const state = await attempt(async () => {
    return unwrap(
      await api.POST("/brands/{brand}/locations/{location}/orders/{order}/line-pay", {
        params: { path: { brand, location, order } },
        body: { expectedTotal },
      }),
    );
  }, "/pos");
  if (state.error) {
    refreshPages();
  }
  return state;
}

export async function leaveUnpaid(
  brand: string,
  location: string,
  visit: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits/{visit}/leave-unpaid", {
        params: { path: { brand, location, visit } },
        body: approval(form),
      }),
    );
    redirect("/pos/floor");
  }, "/pos");
}

export async function voidBill(
  brand: string,
  location: string,
  bill: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/bills/{bill}/void", {
        params: { path: { brand, location, bill } },
        body: approval(form),
      }),
    );
  }, "/pos");
}

export async function printReceipt(brand: string, location: string, bill: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/bills/{bill}/receipt", {
        params: { path: { brand, location, bill } },
      }),
    );
  }, "/pos");
}
