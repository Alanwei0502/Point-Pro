import { expect, test } from "@playwright/test";

import { addItem, clockIn, createBrand, dialog, fill, hydrated, quickAdd, setUpCounter } from "./support";

test("店家自訂街口支付，結帳時可以選，對帳時分開列", async ({ page }) => {
  const brand = await test.step("Given 店長新增了街口支付，店員開了一張外帶", async () => {
    const brand = await createBrand(page, "e2e-method");
    await addItem(page, brand, "牛肉麵", "180");
    await page.goto(`/${brand}/main/settings`);
    await hydrated(page.getByRole("button", { name: "新增付款方式" }));
    await dialog(page, "新增付款方式", { name: "街口支付" });
    await expect(page.getByRole("listitem").filter({ hasText: "街口支付" })).toBeVisible();
    await setUpCounter(page, brand);
    await clockIn(page);
    await page.goto("/pos/takeout");
    await quickAdd(page, "牛肉麵");
    await fill(page.locator("main"), { customerName: "林小姐" });
    await page.getByRole("button", { name: /送出訂單/ }).click();
    return brand;
  });

  await test.step("When 結帳選街口支付，Then 提醒先確認收到錢，不用算找零", async () => {
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    const box = page.getByRole("dialog");
    await box.getByText("街口支付").click();
    await expect(box.getByText("請先確認已經收到 $180")).toBeVisible();
    await expect(box.getByLabel("收到的金額")).toBeHidden();
    await box.getByRole("button", { name: "確認收到 $180" }).click();
    await expect(page.getByText("已結帳", { exact: true }).filter({ visible: true })).toBeVisible();
  });

  await test.step("Then 帳單、當天的小計與營業額都寫街口支付", async () => {
    await page.goto("/pos/bills");
    await expect(page.getByText("街口支付 $180", { exact: true })).toBeVisible();
    await expect(page.getByText(/· 街口支付 · 小陳/)).toBeVisible();
    await page.goto(`/${brand}/main`);
    await expect(page.getByText("街口支付", { exact: true })).toBeVisible();
  });

  await test.step("When 店長刪除它，Then 以前的帳單還在，作廢時提醒自己退款", async () => {
    await page.goto(`/${brand}/main/settings`);
    const row = page.getByRole("listitem").filter({ hasText: "街口支付" });
    await hydrated(row.getByRole("button"));
    await row.getByRole("button").click();
    await page.getByRole("dialog").locator("button[type=submit]").click();
    await expect(row).toBeHidden();
    await page.goto("/pos/bills");
    await expect(page.getByText(/· 街口支付 · 小陳/)).toBeVisible();
    const voided = page.getByRole("button", { name: /作廢/ });
    await hydrated(voided);
    await voided.click();
    await expect(page.getByText("請自己用「街口支付」退款給顧客")).toBeVisible();
  });
});
