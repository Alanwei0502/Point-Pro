import { hasLocale } from "next-intl";
import createMiddleware from "next-intl/middleware";
import { NextRequest, NextResponse } from "next/server";

import { LOCALE_MAX_AGE, routing } from "./i18n/routing";
import { ACCESS_COOKIE, clearTokens, REFRESH_COOKIE, saveTokens } from "./lib/auth/cookies";
import { refreshTokens, type Tokens } from "./lib/auth/oidc";
import { contentSecurityPolicy } from "./lib/content-security";
import { env } from "./lib/env";
import { internalPath, siteOf } from "./lib/hosts";
import { marketingPath } from "./lib/marketing";

const localize = createMiddleware(routing);

// Next.js 16 的 proxy（以前叫 middleware）：每個請求進到頁面之前先經過這裡。
//   1. 依網域決定是產品首頁、後台還是某個品牌的顧客頁面
//   2. 後台：沒有登入就跳到登入頁；access token 過期就用 refresh token 換新的
//   3. 決定語系，內部改寫到 /[locale]/...（產品首頁依網址，其他依 cookie）
//   4. 加上 Content-Security-Policy。圖片的網域每個環境不同，所以不能在建置時寫進 next.config.ts
export default async function proxy(request: NextRequest) {
  const response = await route(request);
  response.headers.set("Content-Security-Policy", contentSecurityPolicy());
  return response;
}

async function route(request: NextRequest) {
  const site = siteOf(request.headers.get("host") ?? "", env.rootDomain);
  const { pathname, search } = request.nextUrl;

  if (pathname === "/auth" || pathname.startsWith("/auth/")) {
    // 登入、回跳、登出是 Route Handler，不分語系，而且只存在於後台網域。
    return site.kind === "app" ? NextResponse.next() : new NextResponse(null, { status: 404 });
  }

  if (site.kind === "marketing") {
    if (pathname === "/start") {
      return NextResponse.redirect(env.appUrl);
    }
    // 語系由網址決定，不讀也不寫 cookie，整頁都可以由 CDN 快取。
    const page = marketingPath(pathname);
    const url = request.nextUrl.clone();
    url.pathname = `/${page.locale}${internalPath(site, page.pathname)}`;
    return NextResponse.rewrite(url);
  }

  // 切換語系時，next-intl 會前往 /{語系}/...，預期由這裡拿掉語系並記住選擇。
  // 要在加上 /app、/shop 之前處理，否則語系會被當成品牌或門市的代稱，變成 404。
  // 代稱至少 3 個字、只有小寫，所以不會和 en、zh-TW 相同。
  const [, first, ...rest] = pathname.split("/");
  if (hasLocale(routing.locales, first)) {
    const url = request.nextUrl.clone();
    url.pathname = `/${rest.join("/")}`;
    const response = NextResponse.redirect(url);
    response.cookies.set("NEXT_LOCALE", first, { maxAge: LOCALE_MAX_AGE, path: "/", sameSite: "lax" });
    return response;
  }

  let renewed: Tokens | undefined;
  if (site.kind === "app" && !isTerminal(pathname) && !request.cookies.has(ACCESS_COOKIE)) {
    renewed = await renew(request.cookies.get(REFRESH_COOKIE)?.value);
    if (!renewed) {
      const login = new URL("/auth/login", env.appUrl);
      login.searchParams.set("returnTo", pathname + search);
      const response = NextResponse.redirect(login);
      clearTokens(response.cookies);
      return response;
    }
    // 這次請求的頁面也要拿得到新的 token，不能等瀏覽器下次帶上來。
    request.cookies.set(ACCESS_COOKIE, renewed.accessToken);
  }

  const url = request.nextUrl.clone();
  url.pathname = internalPath(site, pathname);
  const response = localize(new NextRequest(url, { headers: request.headers }));
  if (renewed) {
    saveTokens(response.cookies, renewed);
  }
  return response;
}

// 門市裝置的畫面不用帳號登入，由裝置憑證與 PIN 保護（見 lib/pos.ts）。
const isTerminal = (pathname: string) => pathname === "/pos" || pathname.startsWith("/pos/");

async function renew(refreshToken: string | undefined): Promise<Tokens | undefined> {
  if (!refreshToken) {
    return undefined;
  }
  try {
    return await refreshTokens(refreshToken);
  } catch {
    // refresh token 過期、被撤銷，或本機的登入服務重新啟動過：重新登入。
    return undefined;
  }
}

export const config = {
  // 排除 /api、Next.js 內部檔案與有副檔名的靜態檔。
  // /api/* 屬於 Go API：Caddy 會直接轉給 Go，不會進到 Next.js（見 infra/local/Caddyfile）。
  // 所以 Next.js 自己的 Route Handler（例如登入的 callback）不要放在 app/api/，改用 /auth/... 等路徑。
  // api 後面一定要接 / 或結尾：否則 /apisushi/... 這種以 api 開頭的品牌網址也會被排除，
  // 沒經過這裡就不會改寫到 /[locale]/...，結果是 404。
  // 含「.」的路徑一律當成靜態檔，所以品牌與門市的網址代稱不能有「.」。
  matcher: "/((?!api(?:/|$)|_next|_vercel|.*\\..*).*)",
};
