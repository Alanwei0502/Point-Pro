"use server";

import type { ActionState } from "@/lib/action-state";
import { save, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { sessionApi } from "@/lib/auth/session";

export async function saveRules(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/booking-rules", {
        params: { path: { brand, location } },
        body: {
          slotMinutes: Number(text(form, "slotMinutes")) as components["schemas"]["SlotMinutes"],
          diningMinutes: Number(text(form, "diningMinutes")),
          bookingDays: Number(text(form, "bookingDays")),
          hours: JSON.parse(text(form, "hours") || "[]"),
        },
      }),
    );
  });
}

export async function saveStaffCalls(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/staff-calls", {
        params: { path: { brand, location } },
        body: { enabled: form.get("enabled") !== null },
      }),
    );
  });
}

export async function savePickupBoard(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/pickup-board", {
        params: { path: { brand, location } },
        body: { enabled: form.get("enabled") !== null },
      }),
    );
  });
}

export async function saveServiceCharge(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/service-charge", {
        params: { path: { brand, location } },
        body: { percent: Number(text(form, "percent")) },
      }),
    );
  });
}

export async function saveCashFloat(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/cash-float", {
        params: { path: { brand, location } },
        body: { amount: Number(text(form, "amount")) },
      }),
    );
  });
}

export async function addDiscount(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  const value = Number(text(form, "value"));
  return save(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/discounts", {
        params: { path: { brand, location } },
        body: { name: text(form, "name"), ...(text(form, "kind") === "amount" ? { amount: value } : { percent: value }) },
      }),
    );
  });
}

export async function removeDiscount(brand: string, location: string, discount: string): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/discounts/{discount}", {
        params: { path: { brand, location, discount } },
      }),
    );
  });
}

export async function addPaymentMethod(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/payment-methods", {
        params: { path: { brand, location } },
        body: { name: text(form, "name") },
      }),
    );
  });
}

export async function removePaymentMethod(brand: string, location: string, method: string): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/payment-methods/{method}", {
        params: { path: { brand, location, method } },
      }),
    );
  });
}

export async function saveLinePay(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/line-pay", {
        params: { path: { brand, location } },
        body: { channelId: text(form, "channelId"), channelSecret: text(form, "channelSecret") },
      }),
    );
  });
}

export async function removeLinePay(brand: string, location: string): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/line-pay", { params: { path: { brand, location } } }),
    );
  });
}

export async function saveTakeout(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/takeout", {
        params: { path: { brand, location } },
        body: {
          enabled: form.get("enabled") !== null,
          leadMinutes: Number(form.get("leadMinutes")),
          perTime: Number(form.get("perTime")),
        },
      }),
    );
  });
}
