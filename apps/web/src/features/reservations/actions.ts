"use server";

import type { ActionState } from "@/lib/action-state";
import { attempt, change, save, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";
import { apiVia, loginPath, type Via } from "@/lib/auth/via";

import type { Reservation } from "./day";

function inputFrom(form: FormData): components["schemas"]["StaffReservationInput"] {
  const tableIds = form.getAll("table").map(String);
  return {
    startsAt: text(form, "startsAt"),
    partySize: Number(text(form, "partySize")),
    name: text(form, "name"),
    phone: text(form, "phone"),
    email: text(form, "email") || undefined,
    note: text(form, "note"),
    // 沒有選桌子就由系統分配。
    tableIds: tableIds.length > 0 ? tableIds : undefined,
  };
}

export async function createReservation(
  via: Via,
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia(via);
  return change(async () => {
    const { id } = unwrap(
      await api.POST("/brands/{brand}/locations/{location}/reservations", {
        params: { path: { brand, location } },
        body: { requestId: text(form, "requestId"), ...inputFrom(form) },
      }),
    );
    return { id };
  }, loginPath(via));
}

export async function updateReservation(
  via: Via,
  brand: string,
  location: string,
  reservation: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await apiVia(via);
  return change(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/reservations/{reservation}", {
        params: { path: { brand, location, reservation } },
        body: inputFrom(form),
      }),
    );
    return { id: reservation };
  }, loginPath(via));
}

// 用 Server Action 而不是網址參數：姓名與電話不該留在瀏覽紀錄與存取紀錄裡。
export async function searchReservations(
  via: Via,
  brand: string,
  location: string,
  query: string,
): Promise<{ error?: string; found: Reservation[] }> {
  const api = await apiVia(via);
  let found: Reservation[] = [];
  const { error } = await attempt(async () => {
    found = unwrap(
      await api.POST("/brands/{brand}/locations/{location}/reservations/search", {
        params: { path: { brand, location } },
        body: { query },
      }),
    );
  }, loginPath(via));
  return { error, found };
}

export async function cancelReservation(
  via: Via,
  brand: string,
  location: string,
  reservation: string,
): Promise<ActionState> {
  const api = await apiVia(via);
  return save(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/reservations/{reservation}/cancel", {
        params: { path: { brand, location, reservation } },
      }),
    );
  }, loginPath(via));
}

export async function markNoShow(
  via: Via,
  brand: string,
  location: string,
  reservation: string,
): Promise<ActionState> {
  const api = await apiVia(via);
  return save(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/reservations/{reservation}/no-show", {
        params: { path: { brand, location, reservation } },
      }),
    );
  }, loginPath(via));
}
