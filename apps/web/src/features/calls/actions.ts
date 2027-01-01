"use server";

import type { ActionState } from "@/lib/action-state";
import { change } from "@/lib/api/attempt";
import { guestApi } from "@/lib/api/guest";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { apiVia } from "@/lib/auth/via";

type Kind = components["schemas"]["StaffCallKind"];

// 客人呼叫店員。失敗可能是剛剛離席、結帳，或店家關閉了這個功能，所以用 change。
export async function callStaff(token: string, kind: Kind): Promise<ActionState> {
  return change(async () => {
    unwrap(await (await guestApi()).POST("/visits/call", { body: { token, kind } }));
  });
}

// 店員標記已經處理。
export async function answerCall(brand: string, location: string, visit: string, kind: Kind): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/visits/{visit}/calls/{kind}", {
        params: { path: { brand, location, visit, kind } },
      }),
    );
  }, "/pos");
}
