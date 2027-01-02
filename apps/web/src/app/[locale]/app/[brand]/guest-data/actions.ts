"use server";

import type { ActionState } from "@/lib/action-state";
import { attempt } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { sessionApi } from "@/lib/auth/session";

export type GuestRecord = components["schemas"]["GuestRecord"];

// 用 Server Action 而不是網址參數：電話不該留在瀏覽紀錄與存取紀錄裡。
export async function searchGuestData(brand: string, phone: string): Promise<{ error?: string; records: GuestRecord[] }> {
  const api = await sessionApi();
  let records: GuestRecord[] = [];
  const { error } = await attempt(async () => {
    records = unwrap(await api.POST("/brands/{brand}/guest-data/search", { params: { path: { brand } }, body: { phone } }));
  });
  return { error, records };
}

export async function eraseGuestData(brand: string, phone: string): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    const { reservations, takeouts } = unwrap(
      await api.POST("/brands/{brand}/guest-data/erase", { params: { path: { brand } }, body: { phone } }),
    );
    return { count: String(reservations + takeouts) };
  });
}
