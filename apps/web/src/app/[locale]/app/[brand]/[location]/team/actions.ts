"use server";

import { revalidatePath } from "next/cache";
import { cookies } from "next/headers";

import type { ActionState } from "@/lib/action-state";
import { attempt, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { cookieOptions, DEVICE_COOKIE, DEVICE_MAX_AGE, OPERATOR_COOKIE } from "@/lib/auth/cookies";
import { sessionApi } from "@/lib/auth/session";

export async function createStaff(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.POST("/brands/{brand}/locations/{location}/staff", {
        params: { path: { brand, location } },
        body: {
          displayName: text(form, "displayName"),
          employeeNumber: text(form, "employeeNumber"),
          pin: text(form, "pin"),
        },
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function updateStaff(
  brand: string,
  location: string,
  member: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/staff/{member}", {
        params: { path: { brand, location, member } },
        body: {
          displayName: text(form, "displayName"),
          employeeNumber: text(form, "employeeNumber"),
          pin: text(form, "pin") || undefined,
        },
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function removeStaff(brand: string, location: string, member: string): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/staff/{member}", {
        params: { path: { brand, location, member } },
      }),
    );
    revalidatePath("/", "layout");
  });
}

export async function setMyPin(brand: string, _: ActionState, form: FormData): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/pin", {
        params: { path: { brand } },
        body: { employeeNumber: text(form, "employeeNumber"), pin: text(form, "pin") },
      }),
    );
    revalidatePath("/", "layout");
  });
}

// 綁定的是「正在使用的這個瀏覽器」：憑證直接存進 HttpOnly cookie，畫面上不會出現。
export async function bindDevice(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    const { token } = unwrap(
      await api.POST("/brands/{brand}/locations/{location}/devices", {
        params: { path: { brand, location } },
        body: { name: text(form, "name") },
      }),
    );
    const jar = await cookies();
    jar.set(DEVICE_COOKIE, token, cookieOptions(DEVICE_MAX_AGE));
    jar.delete(OPERATOR_COOKIE);
    revalidatePath("/", "layout");
  });
}

export async function revokeDevice(brand: string, location: string, device: string): Promise<ActionState> {
  const api = await sessionApi();
  return attempt(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/devices/{device}", {
        params: { path: { brand, location, device } },
      }),
    );
    revalidatePath("/", "layout");
  });
}
