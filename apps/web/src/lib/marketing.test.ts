import { describe, expect, it } from "vitest";

import { marketingHref, marketingPath, startHref } from "./marketing";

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

describe("登入與開店按鈕的連結", () => {
  it("正式環境的首頁連到 /start，由 proxy 轉到後台", () => {
    expect(startHref("zh-TW", {})).toBe("/start");
    expect(startHref("en", {})).toBe("/start");
  });

  it("展示用的首頁還沒有後台時，連到同一個語系的「即將開放」頁", () => {
    expect(startHref("zh-TW", { basePath: "/takotable" })).toBe("/takotable/soon");
    expect(startHref("en", { basePath: "/takotable" })).toBe("/takotable/en/soon");
  });

  it("沒有設定的 GitHub Actions 變數是空字串，當成還沒有後台", () => {
    expect(startHref("zh-TW", { basePath: "/takotable", appUrl: "" })).toBe("/takotable/soon");
  });

  it("展示用的首頁設定了後台網址時，直接連到後台", () => {
    expect(startHref("en", { basePath: "/takotable", appUrl: "https://app.example.com" })).toBe("https://app.example.com");
  });
});
