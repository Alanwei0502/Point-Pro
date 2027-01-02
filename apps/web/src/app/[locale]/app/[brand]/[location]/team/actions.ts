"use server";

import { cookies } from "next/headers";

import type { ActionState } from "@/lib/action-state";
import { save, text } from "@/lib/api/attempt";
import { unwrap } from "@/lib/api/result";
import { cookieOptions, DEVICE_COOKIE, DEVICE_MAX_AGE, OPERATOR_COOKIE, RECENT_COOKIE } from "@/lib/auth/cookies";
import { sessionApi } from "@/lib/auth/session";

export async function createStaff(
  brand: string,
  location: string,
  _: ActionState,
  form: FormData,
): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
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
  return save(async () => {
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
  });
}

export async function removeStaff(brand: string, location: string, member: string): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/staff/{member}", {
        params: { path: { brand, location, member } },
      }),
    );
  });
}

export async function setMyPin(brand: string, _: ActionState, form: FormData): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/pin", {
        params: { path: { brand } },
        body: { employeeNumber: text(form, "employeeNumber"), pin: text(form, "pin") },
      }),
    );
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
  return save(async () => {
    const { token } = unwrap(
      await api.POST("/brands/{brand}/locations/{location}/devices", {
        params: { path: { brand, location } },
        body: { name: text(form, "name") },
      }),
    );
    const jar = await cookies();
    jar.set(DEVICE_COOKIE, token, cookieOptions(DEVICE_MAX_AGE));
    jar.delete(RECENT_COOKIE); // 可能換到別家門市，原本的人不一定能在這裡操作。
    jar.delete(OPERATOR_COOKIE);
  });
}

export async function revokeDevice(brand: string, location: string, device: string): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.DELETE("/brands/{brand}/locations/{location}/devices/{device}", {
        params: { path: { brand, location, device } },
      }),
    );
  });
}

// device 是 undefined 就是不使用離線收銀。
export async function setOfflineRegister(brand: string, location: string, deviceId: string | undefined): Promise<ActionState> {
  const api = await sessionApi();
  return save(async () => {
    unwrap(
      await api.PUT("/brands/{brand}/locations/{location}/offline-register", {
        params: { path: { brand, location } },
        body: { deviceId },
      }),
    );
  });
}
