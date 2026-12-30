import { expect, test } from "@playwright/test";

import { addItem, clockIn, createBrand, dialog, fill, quickAdd, setUpCounter } from "./support";

test("打烊時清點現金，短少時寫備註，店長在後台看得到", async ({ page }) => {
  const brand = await test.step("Given 零用金 $2,000，收了 $180 現金", async () => {
    const brand = await createBrand(page, "e2e-cash");
    await addItem(page, brand, "牛肉麵", "180");
    await page.goto(`/${brand}/main/settings`);
    await fill(page.locator("main"), { amount: "2000" });
    await page.getByRole("button", { name: "儲存零用金" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
    await setUpCounter(page, brand);
    await clockIn(page);
    await page.goto("/pos/takeout");
    await quickAdd(page, "牛肉麵");
    await fill(page.locator("main"), { customerName: "林小姐" });
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByRole("button", { name: /確認收到/ }).click();
    await expect(page.getByText("已結帳", { exact: true }).filter({ visible: true })).toBeVisible();
    return brand;
  });

  await test.step("When 清點到 $2,100，Then 送出後才看到短少 $80", async () => {
    await page.getByRole("link", { name: "帳單" }).click();
    await page.getByRole("link", { name: "清點現金" }).click();
    await page.getByRole("button", { name: "開始清點" }).click();
    const box = page.getByRole("dialog");
    await box.getByLabel("$1,000 ×").fill("2");
    await box.getByLabel("$100 ×").fill("1");
    await expect(box.getByText("共 $2,100")).toBeVisible();
    await expect(page.getByText("應有")).toHaveCount(0);
    await box.getByRole("button", { name: "送出" }).click();
    await expect(page.getByText("短少 $80")).toBeVisible();
    await expect(page.getByText("取出 $100，留 $2,000 在錢櫃。")).toBeVisible();
  });

  await test.step("When 發現數錯，重新清點，Then 舊的標示為已重新清點", async () => {
    await page.getByRole("button", { name: "數錯了，重新清點" }).click();
    const box = page.getByRole("dialog");
    await box.getByLabel("$1,000 ×").fill("2");
    await box.getByLabel("$100 ×").fill("1");
    await box.getByLabel("$50 ×").fill("1");
    await box.getByRole("button", { name: "送出" }).click();
    await expect(page.getByText("短少 $30")).toBeVisible();
    await expect(page.getByText("已重新清點")).toBeVisible();
    await dialog(page, "加上備註", { note: "找錯錢" });
    await expect(page.getByText("備註：找錯錢")).toBeVisible();
  });

  await test.step("Then 店長在後台看得到，但不能清點", async () => {
    await page.goto(`/${brand}/main`);
    await page.getByRole("link", { name: "現金清點紀錄" }).click();
    await expect(page.getByText("短少 $30")).toBeVisible();
    await expect(page.getByText("備註：找錯錢")).toBeVisible();
    await expect(page.getByRole("button", { name: /清點/ })).toHaveCount(0);
  });
});
