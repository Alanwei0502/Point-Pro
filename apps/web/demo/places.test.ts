import { describe, expect, it } from "vitest";

import { folderOf, placeOf, type Place } from "./places";

const floor: Place = { locale: "zh-TW", site: "app", path: "/pos/floor" };

describe("示範網站的網址", () => {
  it.each<[Place, string]>([
    [floor, "app/pos/floor/"],
    [{ ...floor, path: "/" }, "app/"],
    [{ locale: "en", site: "shop", path: "/zhongshan/menu" }, "en/shop/zhongshan/menu/"],
    [{ ...floor, path: "/pos/bills?date=2027-01-01" }, "app/pos/bills/date=2027-01-01/"],
  ])("%o 放在 %s", (place, folder) => {
    expect(folderOf(place)).toBe(folder);
  });

  it("查詢參數的順序不同，仍然是同一頁", () => {
    expect(folderOf({ ...floor, path: "/book?party=2&date=2027-01-01" })).toBe(folderOf({ ...floor, path: "/book?date=2027-01-01&party=2" }));
  });
});

describe("畫面上的連結指向哪一頁", () => {
  it.each<[string, Place | undefined]>([
    ["/pos/bills", { ...floor, path: "/pos/bills" }],
    ["?date=2027-01-01", { ...floor, path: "/pos/floor?date=2027-01-01" }],
    ["http://abc.localhost/zhongshan/menu", { locale: "zh-TW", site: "shop", path: "/zhongshan/menu" }],
    ["http://app.localhost/abc", { ...floor, path: "/abc" }],
    ["/en/pos/floor?x=1", { ...floor, locale: "en", path: "/pos/floor?x=1" }],
    ["tel:0900000001", undefined],
    ["https://example.com/", undefined],
    ["http://[", undefined],
  ])("%s", (href, place) => {
    expect(placeOf(href, floor, "abc")).toEqual(place);
  });
});
