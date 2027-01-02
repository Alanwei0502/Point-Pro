import { cookies } from "next/headers";

import { api } from "@/lib/api/client";
import { DEVICE_COOKIE } from "@/lib/auth/cookies";
import { parseReport } from "@/lib/presence";

// 轉送門市裝置的回報。用裝置憑證，停在輸入 PIN 的畫面時也能回報。
export async function POST(request: Request) {
  const token = (await cookies()).get(DEVICE_COOKIE)?.value;
  if (!token) {
    return new Response(null, { status: 204 }); // 還沒綁定，沒有什麼要回報
  }
  const body = parseReport(await request.text());
  try {
    const { response } = await api.PUT("/device/presence", { headers: { "Device-Token": token }, body });
    return new Response(null, { status: response.status });
  } catch {
    return new Response(null, { status: 502 });
  }
}
