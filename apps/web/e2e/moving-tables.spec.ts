import { expect, test } from "@playwright/test";

import { addItem, addTable, addToCart, clockIn, createBrand, seatAtA1, setUpCounter } from "./support";

test("客人點完餐後換到另一桌", async ({ page, browser }) => {
  const orderUrl = await test.step("Given 客人坐在 A1，A2 是空桌", async () => {
    const brand = await createBrand(page, "e2e-move");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand, "A1");
    await addTable(page, brand, "A2");
    await setUpCounter(page, brand);
    await clockIn(page);
    return seatAtA1(page);
  });
  const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();

  await test.step("And 已經用手機點餐", async () => {
    await guest.goto(orderUrl);
    await addToCart(guest, "牛肉麵");
    await guest.getByRole("button", { name: /送出訂單/ }).click();
    await expect(guest.getByRole("status").filter({ hasText: "訂單已送出" })).toBeVisible();
    await expect(page.getByText(/合計.*180/)).toBeVisible();
  });

  await test.step("When 店員把他們換到 A2，Then 回到這組客人的頁面，訂單還在", async () => {
    await page.getByRole("link", { name: "換桌" }).click();
    const tables = page.getByRole("group", { name: /桌位/ });
    await expect(tables.getByRole("checkbox", { name: /A1/ })).toBeChecked();
    await tables.getByText("A1").click();
    await tables.getByText("A2").click();
    await page.getByRole("button", { name: "換桌" }).click();
    // 入座時打開過的點餐 QR code 也不能又跳出來，擋住整個畫面。
    await expect(page.getByRole("heading", { name: "A2", exact: true })).toBeVisible();
    await expect(page.getByText(/合計.*180/)).toBeVisible();
  });

  await test.step("Then 顧客手機不用重新掃描，顯示 A2", async () => {
    await expect(guest.getByRole("heading", { name: /A2/ })).toBeVisible({ timeout: 20_000 });
  });

  await test.step("Then 待出餐顯示 A2", async () => {
    await page.goto("/pos/orders");
    await expect(page.locator("main").getByText("A2")).toBeVisible();
    await expect(page.locator("main").getByText("A1")).toBeHidden();
  });

  await test.step("Then 現場的 A1 空出來", async () => {
    await page.goto("/pos/floor");
    const map = page.getByRole("group", { name: "座位圖" });
    await expect(map.getByRole("link", { name: /A1.*空桌/ })).toBeVisible();
    await expect(map.getByRole("link", { name: /A2.*用餐中/ })).toBeVisible();
  });
});
