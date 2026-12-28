import type { Instrumentation } from "next";

import { logError } from "./lib/log";

// Next.js 在伺服器上遇到沒有處理的錯誤時呼叫。
// 只記錄路由樣板，不記錄網址：顧客頁的網址（/o/{token}）本身就是憑證。
export const onRequestError: Instrumentation.onRequestError = (error, _request, context) => {
  logError("request failed", error, { route: context.routePath, type: context.routeType });
};
