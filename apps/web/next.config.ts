import type { NextConfig } from "next";
import createNextIntlPlugin from "next-intl/plugin";

const nextConfig: NextConfig = {
  // 建置出只含執行所需檔案的 .next/standalone，Docker 映像檔不用整包 node_modules。
  output: "standalone",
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
