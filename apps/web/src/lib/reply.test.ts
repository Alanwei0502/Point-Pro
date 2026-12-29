import { notFound } from "next/navigation";
import { expect, it } from "vitest";

import { replyOf } from "./reply";

it("收到回應時原樣回傳", async () => {
  expect(await replyOf(Promise.resolve({ error: "table_occupied" }))).toEqual({ error: "table_occupied" });
});

it("網路斷線時回傳錯誤代碼，畫面不會換成錯誤頁", async () => {
  expect(await replyOf(Promise.reject(new TypeError("Failed to fetch")))).toEqual({ error: "no_response" });
});

it("換頁與找不到頁面仍然交給 Next.js 處理", async () => {
  await expect(replyOf(Promise.resolve().then(() => notFound()))).rejects.toThrow("NEXT_HTTP_ERROR_FALLBACK;404");
});
