import { describe, expect, it } from "vitest";

import { safeReturnTo } from "./return-to";

describe("safeReturnTo", () => {
  it.each(["/", "/sushi-go/main", "/invite/abc?x=1"])("保留站內路徑 %s", (path) => {
    expect(safeReturnTo(path)).toBe(path);
  });

  it.each([
    null,
    "",
    "https://evil.test",
    "//evil.test",
    "/\\evil.test",
    "/\t/evil.test",
    "javascript:alert(1)",
  ])("不接受 %j，回到首頁", (value) => {
    expect(safeReturnTo(value)).toBe("/");
  });
});
