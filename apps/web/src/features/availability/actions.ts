"use server";

import type { ActionState } from "@/lib/action-state";
import { savePublic } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { apiVia, loginPath, type Via } from "@/lib/auth/via";

export async function setAvailability(
  via: Via,
  brand: string,
  location: string,
  item: string,
  availability: components["schemas"]["Availability"],
): Promise<ActionState> {
  const api = await apiVia(via);
  return savePublic(brand, async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/availability/{item}", {
        params: { path: { brand, location, item } },
        body: { availability },
      }),
    );
  }, loginPath(via));
}
