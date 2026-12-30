"use server";

import type { ActionState } from "@/lib/action-state";
import { change } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { apiVia } from "@/lib/auth/via";
import type { ServedChange } from "@/lib/kitchen";

// 一次改好幾項。依序送出，有一項失敗（別人先改過）就停下來，畫面會重新讀取成實際的狀態。
export async function setServed(brand: string, location: string, changes: ServedChange[]): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    for (const { item, ...body } of changes) {
      unwrap(
        await api.PUT("/brands/{brand}/locations/{location}/order-items/{item}/served", {
          params: { path: { brand, location, item } },
          body,
        }),
      );
    }
  }, "/pos");
}
