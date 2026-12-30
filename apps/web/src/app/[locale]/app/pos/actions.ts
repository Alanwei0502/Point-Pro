"use server";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import type { ActionState } from "@/lib/action-state";
import { attempt, text } from "@/lib/api/attempt";
import { api } from "@/lib/api/client";
import { unwrap } from "@/lib/api/result";
import {
  cookieOptions,
  DEVICE_COOKIE,
  DEVICE_MAX_AGE,
  OPERATOR_COOKIE,
  OPERATOR_MAX_AGE,
  RECENT_COOKIE,
} from "@/lib/auth/cookies";
import { parseOperators, rememberOperator } from "@/lib/recent-operators";

export async function enterPin(_: ActionState, form: FormData): Promise<ActionState> {
  const jar = await cookies();
  const device = jar.get(DEVICE_COOKIE)?.value ?? "";
  const employeeNumber = text(form, "employeeNumber");
  return attempt(async () => {
    const { token } = unwrap(
      await api.POST("/device/operator", {
        headers: { "Device-Token": device },
        body: { employeeNumber, pin: text(form, "pin") },
      }),
    );
    jar.set(OPERATOR_COOKIE, token, cookieOptions(OPERATOR_MAX_AGE));
    // 瀏覽器最多只保留 cookie 400 天；有在使用的裝置就一直延長。
    jar.set(DEVICE_COOKIE, device, cookieOptions(DEVICE_MAX_AGE));
    // PIN 正確才記住。名字以 API 為準，改名後下次就會更新。
    const { displayName } = unwrap(await api.GET("/device/operator", { headers: { "Operator-Token": token } }));
    const recent = rememberOperator(parseOperators(jar.get(RECENT_COOKIE)?.value), { employeeNumber, name: displayName });
    jar.set(RECENT_COOKIE, JSON.stringify(recent), cookieOptions(DEVICE_MAX_AGE));
    redirect("/pos/floor");
  }, "/pos");
}

export async function endOperator(): Promise<ActionState> {
  const jar = await cookies();
  const token = jar.get(OPERATOR_COOKIE)?.value ?? "";
  return attempt(async () => {
    jar.delete(OPERATOR_COOKIE);
    unwrap(await api.DELETE("/device/operator", { headers: { "Operator-Token": token } }));
    redirect("/pos");
  }, "/pos");
}
