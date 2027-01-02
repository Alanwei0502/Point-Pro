"use server";

import { redirect } from "next/navigation";

import { orderFrom } from "@/features/ordering/order-form";
import type { ActionState } from "@/lib/action-state";
import { change, text } from "@/lib/api/attempt";
import { guestApi } from "@/lib/api/guest";
import { unwrap } from "@/lib/api/result";

// 保留取餐時間，接著前往 LINE Pay。付清之後訂單才成立。
export async function placeTakeout(brand: string, location: string, _: ActionState, form: FormData): Promise<ActionState> {
  // 失敗可能是剛剛額滿、改價或售完。
  return change(async () => {
    const api = await guestApi();
    const order = orderFrom(form);
    const { token } = unwrap(
      await api.POST("/shops/{brand}/locations/{location}/takeout-orders", {
        params: { path: { brand, location } },
        body: { ...order, pickupAt: text(form, "pickupAt"), name: text(form, "name"), phone: text(form, "phone") },
      }),
    );
    // LINE Pay 暫時不能用時，先到訂單頁，在那裡可以再付一次。
    const { data } = await api.POST("/takeouts/pay", { body: { token, expectedTotal: order.expectedTotal } });
    redirect(data?.url ?? `/t/${token}?failed=1`);
  });
}
