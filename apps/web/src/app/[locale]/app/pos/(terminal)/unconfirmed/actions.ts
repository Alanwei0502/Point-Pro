"use server";

import type { ActionState } from "@/lib/action-state";
import { change, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { apiVia } from "@/lib/auth/via";

export async function resolveRecord(
  brand: string,
  location: string,
  record: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/offline-records/{record}/resolve", {
        params: { path: { brand, location, record } },
        body: { employeeNumber: text(form, "employeeNumber"), pin: text(form, "pin") },
      }),
    );
  }, "/pos");
}
