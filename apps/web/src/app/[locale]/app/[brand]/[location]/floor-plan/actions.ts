"use server";

import { revalidatePath } from "next/cache";

import type { ActionState } from "@/lib/action-state";
import { attempt } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { sessionApi } from "@/lib/auth/session";

export async function saveFloorPlan(
  brand: string,
  location: string,
  body: components["schemas"]["FloorPlanInput"],
): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/floor-plan", { params: { path: { brand, location } }, body }),
    );
    revalidatePath("/", "layout");
  });
}
