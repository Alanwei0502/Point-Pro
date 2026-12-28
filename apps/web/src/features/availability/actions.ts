"use server";

import { revalidatePath } from "next/cache";

import type { ActionState } from "@/lib/action-state";
import { attempt } from "@/lib/api/attempt";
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
  return attempt(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/availability/{item}", {
        params: { path: { brand, location, item } },
        body: { availability },
      }),
    );
    revalidatePath("/", "layout");
  }, loginPath(via));
}
