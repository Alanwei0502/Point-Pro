"use server";

import { revalidatePath } from "next/cache";

import type { ActionState } from "@/lib/action-state";
import { attempt, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";
import { env } from "@/lib/env";

function memberInput(form: FormData) {
  return {
    role: text(form, "role") === "admin" ? ("admin" as const) : ("manager" as const),
    displayName: text(form, "displayName"),
    locations: form.getAll("locations").map(String),
  };
}

export async function invite(brand: string, _: ActionState, form: FormData): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    const { token } = unwrap(
      await api.POST("/brands/{brand}/invitations", {
        params: { path: { brand } },
        body: memberInput(form),
      }),
    );
    revalidatePath("/", "layout");
    return { link: new URL(`/invite/${token}`, env.appUrl).href };
  });
}

export async function revokeInvitation(brand: string, invitation: string): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/invitations/{invitation}", {
        params: { path: { brand, invitation } },
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function updateMember(
  brand: string,
  member: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/members/{member}", {
        params: { path: { brand, member } },
        body: memberInput(form),
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function removeMember(brand: string, member: string): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/members/{member}", { params: { path: { brand, member } } }),
    );
    revalidatePath("/", "layout");
  });
}
