"use server";

import type { ActionState } from "@/lib/action-state";
import { save } from "@/lib/api/attempt";
import { guestApi } from "@/lib/api/guest";
import { unwrap } from "@/lib/api/result";

export async function confirmPayment(token: string): Promise<ActionState> {
  return save(async () => {
    unwrap(await (await guestApi()).POST("/payments/confirm", { body: { token } }));
  });
}
