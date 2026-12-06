import createMiddleware from "next-intl/middleware";

import { routing } from "./i18n/routing";

// Next.js 16 的 proxy（以前叫 middleware）：每個請求進到頁面之前先經過這裡。
// 目前只做語系：讀 cookie / Accept-Language 決定語系，內部改寫到 /[locale]/...。
// 之後的子網域（{brand}.pointpro.xxx）也會在這裡改寫。
export default createMiddleware(routing);

export const config = {
  // 排除 API、Next.js 內部檔案與有副檔名的靜態檔。
  matcher: "/((?!api|_next|_vercel|.*\\..*).*)",
};
