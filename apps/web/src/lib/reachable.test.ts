import { afterEach, expect, test, vi } from "vitest";

import { reachable } from "./reachable";

afterEach(() => vi.unstubAllGlobals());

const answering = (fetch: () => Promise<Response>) => vi.stubGlobal("fetch", fetch);

test("伺服器正常回應才算連得到", async () => {
  answering(async () => new Response(null, { status: 200 }));
  expect(await reachable()).toBe(true);
});

test("斷線，或部署中只有代理伺服器回應時，都算連不到", async () => {
  answering(async () => {
    throw new TypeError("Failed to fetch");
  });
  expect(await reachable()).toBe(false);
  answering(async () => new Response(null, { status: 502 }));
  expect(await reachable()).toBe(false);
});
