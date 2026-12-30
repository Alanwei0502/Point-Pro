import "server-only";

import { env } from "./env";

// 瀏覽器只能載入這裡允許的內容，頁面就算被插入惡意程式，也不能載入外站的檔案或把資料送出去。
//
// 行內程式仍然允許（'unsafe-inline'）：Next.js 用它把資料串流給頁面。改用 nonce 的話，
// 每一頁都要在請求時重新產生，不能預先產生外殼，而網站是最先不夠用的部分（docs/load-test.md）。
// 沒有設定 form-action：瀏覽器連送出後的轉址都會檢查，登出的表單會轉到登入服務。
export function contentSecurityPolicy(): string {
  const dev = process.env.NODE_ENV === "development";
  const sources = {
    "default-src": ["'self'"],
    // React 在開發模式用 eval 顯示錯誤的位置，正式版本不會。
    "script-src": ["'self'", "'unsafe-inline'", dev && "'unsafe-eval'"],
    // 座位圖的位置等等寫在 style 屬性。
    "style-src": ["'self'", "'unsafe-inline'"],
    "img-src": ["'self'", "data:", env.imageOrigin],
    // 餐點圖片由瀏覽器直接上傳。
    "connect-src": ["'self'", env.uploadOrigin],
    "object-src": ["'none'"],
    "base-uri": ["'none'"],
    // 不能被別的網站嵌入，否則可以蓋上假的畫面騙人點擊。
    "frame-ancestors": ["'none'"],
  };
  return Object.entries(sources)
    .map(([name, allowed]) => [name, ...allowed.filter(Boolean)].join(" "))
    .join("; ");
}
