import { describe, expect, it } from "vitest";

import { marketingHref, marketingPath } from "./marketing";

describe("首頁的連結", () => {
  it("在網域的根目錄時，每個語系的連結都會回到同一個語系", () => {
    for (const locale of ["zh-TW", "en"] as const) {
      expect(marketingPath(marketingHref(locale))).toEqual({ locale, pathname: "/" });
    }
  });

  it("放在子路徑時，切換語系不會離開那個路徑", () => {
    expect(marketingHref("zh-TW", "/takotable")).toBe("/takotable/");
    expect(marketingHref("en", "/takotable")).toBe("/takotable/en");
  });
});
