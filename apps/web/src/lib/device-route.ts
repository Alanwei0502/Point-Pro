import "server-only";

import { cookies } from "next/headers";

import { DEVICE_COOKIE } from "./auth/cookies";
import { env } from "./env";

// 瀏覽器用裝置憑證寫入時的共同檢查。回傳憑證，或直接回應的錯誤。
export async function deviceOf(request: Request): Promise<string | Response> {
  // 別的網站不能拿這台裝置的憑證來寫入。
  if (request.headers.get("origin") !== new URL(env.appUrl).origin) {
    return Response.json({ code: "forbidden" }, { status: 403 });
  }
  return (await cookies()).get(DEVICE_COOKIE)?.value ?? Response.json({ code: "unauthorized" }, { status: 401 });
}
