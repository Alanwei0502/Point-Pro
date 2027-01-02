"use server";

import type { ActionState } from "@/lib/action-state";
import { change, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { apiVia } from "@/lib/auth/via";
import { shopUrl } from "@/lib/shop-url";

export async function joinWaitlist(brand: string, location: string, _: ActionState, form: FormData): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/waitlist", {
        params: { path: { brand, location } },
        body: {
          requestId: text(form, "requestId"),
          name: text(form, "name"),
          phone: text(form, "phone") || undefined,
          partySize: Number(text(form, "partySize")),
        },
      }),
    );
  }, "/pos");
}

export async function callParty(brand: string, location: string, entry: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(await api.POST("/brands/{brand}/locations/{location}/waitlist/{entry}/call", { params: { path: { brand, location, entry } } }));
  }, "/pos");
}

export async function removeParty(brand: string, location: string, entry: string): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(await api.POST("/brands/{brand}/locations/{location}/waitlist/{entry}/remove", { params: { path: { brand, location, entry } } }));
  }, "/pos");
}

export async function setGuestWaitlist(brand: string, location: string, open: boolean): Promise<ActionState> {
  const api = await apiVia("operator");
  return change(async () => {
    unwrap(await api.PUT("/brands/{brand}/locations/{location}/guest-waitlist", { params: { path: { brand, location } }, body: { open } }));
  }, "/pos");
}

// 網址固定，不用向 API 要；每次都是同一個，可以印出來貼在門口。
export async function guestWaitlistLink(brand: string, location: string): Promise<ActionState> {
  return { succeededAt: Date.now(), data: { url: shopUrl(brand, `/${location}/waitlist`) } };
}
