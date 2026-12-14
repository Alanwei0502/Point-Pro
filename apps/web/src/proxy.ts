import createMiddleware from "next-intl/middleware";

import { routing } from "./i18n/routing";

// Next.js 16 的 proxy（以前叫 middleware）：每個請求進到頁面之前先經過這裡。
// 目前只做語系：讀 cookie / Accept-Language 決定語系，內部改寫到 /[locale]/...。
// 之後的子網域（{brand}.pointpro.xxx）也會在這裡改寫。
export default createMiddleware(routing);

export const config = {
  // 排除 /api、Next.js 內部檔案與有副檔名的靜態檔。
  // /api/* 屬於 Go API：Caddy 會直接轉給 Go，不會進到 Next.js（見 infra/local/Caddyfile）。
  // 所以 Next.js 自己的 Route Handler（例如登入的 callback）不要放在 app/api/，改用 /auth/... 等路徑。
  // api 後面一定要接 / 或結尾：否則 /apisushi/... 這種以 api 開頭的品牌網址也會被排除，
  // 沒經過這裡就不會改寫到 /[locale]/...，結果是 404。
  // 含「.」的路徑一律當成靜態檔，所以品牌與門市的網址代稱不能有「.」。
  matcher: "/((?!api(?:/|$)|_next|_vercel|.*\\..*).*)",
};
