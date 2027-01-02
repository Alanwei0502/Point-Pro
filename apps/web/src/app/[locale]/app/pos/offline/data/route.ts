import { cookies } from "next/headers";

import { api } from "@/lib/api/client";
import { DEVICE_COOKIE } from "@/lib/auth/cookies";

// 離線收銀機平常存起來的資料。用裝置憑證，停在輸入 PIN 的畫面時也能更新。
export async function GET() {
  const token = (await cookies()).get(DEVICE_COOKIE)?.value;
  if (!token) {
    return new Response(null, { status: 401 });
  }
  try {
    const { data, response } = await api.GET("/device/offline", { headers: { "Device-Token": token } });
    return data ? Response.json(data) : new Response(null, { status: response.status });
  } catch {
    return new Response(null, { status: 502 });
  }
}
