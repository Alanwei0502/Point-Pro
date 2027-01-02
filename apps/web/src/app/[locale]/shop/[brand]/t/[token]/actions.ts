"use server";

import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { change } from "@/lib/api/attempt";
import { guestApi } from "@/lib/api/guest";
import { unwrap } from "@/lib/api/result";

export async function payTakeout(token: string, expectedTotal: number): Promise<ActionState> {
  // 失敗可能是餐點剛剛售完、取餐時間額滿，或已經付款。
  return change(async () => {
    const { url } = unwrap(await (await guestApi()).POST("/takeouts/pay", { body: { token, expectedTotal } }));
    redirect(url);
  });
}
