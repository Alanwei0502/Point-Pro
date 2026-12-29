import { afterEach, expect, test, vi } from "vitest";

import { changedSince } from "./changed";

afterEach(() => vi.unstubAllGlobals());

const answering = (fetch: () => Promise<Response>) => vi.stubGlobal("fetch", fetch);

test("內容和頁面上的相同時，不用重新讀取", async () => {
  answering(async () => new Response("v1"));
  expect(await changedSince("v1", "/o/token/version")).toBe(false);
});

test("內容變了才要重新讀取", async () => {
  answering(async () => new Response("v2"));
  expect(await changedSince("v1", "/o/token/version")).toBe(true);
});

test("斷線或伺服器暫時不能用時不重新讀取，畫面與購物車才會留著", async () => {
  answering(async () => {
    throw new TypeError("Failed to fetch");
  });
  expect(await changedSince("v1", "/o/token/version")).toBe(false);
  answering(async () => new Response("Bad Gateway", { status: 502 }));
  expect(await changedSince("v1", "/o/token/version")).toBe(false);
});
