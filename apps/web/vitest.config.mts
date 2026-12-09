import { fileURLToPath } from "node:url";

import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: {
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },
  test: {
    // 目前只測純 TypeScript 邏輯；之後要測 React 元件時再加 jsdom 與 Testing Library。
    environment: "node",
    include: ["src/**/*.test.ts", "src/**/*.test.tsx"],
    server: {
      deps: {
        // next-intl 的 ESM 寫 `import "next/server"` 沒有副檔名，Node 直接載入會找不到；
        // 交給 Vite 處理就能解析（測 proxy.ts 時需要）。
        inline: ["next-intl"],
      },
    },
  },
});
