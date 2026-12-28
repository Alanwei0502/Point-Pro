"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";

import { orderFrom } from "@/features/ordering/order-form";
import type { ActionState } from "@/lib/action-state";
import { attempt, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { apiVia } from "@/lib/auth/via";

export async function seat(
  brand: string,
  location: string,
  reservationId: string | undefined,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  const state = await attempt(async () => {
    const { id } = unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits", {
        params: { path: { brand, location } },
        body: {
          partySize: Number(text(form, "partySize")),
          tableIds: form.getAll("table").map(String),
          reservationId,
        },
      }),
    );
    revalidatePath("/", "layout");
    redirect(`/pos/visits/${id}`);
  }, "/pos");
  revalidatePath("/", "layout"); // 失敗通常是桌子剛被佔用，要顯示最新的狀態。
  return state;
}

export async function createOrderLink(brand: string, location: string, visit: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return attempt(async () => {
    const { url } = unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits/{visit}/order-link", {
        params: { path: { brand, location, visit } },
      }),
    );
    return { url };
  }, "/pos");
}

export async function endVisit(brand: string, location: string, visit: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return attempt(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits/{visit}/end", {
        params: { path: { brand, location, visit } },
      }),
    );
    revalidatePath("/", "layout");
    redirect("/pos/floor");
  }, "/pos");
}

export async function placeVisitOrder(
  brand: string,
  location: string,
  visit: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  const state = await attempt(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits/{visit}/orders", {
        params: { path: { brand, location, visit } },
        body: orderFrom(form),
      }),
    );
    revalidatePath("/", "layout");
    redirect(`/pos/visits/${visit}`);
  }, "/pos");
  revalidatePath("/", "layout"); // 失敗可能是剛剛改價或售完，要換成最新的菜單。
  return state;
}

export async function placeTakeoutOrder(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  const state = await attempt(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/orders", {
        params: { path: { brand, location } },
        body: { customerName: text(form, "customerName"), ...orderFrom(form) },
      }),
    );
    revalidatePath("/", "layout");
    redirect("/pos/orders");
  }, "/pos");
  revalidatePath("/", "layout");
  return state;
}
