"use server";

import { revalidatePath } from "next/cache";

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
