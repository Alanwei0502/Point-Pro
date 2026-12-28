"use server";

import { revalidatePath } from "next/cache";

import type { ActionState } from "@/lib/action-state";
import { attempt } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";

export async function setSuspended(brand: string, suspended: boolean): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.PUT("/platform/brands/{brand}/suspension", {
        params: { path: { brand } },
        body: { suspended },
      }),
    );
    revalidatePath("/", "layout");
  });
}
