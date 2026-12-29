"use server";

import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { savePublic, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";

export async function createBrand(_: ActionState, form: FormData): Promise<ActionState> {
  const api = await sessionApi();
  const slug = text(form, "slug");
  return savePublic(slug, async () => {
    unwrap(
      await api.POST("/brands", {
        body: {
          slug,
          name: text(form, "name"),
          displayName: text(form, "displayName"),
          location: { slug: text(form, "locationSlug"), name: text(form, "locationName") },
        },
      }),
    );
    redirect(`/${slug}`);
  });
}
