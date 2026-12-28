import "server-only";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { cache } from "react";

import { api } from "./api/client";
import { ApiError, unwrap } from "./api/result";
import { DEVICE_COOKIE, OPERATOR_COOKIE } from "./auth/cookies";

// 這台瀏覽器綁定的門市；沒有綁定或已經被撤銷時是 undefined。
export const getDevice = cache(async () => {
  const token = (await cookies()).get(DEVICE_COOKIE)?.value;
  return token ? valid(api.GET("/device", { headers: { "Device-Token": token } })) : undefined;
});

// 目前操作的人；還沒輸入 PIN 或已經過期時是 undefined。
export const getOperator = cache(async () => {
  const token = (await cookies()).get(OPERATOR_COOKIE)?.value;
  return token ? valid(api.GET("/device/operator", { headers: { "Operator-Token": token } })) : undefined;
});

// 門市裝置畫面需要的資料；少了任何一個就回到輸入 PIN 的畫面。
export async function getTerminal() {
  const [device, operator] = await Promise.all([getDevice(), getOperator()]);
  if (!device || !operator) {
    redirect("/pos");
  }
  return { brand: device.brand, location: device.location, suspended: device.suspended, operator };
}

async function valid<T>(request: Promise<Parameters<typeof unwrap<T>>[0]>): Promise<T | undefined> {
  try {
    return unwrap(await request);
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return undefined;
    }
    throw error;
  }
}
