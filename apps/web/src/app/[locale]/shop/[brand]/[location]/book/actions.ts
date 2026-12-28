"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { attempt, text } from "@/lib/api/attempt";
import { api } from "@/lib/api/client";
import { clientIp } from "@/lib/api/client-ip";
import { unwrap } from "@/lib/api/result";
import type { components } from "@/lib/api/schema";

type Booking = {
  brand: string;
  location: string;
  partySize: number;
  // Server Action 拿不到目前的語系，由頁面帶入；決定確認信的語言。
  locale: components["schemas"]["Locale"];
};

export async function book(
  { brand, location, partySize, locale }: Booking,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const result = await attempt(async () => {
    const { token } = unwrap(
      await api.POST("/shops/{brand}/locations/{location}/reservations", {
        params: { path: { brand, location } },
        headers: await clientIp(),
        body: {
          startsAt: text(form, "startsAt"),
          partySize,
          name: text(form, "name"),
          phone: text(form, "phone"),
          email: text(form, "email"),
          note: text(form, "note"),
          locale,
        },
      }),
    );
    // 和確認信裡的連結是同一頁，信寄丟了也看得到。
    redirect(`/r/${token}`);
  });
  if (result.error === "slot_full" || result.error === "slot_unavailable") {
    // 時段剛被訂走，重新整理畫面上的時段。
    revalidatePath("/", "layout");
  }
  return result;
}
