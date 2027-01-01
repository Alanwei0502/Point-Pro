import { type Page } from "@playwright/test";

import { expect, test } from "./record";
import { addItem, addTable, addToCart, clockIn, createBrand, quickAdd, seatAtA1, setUpCounter } from "./support";

// 餐廳實際使用的尺寸。
const COUNTER = { width: 1366, height: 768 }; // 櫃檯觸控機
const PHONE = { width: 390, height: 844 };

test("點餐畫面依裝置安排，點單不會蓋住菜單", async ({ page, browser }) => {
  const dishes = ["牛肉麵", "滷肉飯", "貢丸湯", "燙青菜", "滷蛋", "豆干"];
  const orderUrl = await test.step("Given 客人坐在 A1，菜單有 6 道菜", async () => {
    const brand = await createBrand(page, "e2e-layout");
    await addItem(page, brand, dishes[0], "180");
    for (const name of dishes.slice(1)) {
      await page.getByRole("link", { name: "新增餐點" }).click();
      const form = page.locator("main:visible");
      await form.locator('[name="name"]').fill(name);
      await form.locator('[name="price"]').fill("50");
      await form.getByRole("button", { name: "儲存" }).click();
      await expect(page.getByRole("link", { name })).toBeVisible();
    }
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    return seatAtA1(page);
  });
  const cart = (on: Page) => on.getByRole("region", { name: "購物車" });

  await test.step("When 店員在櫃檯機替 A1 點餐，Then 標題與點單都寫著 A1", async () => {
    await page.setViewportSize(COUNTER);
    await page.getByRole("link", { name: "點餐", exact: true }).click();
    await expect(page.getByRole("heading", { name: "A1 點餐" })).toBeVisible();
    await expect(cart(page).getByRole("heading", { name: "A1" })).toBeVisible();
  });

  await test.step("When 點了 6 道菜，Then 每一道都還看得到，點單在右側，送出按鈕在畫面內", async () => {
    for (const name of dishes) {
      await quickAdd(page, name);
    }
    await quickAdd(page, "滷蛋");
    await expect(page.getByRole("button", { name: /^滷蛋.*已選 2 份/ })).toBeVisible();

    const panel = (await cart(page).boundingBox())!;
    for (const name of dishes) {
      const dish = (await page.getByRole("button", { name: new RegExp(`^${name}`) }).boundingBox())!;
      expect(dish.x + dish.width).toBeLessThanOrEqual(panel.x);
    }
    await expect(cart(page).getByRole("button", { name: /送出訂單/ })).toBeInViewport({ ratio: 1 });
  });

  await test.step("When 用簡稱搜尋，Then 只留下符合的餐點，點單不變", async () => {
    await page.getByRole("searchbox", { name: "搜尋餐點" }).fill("牛麵");
    await expect(page.getByRole("button", { name: /^牛肉麵/ })).toBeVisible();
    await expect(page.getByRole("button", { name: /^滷肉飯/ })).toBeHidden();
    await expect(cart(page).getByText("共 7 份").filter({ visible: true })).toBeVisible();
    await page.getByRole("searchbox", { name: "搜尋餐點" }).fill("");
  });

  await test.step("When 點那一行補上備註，Then 留在點單裡，送出後寫在訂單上", async () => {
    await cart(page).getByRole("button", { name: "修改燙青菜" }).click();
    const box = page.getByRole("dialog");
    await box.getByLabel("備註").fill("不要蒜");
    await box.getByRole("button", { name: /^儲存/ }).click();
    await expect(cart(page).getByText("不要蒜")).toBeVisible();
    await cart(page).getByRole("button", { name: /送出訂單/ }).click();
    await expect(page.getByRole("heading", { name: "A1", exact: true })).toBeVisible();
    // 只看訂單：換頁的瞬間，上一頁點單裡的備註也還在。
    await expect(page.getByRole("article").getByText("不要蒜")).toBeVisible();
  });

  await test.step("When 顧客用手機加入餐點，Then 購物車收成一條，點開才看到內容", async () => {
    const guest = await (await browser.newContext({ locale: "zh-TW", viewport: PHONE })).newPage();
    await guest.goto(orderUrl);
    for (const name of ["牛肉麵", "滷肉飯", "貢丸湯"]) {
      await addToCart(guest, name);
    }
    await expect(cart(guest).getByText("共 3 份").filter({ visible: true })).toBeVisible();
    await expect(cart(guest).getByText("貢丸湯")).toBeHidden();
    expect((await cart(guest).boundingBox())!.height).toBeLessThan(PHONE.height * 0.2);

    await cart(guest).getByRole("button", { name: "看購物車內容" }).click();
    await expect(cart(guest).getByText("貢丸湯")).toBeVisible();
  });
});
