"use server";

import { revalidatePath } from "next/cache";

import type { ActionState } from "@/lib/action-state";
import { attempt, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { sessionApi } from "@/lib/auth/session";

// brand、location 由頁面用 bind 帶入，仍然是使用者可以竄改的值；權限由 Go API 判斷。
export async function createLocation(brand: string, _: ActionState, form: FormData): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations", {
        params: { path: { brand } },
        body: { slug: text(form, "slug"), name: text(form, "name") },
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function renameLocation(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.PATCH("/brands/{brand}/locations/{location}", {
        params: { path: { brand, location } },
        body: { name: text(form, "name") },
      }),
    );
    revalidatePath("/", "layout");
  });
}
