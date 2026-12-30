import { unstable_doesMiddlewareMatch } from "next/experimental/testing/server";
import { NextRequest } from "next/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { refreshTokens } from "./lib/auth/oidc";
import proxy, { config } from "./proxy";

vi.mock("./lib/auth/oidc", () => ({ refreshTokens: vi.fn() }));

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

function visit(url: string, cookie = "") {
  const { host } = new URL(url);
  return proxy(new NextRequest(url, { headers: { host, cookie, "accept-language": "zh-TW" } }));
}

// 內部改寫後的路徑；使用者看到的網址不變。
const rewrittenTo = (response: Response) =>
  new URL(response.headers.get("x-middleware-rewrite") ?? "http://none").pathname;

describe("proxy 依網域分流", () => {
  it.each([
    ["http://localhost/", "/zh-TW/site"],
    ["http://localhost/en", "/en/site"],
    ["http://localhost/english", "/zh-TW/site/english"],
    ["http://sushi-go.localhost/main/menu", "/zh-TW/shop/sushi-go/main/menu"],
  ])("%s 改寫到 %s，不需要登入", async (url, path) => {
    expect(rewrittenTo(await visit(url))).toBe(path);
  });

  it("產品首頁的語系只看網址，不受 cookie 影響，也不寫入 cookie", async () => {
    const response = await visit("http://localhost/", "NEXT_LOCALE=en");
    expect(rewrittenTo(response)).toBe("/zh-TW/site");
    expect(response.headers.get("set-cookie")).toBeNull();
  });

  it.each([
    ["http://app.localhost/en/platform?page=2", "http://app.localhost/platform?page=2", "en"],
    ["http://app.localhost/zh-TW", "http://app.localhost/", "zh-TW"],
    ["http://sushi-go.localhost/en/main/menu", "http://sushi-go.localhost/main/menu", "en"],
  ])("切換語系：%s 轉到 %s，並記住 %s", async (url, target, locale) => {
    const response = await visit(url);
    expect(response.headers.get("location")).toBe(target);
    expect(response.cookies.get("NEXT_LOCALE")?.value).toBe(locale);
  });

  it("/start 轉到後台", async () => {
    const response = await visit("http://localhost/start");
    expect(response.headers.get("location")).toBe("http://app.localhost/");
  });

  it("登入的路徑只存在於後台網域", async () => {
    expect((await visit("http://sushi-go.localhost/auth/login")).status).toBe(404);
  });
});

describe("proxy 保護後台", () => {
  it("沒有登入時跳到登入頁，並記住原本要去的頁面", async () => {
    const response = await visit("http://app.localhost/sushi-go/main?tab=1");
    expect(response.headers.get("location")).toBe(
      "http://app.localhost/auth/login?returnTo=%2Fsushi-go%2Fmain%3Ftab%3D1",
    );
  });

  it("門市裝置的畫面不用帳號登入，名稱相近的品牌仍然要", async () => {
    expect(rewrittenTo(await visit("http://app.localhost/pos/menu"))).toBe("/zh-TW/app/pos/menu");
    expect((await visit("http://app.localhost/pos-shop")).headers.get("location")).toContain("/auth/login");
  });

  it("已登入時顯示後台頁面", async () => {
    const response = await visit("http://app.localhost/sushi-go/main", "pp_access=token");
    expect(rewrittenTo(response)).toBe("/zh-TW/app/sushi-go/main");
  });

  it("access token 過期時換新的，這次請求就用得到，也存回瀏覽器", async () => {
    vi.mocked(refreshTokens).mockResolvedValueOnce({ accessToken: "new-token", expiresIn: 3600 });
    const response = await visit("http://app.localhost/", "pp_refresh=refresh");
    expect(refreshTokens).toHaveBeenCalledWith("refresh");
    expect(response.headers.get("x-middleware-request-cookie")).toContain("pp_access=new-token");
    expect(response.headers.get("set-cookie")).toContain("pp_access=new-token");
    expect(response.headers.get("set-cookie")).toContain("HttpOnly");
  });

  it("refresh token 也失效時重新登入", async () => {
    vi.mocked(refreshTokens).mockRejectedValueOnce(new Error("invalid_grant"));
    const response = await visit("http://app.localhost/", "pp_refresh=old");
    expect(response.headers.get("location")).toContain("/auth/login");
  });
});

describe("proxy 加上 Content-Security-Policy", () => {
  const policy = async (url: string, cookie?: string) => {
    const header = (await visit(url, cookie)).headers.get("content-security-policy") ?? "";
    return new Map(header.split("; ").map((d) => [d.split(" ")[0], d.split(" ").slice(1)]));
  };

  beforeEach(() => {
    vi.stubEnv("IMAGE_ORIGIN", "https://cdn.example.com");
    vi.stubEnv("UPLOAD_ORIGIN", "https://images.s3.example.com");
  });
  afterEach(() => vi.unstubAllEnvs());

  it.each([
    ["產品首頁", "http://localhost/", undefined],
    ["後台", "http://app.localhost/sushi-go", "pp_access=token"],
    ["門市裝置", "http://app.localhost/pos", undefined],
    ["顧客頁", "http://sushi-go.localhost/main/menu", undefined],
  ])("%s只能載入自己網域的程式，也不能被別的網站嵌入", async (_, url, cookie) => {
    const csp = await policy(url, cookie);
    expect(csp.get("default-src")).toEqual(["'self'"]);
    expect(csp.get("script-src")).toEqual(["'self'", "'unsafe-inline'"]);
    expect(csp.get("frame-ancestors")).toEqual(["'none'"]);
  });

  it("只多開放存放餐點圖片的網域：讀取與上傳分開", async () => {
    const csp = await policy("http://sushi-go.localhost/main/menu");
    expect(csp.get("img-src")).toEqual(["'self'", "data:", "https://cdn.example.com"]);
    expect(csp.get("connect-src")).toEqual(["'self'", "https://images.s3.example.com"]);
  });

  it("沒有設定圖片網域時，仍然是有效的設定", async () => {
    vi.unstubAllEnvs();
    expect((await policy("http://localhost/")).get("connect-src")).toEqual(["'self'"]);
  });
});
