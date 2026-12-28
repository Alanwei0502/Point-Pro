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

// table 是 null 時新增，否則修改。
export async function saveTable(
  brand: string,
  location: string,
  table: string | null,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    const body = { name: text(form, "name"), capacity: Number(text(form, "capacity")) };
    if (table) {
      unwrap(
        await api.PUT("/brands/{brand}/locations/{location}/tables/{table}", {
          params: { path: { brand, location, table } },
          body,
        }),
      );
    } else {
      unwrap(
        await api.POST("/brands/{brand}/locations/{location}/tables", { params: { path: { brand, location } }, body }),
      );
    }
  });
}

export async function deleteTable(brand: string, location: string, table: string): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/tables/{table}", {
        params: { path: { brand, location, table } },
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
