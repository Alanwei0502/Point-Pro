import "server-only";

import { apiBaseUrl } from "./client";

const eventStream = {
  "Content-Type": "text/event-stream",
  // no-transform：不要壓縮，壓縮會先累積資料才送出。
  "Cache-Control": "no-cache, no-transform",
};

// 把 Go API 的即時更新轉送給瀏覽器。EventSource 不能自訂 header，
// 所以由 Next.js 從 cookie 取出憑證，再帶著 header 連到 Go。
export async function relayEvents(
  request: Request,
  brand: string,
  location: string,
  headers: Record<string, string>,
): Promise<Response> {
  const path = `/brands/${encodeURIComponent(brand)}/locations/${encodeURIComponent(location)}/events`;
  let upstream: Response;
  try {
    upstream = await fetch(apiBaseUrl() + path, {
      headers,
      cache: "no-store",
      signal: request.signal, // 瀏覽器離開時，也結束和 Go 的連線。
    });
  } catch {
    return new Response(null, { status: 502 });
  }
  if (upstream.status === 401) {
    await upstream.body?.cancel();
    return expired();
  }
  if (!upstream.ok) {
    await upstream.body?.cancel();
    return new Response(null, { status: upstream.status });
  }
  return new Response(upstream.body, { headers: eventStream });
}

// 憑證失效：請畫面重新讀取，頁面本身會導向登入頁。
export const expired = () => new Response("event: changed\ndata:\n\n", { headers: eventStream });
