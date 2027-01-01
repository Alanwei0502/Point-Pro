import { type Page } from "@playwright/test";

import { expect, test } from "./record";
import { addItem, addTable, clockIn, createBrand, quickAdd, seatAtA1, setUpCounter } from "./support";

// 剛打開的頁面還會收到前一個操作的即時更新，之後按上一頁會剛好被它補上，測不出問題。
// 店員平常都會停留一下才操作，所以送出之前等它過去。
const settle = (page: Page) => page.waitForTimeout(3_000);

// 送出之後會清掉瀏覽器留著的頁面。Next.js 按上一頁時只看留著的，沒有就停在骨架畫面，不會自己讀取。
test("送出後按上一頁，看得到最新的內容，不會停在載入中", async ({ page }) => {
  await test.step("Given 客人坐在 A1", async () => {
    const brand = await createBrand(page, "e2e-back");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    await seatAtA1(page);
  });
  const visit = page.url();

  await test.step("When 送出訂單後按上一頁，Then 回到點餐畫面，購物車是空的", async () => {
    await page.getByRole("link", { name: "點餐" }).first().click();
    await quickAdd(page, "牛肉麵");
    await settle(page);
    await page.getByRole("button", { name: /送出/ }).click();
    await page.waitForURL(visit);
    await expect(page.getByText(/合計.*180/)).toBeVisible();
    await page.goBack();
    await expect(page.getByRole("button", { name: /牛肉麵/ }).first()).toBeVisible();
    await expect(page.getByText("點選餐點加入")).toBeVisible();
  });

  await test.step("When 結帳並離席後按上一頁，Then 看到已經離席", async () => {
    await page.goto(visit);
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByRole("dialog").getByRole("button", { name: /確認收到/ }).click();
    await expect(page.getByRole("dialog")).toBeHidden();
    await settle(page);
    await page.getByRole("button", { name: "離席" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "離席" }).click();
    await page.waitForURL("**/pos/floor");
    await page.goBack();
    await expect(page.getByText("已離席")).toBeVisible();
  });
});
