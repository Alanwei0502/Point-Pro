"use server";

import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { attempt } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";

export async function acceptInvitation(token: string): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    const { brandSlug } = unwrap(await api.POST("/invitations/accept", { body: { token } }));
    redirect(`/${brandSlug}`);
  });
}
