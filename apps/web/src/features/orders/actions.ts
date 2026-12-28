"use server";

import { revalidatePath } from "next/cache";

import type { ActionState } from "@/lib/action-state";
import { attempt, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { apiVia, loginPath } from "@/lib/auth/via";

// 失敗時也重新讀取：最常見的原因是別人先改過，畫面要換成最新的內容才能再試一次。
async function change(action: () => Promise<void>): Promise<ActionState> {
  const state = await attempt(action, loginPath("operator"));
  revalidatePath("/", "layout");
  return state;
}

export async function setItemServed(
  brand: string,
  location: string,
  item: string,
  body: components["schemas"]["ServedInput"],
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/order-items/{item}/served", {
        params: { path: { brand, location, item } },
        body,
      }),
    );
  });
}

export async function cancelItem(
  brand: string,
  location: string,
  item: string,
  version: number,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/order-items/{item}/cancel", {
        params: { path: { brand, location, item } },
        body: { version, quantity: Number(text(form, "quantity")) },
      }),
    );
  });
}
