"use server";

import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { attempt } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";

// 前往 Stripe 的頁面，付款與管理都在那裡完成。
export async function openStripe(brand: string, page: "checkout" | "portal"): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    const { url } = unwrap(
      await api.POST(`/brands/{brand}/subscription/${page}`, { params: { path: { brand } } }),
    );
    redirect(url);
  });
}
