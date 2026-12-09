import { describe, expect, it } from "vitest";

import en from "../../messages/en.json";
import zhTW from "../../messages/zh-TW.json";

// 把巢狀的訊息物件攤平成 key 清單，例如 "ApiHealth.title"。
function keysOf(obj: object, prefix = ""): string[] {
  return Object.entries(obj).flatMap(([key, value]) =>
    typeof value === "object" && value !== null
      ? keysOf(value, `${prefix}${key}.`)
      : [`${prefix}${key}`],
  );
}

describe("訊息檔", () => {
  it("en 與 zh-TW 的 key 完全一致，不會有漏翻的文字", () => {
    expect(keysOf(en).sort()).toEqual(keysOf(zhTW).sort());
  });
});
