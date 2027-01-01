"use server";

import type { ActionState } from "@/lib/action-state";
import { change, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { apiVia } from "@/lib/auth/via";

export async function pauseOrdering(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/ordering-pause", {
        params: { path: { brand, location } },
        body: { minutes: Number(text(form, "minutes")) as 15 | 30 | 60 },
      }),
    );
  }, "/pos");
}

export async function resumeOrdering(brand: string, location: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/ordering-pause", {
        params: { path: { brand, location } },
      }),
    );
  }, "/pos");
}
