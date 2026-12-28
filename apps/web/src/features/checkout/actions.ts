"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { attempt, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { apiVia } from "@/lib/auth/via";

const payment = (form: FormData) => ({
  expectedTotal: Number(text(form, "total")),
  method: text(form, "method") as components["schemas"]["CheckoutInput"]["method"],
});
const approval = (form: FormData) => ({ employeeNumber: text(form, "employeeNumber"), pin: text(form, "pin") });

// 失敗也要重新讀取：可能是顧客剛剛加點，要顯示新的金額。
async function change(action: () => Promise<void>): Promise<ActionState> {
  const state = await attempt(action, "/pos");
  revalidatePath("/", "layout");
  return state;
}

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
  });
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
  });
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
    revalidatePath("/", "layout");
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
    revalidatePath("/", "layout");
    redirect("/pos/floor");
  });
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
  });
}
