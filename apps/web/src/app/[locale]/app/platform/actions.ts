"use server";

import type { ActionState } from "@/lib/action-state";
import { savePublic } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";

export async function setSuspended(brand: string, suspended: boolean): Promise<ActionState> {
  const api = await sessionApi();
  return savePublic(brand, async () => {
    unwrap(
      await api.PUT("/platform/brands/{brand}/suspension", {
        params: { path: { brand } },
        body: { suspended },
      }),
    );
  });
}
