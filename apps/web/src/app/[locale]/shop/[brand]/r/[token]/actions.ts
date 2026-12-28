"use server";

import type { ActionState } from "@/lib/action-state";
import { save } from "@/lib/api/attempt";
import { api } from "@/lib/api/client";
import { unwrap } from "@/lib/api/result";

export async function cancelMyReservation(token: string): Promise<ActionState> {
  return save(async () => {
    unwrap(await api.POST("/reservations/cancel", { body: { token } }));
  });
}
