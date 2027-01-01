import { expect, test } from "@playwright/test";

import { addItem, addTable, addToCart, clockIn, createBrand, hydrated, seatAtA1, setUpCounter } from "./support";

// 尖峰時段店裡的網路斷掉：畫面不能默默停在舊的內容，恢復之後要自己跟上。
test("斷線時廚房看得到提示，顧客的購物車還在，恢復後自動更新", async ({ page, browser }) => {
  const orderUrl = await test.step("Given 客人已經入座", async () => {
    const brand = await createBrand(page, "e2e-offline");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    return seatAtA1(page);
  });
  const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
  const lost = page.getByRole("alert").filter({ hasText: "連線中斷" });

  // setOffline 不會切斷已經連上的長連線，所以廚房改成擋下即時更新的請求。
  // 連上之後才中斷的情況在 src/lib/live.test.ts。
  const live = /\/pos\/live$/;

  await test.step("Given 顧客的購物車裡有一份餐點", async () => {
    await guest.goto(orderUrl);
    await addToCart(guest, "牛肉麵");
  });

  await test.step("When 兩邊都斷線，Then 廚房看到提示，原本的畫面還在", async () => {
    await page.route(live, (route) => route.abort());
    await page.goto("/pos/orders");
    await guest.context().setOffline(true);
    await expect(lost).toBeVisible();
    await expect(page.getByText("目前沒有要出的餐點")).toBeVisible();
  });

  await test.step("Then 顧客的頁面試過重新讀取，菜單與購物車都還在", async () => {
    await guest.waitForEvent("requestfailed", { timeout: 20_000 });
    await expect(guest.getByRole("region", { name: "購物車" })).toContainText("牛肉麵");
    await expect(guest.getByRole("button", { name: /牛肉麵.*180/ })).toBeVisible();
  });

  await test.step("When 顧客先恢復連線並送出，Then 廚房還不知道，提示仍然在", async () => {
    await guest.context().setOffline(false);
    await guest.getByRole("button", { name: /送出訂單/ }).click();
    await expect(guest.getByRole("status").filter({ hasText: "訂單已送出" })).toBeVisible();
    await expect(lost).toBeVisible();
    await expect(page.getByRole("button", { name: "牛肉麵 上菜" })).toBeHidden();
  });

  await test.step("When 廚房恢復連線，Then 提示消失，新訂單自己出現", async () => {
    await page.unroute(live);
    await expect(lost).toBeHidden();
    await expect(page.getByRole("button", { name: "牛肉麵 上菜" })).toBeVisible();
  });

  await test.step("Then 顧客的頁面也繼續自動更新，看得到剛售完的餐點", async () => {
    await page.goto("/pos/menu");
    const availability = page.getByLabel("「牛肉麵」的供應狀態");
    await hydrated(availability);
    await availability.selectOption("售完");
    await expect(guest.getByRole("button", { name: /牛肉麵.*售完/ })).toBeDisabled({ timeout: 30_000 });
  });
});

// 客人的手機用自己的行動網路，店裡斷網時訂單仍然送得出去，廚房卻看不到。
test("店裡斷網時請客人找店員，恢復後同一個購物車可以送出", async ({ page, browser }) => {
  const orderUrl = await test.step("Given 客人已經入座，購物車裡有一份餐點", async () => {
    const brand = await createBrand(page, "e2e-location-offline");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    return seatAtA1(page);
  });
  const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
  await guest.goto(orderUrl);
  await addToCart(guest, "牛肉麵");
  const send = guest.getByRole("button", { name: /送出訂單/ });

  await test.step("When 店裡斷網超過一分鐘後客人送單，Then 請他找店員，購物車還在", async () => {
    await page.context().setOffline(true);
    await page.waitForTimeout(62_000); // 伺服器等 60 秒沒有回報，才當作離線
    await send.click();
    await expect(guest.getByRole("alert").filter({ hasText: "請直接找店員點餐" })).toBeVisible();
    await expect(guest.getByRole("region", { name: "購物車" })).toContainText("牛肉麵");
  });

  await test.step("When 店裡恢復連線後客人再送一次，Then 訂單成立", async () => {
    const reported = page.waitForResponse((r) => r.url().endsWith("/pos/presence") && r.ok(), { timeout: 30_000 });
    await page.context().setOffline(false);
    await reported;
    await send.click();
    await expect(guest.getByRole("status").filter({ hasText: "訂單已送出" })).toBeVisible();
  });
});
