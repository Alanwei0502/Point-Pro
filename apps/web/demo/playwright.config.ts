import { defineConfig } from "@playwright/test";

import e2e from "../playwright.config";

// 檢查產生好的示範網站（make demo），發布之前執行。
export default defineConfig({
  ...e2e,
  testDir: ".",
  testMatch: "*.spec.ts",
  timeout: 60_000,
  fullyParallel: true,
  reporter: [["list"], ["../e2e/record-reporter.ts", { outputFile: "demo-record.html" }]],
  use: { ...e2e.use, baseURL: "http://localhost:4173/takotable/demo/", viewport: { width: 1180, height: 820 } },
  webServer: { command: "node serve.ts", url: "http://localhost:4173/takotable/demo/", reuseExistingServer: !process.env.CI },
});
