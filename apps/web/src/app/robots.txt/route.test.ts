import { afterEach, describe, expect, it, vi } from "vitest";

import { GET } from "./route";

vi.mock("server-only", () => ({}));

async function robots(host: string) {
  vi.stubEnv("ROOT_DOMAIN", "takotable.test");
  vi.stubEnv("APP_URL", "https://app.takotable.test");
  return (await GET(new Request(`https://${host}/robots.txt`, { headers: { host } }))).text();
}

describe("robots.txt", () => {
  afterEach(() => vi.unstubAllEnvs());

  it("首頁與顧客頁可以收錄，後台不行", async () => {
    expect(await robots("takotable.test")).toContain("Allow: /\nSitemap: https://takotable.test/sitemap.xml");
    expect(await robots("sushi-go.takotable.test")).toContain("Allow: /");
    expect(await robots("app.takotable.test")).toContain("Disallow: /");
  });

  it("QA 的每個網域都不收錄", async () => {
    vi.stubEnv("NOINDEX", "true");
    for (const host of ["takotable.test", "sushi-go.takotable.test", "app.takotable.test"]) {
      expect(await robots(host)).toBe("User-agent: *\nDisallow: /\n");
    }
  });
});
