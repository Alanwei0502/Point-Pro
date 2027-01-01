"use server";

import type { ActionState } from "@/lib/action-state";
import { change, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { apiVia } from "@/lib/auth/via";

export async function countCash(
  brand: string,
  location: string,
  previous: { id?: string; replace: boolean },
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/cash-counts", {
        params: { path: { brand, location } },
        body: { counted: Number(text(form, "counted")), previousId: previous.id, replace: previous.replace },
      }),
    );
  }, "/pos");
}

export async function saveNote(
  brand: string,
  location: string,
  count: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/cash-counts/{count}/note", {
        params: { path: { brand, location, count } },
        body: { note: text(form, "note") },
      }),
    );
  }, "/pos");
}

export async function openDrawer(brand: string, location: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/cash-drawer/open", {
        params: { path: { brand, location } },
      }),
    );
  }, "/pos");
}
