"use server";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { orderFrom } from "@/features/ordering/order-form";
import type { ActionState } from "@/lib/action-state";
import { change } from "@/lib/api/attempt";
import { guestApi } from "@/lib/api/guest";
import { unwrap } from "@/lib/api/result";
import { cookieOptions, VISIT_COOKIE, VISIT_MAX_AGE } from "@/lib/auth/cookies";

export async function placeOrder(token: string, _: ActionState, form: FormData): Promise<ActionState> {
  // 失敗可能是剛剛改價、售完或已經離席，所以用 change。
  return change(async () => {
    unwrap(await (await guestApi()).POST("/visits/orders", { body: { token, ...orderFrom(form) } }));
  });
}

// 建立付款並前往 LINE Pay。付款後會回到 /pay/{token}。
export async function payByLinePay(token: string, expectedTotal: number): Promise<ActionState> {
  // 失敗可能是同桌的人剛剛加點或已經付款。
  return change(async () => {
    const { url } = unwrap(await (await guestApi()).POST("/visits/pay", { body: { token, expectedTotal } }));
    // 點餐網址本身就是憑證，不能放進給 LINE Pay 的網址，所以記在 cookie。
    (await cookies()).set(VISIT_COOKIE, token, cookieOptions(VISIT_MAX_AGE));
    redirect(url);
  });
}
