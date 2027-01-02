"use server";

import type { ActionState } from "@/lib/action-state";
import { change, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { apiVia } from "@/lib/auth/via";

export async function setItemServed(
  brand: string,
  location: string,
  item: string,
  body: components["schemas"]["ServedInput"],
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/order-items/{item}/served", {
        params: { path: { brand, location, item } },
        body,
      }),
    );
  }, "/pos");
}

export async function cancelItem(
  brand: string,
  location: string,
  item: string,
  version: number,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/order-items/{item}/cancel", {
        params: { path: { brand, location, item } },
        body: { version, quantity: Number(text(form, "quantity")) },
      }),
    );
  }, "/pos");
}

export async function reprintOrder(brand: string, location: string, order: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/orders/{order}/reprint", {
        params: { path: { brand, location, order } },
      }),
    );
  }, "/pos");
}

export async function cancelTakeout(
  brand: string,
  location: string,
  order: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/orders/{order}/cancel", {
        params: { path: { brand, location, order } },
        body: { reason: text(form, "reason") },
      }),
    );
  }, "/pos");
}

export async function pickUpOrder(brand: string, location: string, order: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/orders/{order}/pickup", {
        params: { path: { brand, location, order } },
      }),
    );
  }, "/pos");
}
