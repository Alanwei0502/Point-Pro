import { expect, test } from "@playwright/test";

import { addDays, dateIn } from "../src/lib/date";
import { addItem, clockIn, createBrand, fill, quickAdd, setUpCounter } from "./support";

test("斷網時先收了錢，恢復後補登，算在實際收款的那一天", async ({ page }) => {
  const yesterday = addDays(dateIn(new Date().toISOString(), "Asia/Taipei"), -1);

  const brand = await test.step("Given 昨晚收了林小姐 $180，還沒有結帳", async () => {
    const brand = await createBrand(page, "e2e-backdate");
    await addItem(page, brand, "牛肉麵", "180");
    await setUpCounter(page, brand);
    await clockIn(page);
    await page.goto("/pos/takeout");
    await quickAdd(page, "牛肉麵");
    await fill(page.locator("main"), { customerName: "林小姐" });
    await page.getByRole("button", { name: /送出訂單/ }).click();
    return brand;
  });

  await test.step("When 補登時填了超過七天前的時間，Then 說明原因，不會結帳", async () => {
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    const box = page.getByRole("dialog");
    await expect(box.getByLabel("實際收款的時間")).toBeHidden();
    await box.getByLabel(/^補登/).check();
    await box.getByLabel("實際收款的時間").fill(`${addDays(yesterday, -10)}T20:15`);
    await box.getByRole("button", { name: /確認收到/ }).click();
    await expect(box.getByText("實際收款的時間要在過去七天內，不能是未來。")).toBeVisible();
  });

  await test.step("When 改填昨晚 20:15，Then 結帳完成", async () => {
    const box = page.getByRole("dialog");
    await box.getByLabel("實際收款的時間").fill(`${yesterday}T20:15`);
    await box.getByRole("button", { name: /確認收到/ }).click();
    await expect(page.getByText("已結帳", { exact: true }).filter({ visible: true })).toBeVisible();
  });

  await test.step("Then 算在昨天的帳單，並看得到是補登的；今天沒有", async () => {
    await page.goto("/pos/bills");
    await expect(page.getByText("這一天沒有帳單。")).toBeVisible();
    await page.goto(`/pos/bills?date=${yesterday}`);
    await expect(page.getByText("實收 $180")).toBeVisible();
    await expect(page.getByText(/^20:15 · .+ 補登/)).toBeVisible();
  });

  await test.step("Then 店長在操作紀錄看得到誰補登、金額與時間", async () => {
    await page.goto(`/${brand}/activity`);
    await expect(page.getByText(`補登本店的帳單 $180，實際收款時間 ${yesterday} 20:15`)).toBeVisible();
  });
});
