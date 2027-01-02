"use server";

import { redirect } from "next/navigation";

import { orderFrom } from "@/features/ordering/order-form";
import type { ActionState } from "@/lib/action-state";
import { attempt, change, save, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { apiVia } from "@/lib/auth/via";

export async function seat(
  brand: string,
  location: string,
  // 訂位或候位的客人；都沒有就是剛到的現場客。
  from: { reservationId?: string; waitlistId?: string },
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    const { id } = unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits", {
        params: { path: { brand, location } },
        body: {
          partySize: Number(text(form, "partySize")),
          tableIds: form.getAll("table").map(String),
          ...from,
        },
      }),
    );
    redirect(`/pos/visits/${id}`);
  }, "/pos");
}

export async function moveVisit(
  brand: string,
  location: string,
  visit: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/visits/{visit}/tables", {
        params: { path: { brand, location, visit } },
        body: { tableIds: form.getAll("table").map(String) },
      }),
    );
    redirect(`/pos/visits/${visit}`);
  }, "/pos");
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

export async function printOrderLink(brand: string, location: string, visit: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits/{visit}/order-link/print", {
        params: { path: { brand, location, visit } },
      }),
    );
  }, "/pos");
}

export async function endVisit(brand: string, location: string, visit: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return save(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits/{visit}/end", {
        params: { path: { brand, location, visit } },
      }),
    );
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
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/visits/{visit}/orders", {
        params: { path: { brand, location, visit } },
        body: orderFrom(form),
      }),
    );
    redirect(`/pos/visits/${visit}`);
  }, "/pos");
}

export async function placeTakeoutOrder(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/orders", {
        params: { path: { brand, location } },
        body: { customerName: text(form, "customerName"), ...orderFrom(form) },
      }),
    );
    redirect("/pos/orders");
  }, "/pos");
}
