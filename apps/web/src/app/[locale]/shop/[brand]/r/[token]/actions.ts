"use server";

import { revalidatePath } from "next/cache";

import type { ActionState } from "@/lib/action-state";
import { attempt } from "@/lib/api/attempt";
import { api } from "@/lib/api/client";
import { unwrap } from "@/lib/api/result";

export async function cancelMyReservation(token: string): Promise<ActionState> {
  return attempt(async () => {
    unwrap(await api.POST("/reservations/cancel", { body: { token } }));
    revalidatePath("/", "layout");
  });
}
