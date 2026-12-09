import { unstable_doesMiddlewareMatch } from "next/experimental/testing/server";
import { describe, expect, it } from "vitest";

import { config } from "./proxy";

function runsOn(url: string) {
  return unstable_doesMiddlewareMatch({ config, nextConfig: {}, url });
}

describe("proxy 的 matcher", () => {
  it.each(["/", "/apisushi/main", "/api-kitchen", "/brand/location/menu"])(
    "頁面網址 %s 會經過 proxy（才會改寫到 /[locale]/...）",
    (url) => {
      expect(runsOn(url)).toBe(true);
    },
  );

  it.each(["/api", "/api/auth/callback", "/_next/static/chunk.js", "/favicon.ico"])(
    "API 與靜態檔 %s 不經過 proxy",
    (url) => {
      expect(runsOn(url)).toBe(false);
    },
  );
});
