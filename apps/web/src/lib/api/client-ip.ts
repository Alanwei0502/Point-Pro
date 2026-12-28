import "server-only";

import { headers } from "next/headers";

// 顧客的 IP，由 Caddy 填在 X-Real-IP。Go API 從 Next.js 收到請求，看不到顧客的位址，
// 所以有次數限制的 API 要帶上這個標頭，否則所有顧客會共用同一個額度。
export async function clientIp(): Promise<Record<string, string>> {
  const ip = (await headers()).get("x-real-ip");
  return ip ? { "X-Real-IP": ip } : {};
}
