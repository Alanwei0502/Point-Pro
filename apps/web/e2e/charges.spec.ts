import { expect, test } from "@playwright/test";

import { addItem, addTable, addToCart, clockIn, createBrand, fill, seatAtA1, setUpCounter } from "./support";

// 應付金額不只是餐點的總和：服務費要讓店員、顧客與帳單看到同一個數字。
test("內用加收服務費，顧客、店員與帳單的金額一致", async ({ page, browser }) => {
  const { brand, orderUrl } = await test.step("Given 門市收一成服務費，客人已經入座", async () => {
    const brand = await createBrand(page, "e2e-charge");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await page.goto(`/${brand}/main/settings`);
    await fill(page.locator("main"), { percent: "10" });
    await page.getByRole("button", { name: "儲存服務費" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
    await setUpCounter(page, brand);
    await clockIn(page);
    return { brand, orderUrl: await seatAtA1(page) };
  });

  await test.step("Then 顧客點餐前就知道要加收多少，點完看得到明細", async () => {
    const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
    await guest.goto(orderUrl);
    await expect(guest.getByText("內用另外加收 10% 服務費。")).toBeVisible();
    await addToCart(guest, "牛肉麵");
    await guest.getByRole("button", { name: /送出訂單/ }).click();
    await expect(guest.getByText("合計 $198")).toBeVisible();
    await expect(guest.getByRole("definition").filter({ hasText: "$18" }).last()).toBeVisible();
  });

  await test.step("When 店員結帳，Then 收的是包含服務費的金額", async () => {
    await expect(page.getByText("合計 $198")).toBeVisible({ timeout: 30_000 });
    await expect(page.getByText("服務費 10%")).toBeVisible();
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByRole("button", { name: "確認收到 $198" }).click();
    await expect(page.getByRole("paragraph").filter({ hasText: "合計 $198 已結帳" })).toBeVisible();
    await page.goto("/pos/bills");
    await expect(page.getByText(/含服務費 \$18/)).toBeVisible();
    await page.goto(`/${brand}/main`);
    await expect(page.getByText("含服務費 $18")).toBeVisible();
  });
});
