import { describe, expect, it } from "vitest";

import { internalPath, siteOf } from "./hosts";

describe("siteOf", () => {
  it.each([
    ["pointpro.test", { kind: "marketing" }],
    ["www.pointpro.test", { kind: "marketing" }],
    ["app.pointpro.test", { kind: "app" }],
    ["APP.pointpro.test:3000", { kind: "app" }],
    ["sushi-go.pointpro.test", { kind: "shop", brand: "sushi-go" }],
    // 不認識的網域（例如直接用 IP 連進來）顯示產品首頁，不會當成某個品牌。
    ["127.0.0.1:3000", { kind: "marketing" }],
    ["evilpointpro.test", { kind: "marketing" }],
  ])("%s", (host, site) => {
    expect(siteOf(host, "pointpro.test")).toEqual(site);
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
