import { type Browser, expect, type Page, test as base, type TestInfo, type TestStepInfo } from "@playwright/test";

// 測試都從這裡匯入 test：每個步驟結束時截下所有開著的視窗，由 record-reporter.ts 整理成一份紀錄。
export { expect };

// 一個 worker 同時只跑一個測試，所以可以放在模組裡。
let browser: Browser;
let shots = 0;
let seen = new WeakMap<Page, string>();

export const test = base.extend<{ record: void }>({
  record: [
    // 用到 page，結束時的截圖才會在關閉視窗之前。
    async ({ page, browser: current }, use) => {
      browser = current;
      shots = 0;
      seen = new WeakMap();
      await use();
      if (shots === 0 && !page.isClosed()) {
        await shoot(base.info()); // 沒有分步驟的測試，留下最後的畫面
      }
      // 測試自己開的視窗 Playwright 不會關，留著會被截進下一個測試的紀錄。
      await Promise.all(current.contexts().filter((c) => c !== page.context()).map((c) => c.close()));
    },
    { auto: true },
  ],
});

const step = base.step.bind(base);
test.step = Object.assign(
  <T>(title: string, body: Parameters<typeof base.step<T>>[1], options?: Parameters<typeof base.step<T>>[2]) =>
    step(
      title,
      async (info) => {
        try {
          return await body(info);
        } finally {
          await shoot(info); // 失敗時也要，看得到當時的畫面
        }
      },
      options,
    ),
  { skip: base.step.skip },
);

// 附加在 to：用步驟自己的 attach，紀錄才知道是哪一步的。
// 截圖只是紀錄，截不到時不能讓測試失敗。
async function shoot(to: TestInfo | TestStepInfo) {
  for (const page of browser.contexts().flatMap((context) => context.pages())) {
    try {
      const body = await page.screenshot({ type: "jpeg", quality: 60, fullPage: true, timeout: 5_000 });
      const image = body.toString("base64");
      if (page.url() === "about:blank" || seen.get(page) === image) {
        continue; // 和上一步相同
      }
      seen.set(page, image);
      shots++;
      await to.attach((await page.title()) || "沒有標題的頁面", { body, contentType: "image/jpeg" });
    } catch (error) {
      await to.attach("沒有截到畫面", { body: String(error), contentType: "text/plain" });
    }
  }
}
