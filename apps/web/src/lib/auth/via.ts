import "server-only";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import createClient from "openapi-fetch";

import { apiBaseUrl } from "../api/client";
import type { paths } from "../api/schema";
import { OPERATOR_COOKIE } from "./cookies";
import { sessionApi } from "./session";

// 門市的日常操作有兩個入口：後台（用帳號登入）與門市裝置（用員工編號與 PIN）。
// 畫面與動作共用，只差用哪一種憑證呼叫 API。
export type Via = "session" | "operator";

// 憑證失效時要回到哪裡重新登入。
export const loginPath = (via: Via) => (via === "operator" ? "/pos" : "/auth/login");

export async function apiVia(via: Via) {
  if (via === "session") {
    return sessionApi();
  }
  const token = (await cookies()).get(OPERATOR_COOKIE)?.value;
  if (!token) {
    redirect(loginPath(via));
  }
  return createClient<paths>({ baseUrl: apiBaseUrl(), headers: { "Operator-Token": token } });
}
