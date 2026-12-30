import { beforeEach, expect, it, vi } from "vitest";

import { guestApi } from "./guest";

const incoming = vi.hoisted(() => ({ headers: {} as Record<string, string> }));
vi.mock("next/headers", () => ({ headers: async () => new Headers(incoming.headers) }));

const fetched = vi.fn<(request: Request) => Promise<Response>>();
beforeEach(() => {
  fetched.mockReset().mockResolvedValue(Response.json({}));
  vi.stubGlobal("fetch", fetched);
});

const sentIp = async () => {
  await (await guestApi()).POST("/visits/lookup", { body: { token: "token" } });
  return fetched.mock.calls[0][0].headers.get("X-Real-IP");
};

it("帶上顧客的 IP，API 才能分別計算次數", async () => {
  incoming.headers = { "x-real-ip": "203.0.113.1" };
  expect(await sentIp()).toBe("203.0.113.1");
});

it("沒有經過 Caddy 時不填，不能讓所有顧客共用同一個額度", async () => {
  incoming.headers = {};
  expect(await sentIp()).toBeNull();
});
