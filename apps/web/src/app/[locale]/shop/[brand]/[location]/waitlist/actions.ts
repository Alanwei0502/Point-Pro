"use server";

import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { attempt, refreshPages, text } from "@/lib/api/attempt";
import { guestApi } from "@/lib/api/guest";
import { unwrap } from "@/lib/api/result";

export async function joinWaitlist(brand: string, location: string, _: ActionState, form: FormData): Promise<ActionState> {
  const result = await attempt(async () => {
    const { token } = unwrap(
      await (await guestApi()).POST("/shops/{brand}/locations/{location}/waitlist", {
        params: { path: { brand, location } },
        body: {
          requestId: text(form, "requestId"),
          name: text(form, "name"),
          phone: text(form, "phone"),
          partySize: Number(text(form, "partySize")),
        },
      }),
    );
    redirect(`/w/${token}`);
  });
  if (result.error === "waitlist_unavailable") {
    // 填到一半時店員停止開放，重新整理才會說明要找店員。
    refreshPages();
  }
  return result;
}
