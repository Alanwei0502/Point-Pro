import { describe, expect, it } from "vitest";

import { internalPath, siteOf } from "./hosts";

describe("siteOf", () => {
  it.each([
    ["takotable.test", { kind: "marketing" }],
    ["www.takotable.test", { kind: "marketing" }],
    ["app.takotable.test", { kind: "app" }],
    ["APP.takotable.test:3000", { kind: "app" }],
    ["sushi-go.takotable.test", { kind: "shop", brand: "sushi-go" }],
    // 不認識的網域（例如直接用 IP 連進來）顯示產品首頁，不會當成某個品牌。
    ["127.0.0.1:3000", { kind: "marketing" }],
    ["eviltakotable.test", { kind: "marketing" }],
  ])("%s", (host, site) => {
    expect(siteOf(host, "takotable.test")).toEqual(site);
  });
});

describe("internalPath", () => {
  it("每種網站只會改寫到自己的資料夾，從主網域進不去後台頁面", () => {
    expect(internalPath({ kind: "marketing" }, "/")).toBe("/site");
    expect(internalPath({ kind: "marketing" }, "/app/sushi")).toBe("/site/app/sushi");
    expect(internalPath({ kind: "app" }, "/sushi/main")).toBe("/app/sushi/main");
    expect(internalPath({ kind: "shop", brand: "sushi" }, "/main/menu")).toBe(
      "/shop/sushi/main/menu",
    );
  });
});
