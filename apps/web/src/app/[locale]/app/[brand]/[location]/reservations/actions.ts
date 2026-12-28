"use server";

import { revalidatePath } from "next/cache";

import type { ActionState } from "@/lib/action-state";
import { attempt, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";

export async function createReservation(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/reservations", {
        params: { path: { brand, location } },
        body: {
          startsAt: text(form, "startsAt"),
          partySize: Number(text(form, "partySize")),
          name: text(form, "name"),
          phone: text(form, "phone"),
          email: text(form, "email") || undefined,
          note: text(form, "note"),
        },
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function cancelReservation(brand: string, location: string, reservation: string): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/reservations/{reservation}/cancel", {
        params: { path: { brand, location, reservation } },
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function markNoShow(brand: string, location: string, reservation: string): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/reservations/{reservation}/no-show", {
        params: { path: { brand, location, reservation } },
      }),
    );
    revalidatePath("/", "layout");
  });
}
