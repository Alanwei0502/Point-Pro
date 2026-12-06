import type { Client } from "openapi-fetch";

import type { paths } from "./schema";

export type ApiHealth =
  | { state: "ok"; version: string }
  | { state: "unreachable" };

// 查詢 Go API 的健康狀態。連不上、逾時或回應不是 ok 都視為 unreachable，
// 讓頁面顯示狀態而不是整頁出錯。
// client 由呼叫端傳入，測試時可以換成假的 fetch。
export async function getApiHealth(
  client: Client<paths>,
  timeoutMs = 2000,
): Promise<ApiHealth> {
  try {
    const { data } = await client.GET("/healthz", {
      signal: AbortSignal.timeout(timeoutMs),
    });
    if (data?.status === "ok") {
      return { state: "ok", version: data.version };
    }
  } catch {
    // 連線失敗或逾時：落到下面的 unreachable。
  }
  return { state: "unreachable" };
}
