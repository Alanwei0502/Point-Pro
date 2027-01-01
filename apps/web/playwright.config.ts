import { defineConfig } from "@playwright/test";

// E2E 測試：對已經啟動的開發環境（make dev 或 make preview）操作真的瀏覽器。
export default defineConfig({
  testDir: "e2e",
  // 整個流程要經過很多頁；next dev 第一次開啟每一頁都要編譯。
  timeout: 180_000,
  expect: { timeout: 15_000 },
  forbidOnly: !!process.env.CI,
  reporter: [
    ["list"],
    // 每個步驟的截圖與結果，見 e2e/record.ts。
    ["./e2e/record-reporter.ts", { outputFile: "e2e-record.html" }],
    ...(process.env.CI ? [["github"] as const, ["html", { open: "never" }] as const] : []),
  ],
  use: {
    baseURL: process.env.E2E_URL ?? "http://app.localhost",
    // 用已經安裝的 Chrome（GitHub 的 runner 也有），不用另外下載瀏覽器。
    channel: "chrome",
    locale: "zh-TW",
    actionTimeout: 15_000,
    navigationTimeout: 60_000,
    trace: "retain-on-failure",
  },
});
