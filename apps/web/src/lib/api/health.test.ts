import createClient from "openapi-fetch";
import { describe, expect, it } from "vitest";

import { getApiHealth } from "./health";
import type { paths } from "./schema";

// 用假的 fetch 建立 client，不需要真的啟動 Go API。
function clientWith(fetch: (req: Request) => Promise<Response>) {
  return createClient<paths>({ baseUrl: "http://api.test", fetch });
}

describe("getApiHealth", () => {
  it("API 回 ok 時回傳版本", async () => {
    const client = clientWith(async () =>
      Response.json({ status: "ok", version: "1.2.3" }),
    );

    await expect(getApiHealth(client)).resolves.toEqual({
      state: "ok",
      version: "1.2.3",
    });
  });

  it("打的是 GET /healthz", async () => {
    let called = "";
    const client = clientWith(async (req) => {
      called = `${req.method} ${new URL(req.url).pathname}`;
      return Response.json({ status: "ok", version: "dev" });
    });

    await getApiHealth(client);

    expect(called).toBe("GET /healthz");
  });

  it("API 回 500 時視為 unreachable", async () => {
    const client = clientWith(async () => new Response("boom", { status: 500 }));

    await expect(getApiHealth(client)).resolves.toEqual({ state: "unreachable" });
  });

  it("連線失敗時視為 unreachable，不會丟出例外", async () => {
    const client = clientWith(async () => {
      throw new TypeError("fetch failed");
    });

    await expect(getApiHealth(client)).resolves.toEqual({ state: "unreachable" });
  });

  it("逾時時視為 unreachable", async () => {
    // 模擬一直不回應的 API：等到請求被中斷（逾時）才失敗。
    // 把 request 存在外面的變數：Node 只弱引用 Request 衍生的 signal，
    // 沒人持有它就可能被垃圾回收、收不到 abort（真正的 fetch 會自己持有）。
    let pending: Request | undefined;
    const client = clientWith((req) => {
      pending = req;
      return new Promise((_, reject) => {
        req.signal.addEventListener("abort", () => reject(req.signal.reason));
      });
    });

    await expect(getApiHealth(client, 10)).resolves.toEqual({
      state: "unreachable",
    });
    expect(pending?.signal.aborted).toBe(true);
  });
});
