import { beforeEach, expect, test, vi } from "vitest";

const POST = vi.hoisted(() => vi.fn());
vi.mock("@/lib/api/guest", () => ({ guestApi: async () => ({ POST }) }));

import { pageVersion } from "@/lib/page-version";

import { GET } from "./route";

const get = () => GET(new Request("http://sushi-go.localhost/o/token/version"), { params: Promise.resolve({ locale: "zh-TW", brand: "sushi-go", token: "token" }) });
const rejected = (status: number, code: string) => ({ error: { code, message: "" }, response: new Response(null, { status }) });

beforeEach(() => {
  POST.mockReset();
});

test("回傳的版本和頁面上的相同，才不會一直重新讀取", async () => {
  POST.mockResolvedValue({ data: { version: "abc" }, response: new Response() });
  const response = await get();
  expect(response.status).toBe(200);
  expect(response.headers.get("Cache-Control")).toBe("no-store");
  expect(await response.text()).toBe(pageVersion("abc"));
  expect(POST).toHaveBeenCalledWith("/visits/lookup", expect.objectContaining({ body: { token: "token" } }));
});

test("品牌停用或連結失效時，讓頁面重新讀取，由頁面說明原因", async () => {
  for (const answer of [rejected(403, "brand_suspended"), rejected(404, "not_found")]) {
    POST.mockResolvedValue(answer);
    const response = await get();
    expect(response.status).toBe(200);
    expect(await response.text()).not.toBe(pageVersion("abc"));
  }
});

test("API 連不上或出錯時回傳失敗，頁面維持原狀", async () => {
  POST.mockResolvedValue(rejected(500, "internal"));
  expect((await get()).status).toBe(502);
  POST.mockRejectedValue(new TypeError("fetch failed"));
  expect((await get()).status).toBe(502);
});

test("查詢太頻繁時頁面維持原狀，不能因為重新讀取又多查一次", async () => {
  POST.mockResolvedValue(rejected(429, "rate_limited"));
  expect((await get()).ok).toBe(false);
});
