import type { NextConfig } from "next";
import createNextIntlPlugin from "next-intl/plugin";

const nextConfig: NextConfig = {
  // 建置出只含執行所需檔案的 .next/standalone，Docker 映像檔不用整包 node_modules。
  output: "standalone",
  // 不用告訴別人網站用什麼做的。
  poweredByHeader: false,
  // 只有發布到 GitHub Pages 的首頁會設定：網址是 /takotable，不是網域的根目錄（見 make showcase）。
  basePath: process.env.SHOWCASE_BASE_PATH,
  // 只有公開示範（make demo）會設定：頁面存成靜態檔後，JS 與 CSS 要從這個路徑讀取。
  assetPrefix: process.env.DEMO_BASE_PATH,
  cacheComponents: true,
  partialPrefetching: true,
  experimental: {
    // 公開菜單的快取只放在記憶體（上限 50 MB，滿了就丟掉最久沒用的）。
    // 寫進磁碟沒有上限，有人一直打開不存在的網址就會把主機塞滿。
    isrFlushToDisk: false,
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

// 預設讀取 src/i18n/request.ts。
const withNextIntl = createNextIntlPlugin();

export default withNextIntl(nextConfig);
