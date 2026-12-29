import { afterEach, describe, expect, it, vi } from "vitest";

import { GET } from "./route";

vi.mock("server-only", () => ({}));

async function robots(host: string) {
  vi.stubEnv("ROOT_DOMAIN", "pointpro.test");
  vi.stubEnv("APP_URL", "https://app.pointpro.test");
  return (await GET(new Request(`https://${host}/robots.txt`, { headers: { host } }))).text();
}

describe("robots.txt", () => {
  afterEach(() => vi.unstubAllEnvs());

  it("首頁與顧客頁可以收錄，後台不行", async () => {
    expect(await robots("pointpro.test")).toContain("Allow: /\nSitemap: https://pointpro.test/sitemap.xml");
    expect(await robots("sushi-go.pointpro.test")).toContain("Allow: /");
    expect(await robots("app.pointpro.test")).toContain("Disallow: /");
  });

  it("QA 的每個網域都不收錄", async () => {
    vi.stubEnv("NOINDEX", "true");
    for (const host of ["pointpro.test", "sushi-go.pointpro.test", "app.pointpro.test"]) {
      expect(await robots(host)).toBe("User-agent: *\nDisallow: /\n");
    }
  });
});
