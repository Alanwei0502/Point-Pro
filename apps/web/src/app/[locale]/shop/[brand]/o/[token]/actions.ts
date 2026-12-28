"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";

import { orderFrom } from "@/features/ordering/order-form";
import type { ActionState } from "@/lib/action-state";
import { attempt } from "@/lib/api/attempt";
import { api } from "@/lib/api/client";
import { unwrap } from "@/lib/api/result";

export async function placeOrder(token: string, _: ActionState, form: FormData): Promise<ActionState> {
  const state = await attempt(async () => {
    unwrap(await api.POST("/visits/orders", { body: { token, ...orderFrom(form) } }));
  });
  // 失敗時也要更新：可能是剛剛改價、售完或已經離席，畫面要換成最新的內容。
  revalidatePath("/", "layout");
  return state;
}

// 建立付款並前往 LINE Pay。付款後會回到 /pay/{token}。
export async function payByLinePay(token: string, expectedTotal: number): Promise<ActionState> {
  const state = await attempt(async () => {
    const { url } = unwrap(await api.POST("/visits/pay", { body: { token, expectedTotal } }));
    redirect(url);
  });
  // 走到這裡代表失敗：可能是同桌的人剛剛加點或已經付款，要顯示最新的內容。
  revalidatePath("/", "layout");
  return state;
}
