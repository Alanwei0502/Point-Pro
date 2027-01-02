import "server-only";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { cache } from "react";

import { api } from "./api/client";
import { load } from "./api/load";
import { ApiError, unwrap } from "./api/result";
import { DEVICE_COOKIE, OPERATOR_COOKIE, RECENT_COOKIE } from "./auth/cookies";
import { apiVia } from "./auth/via";
import { parseOperators } from "./recent-operators";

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

// 在這台裝置上操作過的人，最近的在前面。
export const getRecentOperators = async () => parseOperators((await cookies()).get(RECENT_COOKIE)?.value);

// 門市裝置畫面需要的資料；少了任何一個就回到輸入 PIN 的畫面。
export async function getTerminal() {
  const [device, operator] = await Promise.all([getDevice(), getOperator()]);
  if (!device || !operator) {
    redirect("/pos");
  }
  const { brand, location, suspended, orderingPause, printers, kitchenScreens, receiptPrinting, qrPrinting, pickupBoard, offlineRegister, unconfirmed } = device;
  return { brand, location, suspended, orderingPause, printers, kitchenScreens, receiptPrinting, qrPrinting, pickupBoard, offlineRegister, unconfirmed, operator };
}

// 現場的桌位與客人。頁首的呼叫人數與「現場」頁都要用，同一次產生畫面只讀取一次。
export const getFloor = cache(async () => {
  const [{ brand, location }, api] = await Promise.all([getTerminal(), apiVia("operator")]);
  return load(
    api.GET("/brands/{brand}/locations/{location}/floor", {
      params: { path: { brand: brand.slug, location: location.slug } },
    }),
    "/pos",
  );
});

// 正在候位的客人，以及有沒有開放顧客自己登記。「現場」與「候位」頁都要用。
export const getWaitlist = cache(async () => {
  const [{ brand, location }, api] = await Promise.all([getTerminal(), apiVia("operator")]);
  return load(
    api.GET("/brands/{brand}/locations/{location}/waitlist", {
      params: { path: { brand: brand.slug, location: location.slug } },
    }),
    "/pos",
  );
});

// 對不上、還沒有人處理的離線紀錄，以及離線收銀機是不是還沒連回來。
export async function getUnconfirmed() {
  const [{ brand, location }, api] = await Promise.all([getTerminal(), apiVia("operator")]);
  return load(
    api.GET("/brands/{brand}/locations/{location}/offline-records", {
      params: { path: { brand: brand.slug, location: location.slug } },
    }),
    "/pos",
  );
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
