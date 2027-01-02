import type { Page } from "@playwright/test";

import { expect, test } from "../e2e/record";
import { scenarios } from "../src/features/site/scenarios";

const notRun = "這是示範，這個動作不會真的執行。";
const notIncluded = "示範沒有收錄這一頁。";

// 示範的提示在頁面最外層，和系統自己的訊息分開。
const notice = (page: Page) => page.locator("html > div").getByRole("status");

// 只有最下方的提示，操作介面裡不再重複說一次。按鈕也要恢復，可以再按。
async function expectNotRun(page: Page) {
  await expect(notice(page)).toHaveText(notRun);
  await expect(page.locator("[aria-busy=true]")).toHaveCount(0);
  await expect(page.locator("body").getByText(notRun)).toHaveCount(0);
  await expect(page.locator("body [data-slot=alert]").filter({ visible: true })).toHaveCount(0);
}

// 任何一頁都不該有錯誤：React 接手失敗、少了檔案，都會出現在這裡。
function watch(page: Page) {
  const problems: string[] = [];
  page.on("pageerror", (error) => problems.push(error.message));
  page.on("console", (message) => message.type() === "error" && problems.push(message.text()));
  page.on("response", (response) => response.status() >= 400 && problems.push(`${response.status()} ${response.url()}`));
  return problems;
}

for (const [group, items] of Object.entries(scenarios)) {
  for (const locale of ["", "en/"]) {
    test(`入口頁的「${group}」${locale && "（英文）"}每個情境都打得開`, async ({ page }) => {
      const problems = watch(page);
      for (const [item, path] of Object.entries(items)) {
        await test.step(item, async () => {
          await page.goto(locale + path);
          await page.waitForURL((url) => !url.pathname.includes("/go/"));
          await expect(page.locator("html")).toHaveAttribute("lang", locale ? "en" : "zh-TW");
          await expect(page.locator("h1, h2").first()).toBeVisible();
          await page.waitForLoadState("networkidle");
          expect(problems).toEqual([]);
        });
      }
    });
  }
}

test("轉址頁也指定了圖示，瀏覽器不會去網域的根目錄找", async ({ request }) => {
  const html = await (await request.get(scenarios.live.empty)).text();
  const icon = html.match(/<link rel="icon" href="([^"]+)"/)?.[1];
  expect(icon).toBeTruthy();
  expect((await request.get(icon!)).status()).toBe(200);
});

for (const { lang, home, name } of [
  { lang: "中文", home: "/takotable/", name: "章魚小二" },
  { lang: "英文", home: "/takotable/en", name: "Takotable" },
]) {
  test(`點左上角的 logo，回到${lang}的官網首頁`, async ({ page }) => {
    const root = home.replace(/\/$/, "");
    const entry = lang === "英文" ? "/takotable/demo/en/" : "/takotable/demo/";
    for (const [from, path] of [["示範入口", entry], ["即將開放", `${root}/soon`], ["首頁", home]]) {
      await test.step(`從${from}`, async () => {
        await page.goto(path);
        await page.getByRole("banner").getByRole("link", { name, exact: true }).click();
        await expect(page).toHaveURL((url) => url.pathname === home);
        await expect(page.getByRole("banner").getByRole("link", { name, exact: true })).toBeVisible();
      });
    }
  });
}

test("從入口頁走進門市：換頁、換人、輸入 PIN", async ({ page }) => {
  await test.step("從入口頁到座位圖，再打開一桌", async () => {
    await page.goto("");
    await page.getByRole("link", { name: /^門市裝置/ }).click();
    await page.getByRole("link", { name: "B1", exact: true }).click();
    await expect(page.getByRole("heading", { name: "B1" })).toBeVisible();
  });
  await test.step("上一頁與選單都能用", async () => {
    await page.goBack();
    await page.getByRole("link", { name: "帳單" }).click();
    await expect(page.getByRole("heading", { name: "帳單" })).toBeVisible();
  });
  await test.step("換人之後點名字、輸入 PIN，回到現場", async () => {
    await page.getByRole("button", { name: "換人" }).click();
    await page.getByRole("button", { name: "小美" }).click();
    for (const digit of "123456") {
      await page.getByRole("button", { name: digit, exact: true }).click();
    }
    await page.waitForURL(/pos\/floor\/$/);
  });
  await test.step("回到入口頁", async () => {
    await page.getByRole("link", { name: "看所有情境" }).click();
    await expect(page.getByRole("heading", { name: "所有情境" })).toBeVisible();
  });
});

test("客人點餐：可以加進購物車，送出時說明這是示範", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto(scenarios.ordering.again);
  await page.waitForURL(/shop\/o/);
  await page.waitForLoadState("networkidle"); // JS 載入完才按得動，線上比本機慢
  await test.step("選辣度，加進購物車", async () => {
    await page.getByRole("button", { name: /三杯雞/ }).click();
    await page.getByRole("dialog").getByText("小辣").click();
    await page.getByRole("dialog").getByRole("button", { name: /加入/ }).click();
  });
  await test.step("送出", async () => {
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await expectNotRun(page);
  });
});

test("結帳：看得到付款方式，確認收款不會執行", async ({ page }) => {
  await page.goto(scenarios.live.calling);
  await page.getByRole("button", { name: "結帳", exact: true }).click();
  await page.getByRole("button", { name: /確認收到/ }).click();
  await expectNotRun(page);
});

test("廚房：按上菜只有下方的提示", async ({ page }) => {
  await page.goto(scenarios.ordering.kitchen);
  await page.getByRole("button", { name: /全部上菜/ }).first().click();
  await expectNotRun(page);
});

test("切換語系，留在同一頁", async ({ page }) => {
  await page.goto(scenarios.locations.sales);
  await page.getByRole("button", { name: "English" }).click();
  await page.waitForURL(/en\/app\/abc\/zhongshan\/$/);
  await page.getByRole("button", { name: "繁體中文" }).click();
  await page.waitForURL(/demo\/app\/abc\/zhongshan\/$/);
});

test("查詢訂位：收錄的條件可以換，沒有收錄的會說明", async ({ page }) => {
  await page.goto(scenarios.reservations.book);
  await page.getByLabel("人數").selectOption("4");
  await page.getByRole("button", { name: "查詢時段" }).click();
  await page.waitForURL(/party=4/);
  await expect(page.getByLabel("人數")).toHaveValue("4");

  const last = await page.getByLabel("日期").getAttribute("max");
  await page.getByLabel("日期").fill(last!);
  await page.getByRole("button", { name: "查詢時段" }).click();
  await expect(notice(page)).toHaveText(notIncluded);
});

test("登出與下載報表不會離開示範", async ({ page }) => {
  await page.goto(scenarios.locations.sales);
  await page.getByRole("button", { name: "下載 CSV" }).click();
  await expect(notice(page)).toHaveText(notIncluded);
  await page.getByRole("button", { name: "登出" }).click();
  await expect(page).toHaveURL(/zhongshan\/$/);
});
