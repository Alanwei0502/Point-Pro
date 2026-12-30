import "server-only";

import { headers } from "next/headers";
import createClient from "openapi-fetch";

import { apiBaseUrl } from "./client";
import type { paths } from "./schema";

// 替顧客呼叫不用登入的 API，並帶上顧客的 IP（由 Caddy 填在 X-Real-IP）：
// 這些 API 限制每個 IP 的次數，而 Go API 從 Next.js 收到請求，看不到顧客的位址。
// 所有顧客共用的快取（lib/shop.ts）不屬於任何人，用 client.ts 的 api。
export async function guestApi() {
  const ip = (await headers()).get("x-real-ip");
  return createClient<paths>({ baseUrl: apiBaseUrl(), headers: ip ? { "X-Real-IP": ip } : {} });
}
