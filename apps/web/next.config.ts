import type { NextConfig } from "next";
import createNextIntlPlugin from "next-intl/plugin";

const nextConfig: NextConfig = {
  // 建置出只含執行所需檔案的 .next/standalone，Docker 映像檔不用整包 node_modules。
  output: "standalone",
  // 只有發布到 GitHub Pages 的作品展示頁會設定：網址是 /Point-Pro，不是網域的根目錄（見 make showcase）。
  basePath: process.env.SHOWCASE_BASE_PATH,
  cacheComponents: true,
  partialPrefetching: true,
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
