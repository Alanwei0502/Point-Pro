import { cookies } from "next/headers";

import { api } from "@/lib/api/client";
import type { components } from "@/lib/api/schema";
import { DEVICE_COOKIE } from "@/lib/auth/cookies";
import { env } from "@/lib/env";

// 轉送離線收銀機補傳的紀錄。內容由 API 依契約檢查。
export async function POST(request: Request) {
  // 別的網站不能拿這台裝置的憑證來寫入。
  if (request.headers.get("origin") !== new URL(env.appUrl).origin) {
    return Response.json({ code: "forbidden" }, { status: 403 });
  }
  const token = (await cookies()).get(DEVICE_COOKIE)?.value;
  if (!token) {
    return Response.json({ code: "unauthorized" }, { status: 401 });
  }
  const body = (await request.json().catch(() => undefined)) as components["schemas"]["OfflineRecordInput"] | undefined;
  if (!body) {
    return Response.json({ code: "invalid_request" }, { status: 400 });
  }
  try {
    const { data, error, response } = await api.POST("/device/offline-records", { headers: { "Device-Token": token }, body });
    return Response.json(data ?? error, { status: response.status });
  } catch {
    return Response.json({ code: "internal" }, { status: 502 });
  }
}
