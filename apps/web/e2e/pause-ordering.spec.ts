import { expect, test } from "@playwright/test";

import { addItem, addTable, addToCart, clockIn, createBrand, hydrated, quickAdd, seatAtA1, setUpCounter } from "./support";

test("店員暫停顧客點餐，恢復後同一個購物車可以送出", async ({ page, browser }) => {
  const { orderUrl, visitUrl } = await test.step("Given 客人已經入座，購物車裡有一份餐點", async () => {
    const brand = await createBrand(page, "e2e-pause");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    return { orderUrl: await seatAtA1(page), visitUrl: page.url() };
  });
  const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
  await guest.goto(orderUrl);
  await addToCart(guest, "牛肉麵");
  const send = guest.getByRole("button", { name: /送出訂單/ });
  const notice = page.getByText(/顧客點餐暫停到 \d\d:\d\d/);

  await test.step("When 店員暫停 15 分鐘，Then 每一頁都看得到暫停到幾點", async () => {
    await page.goto("/pos/orders");
    const pause = page.getByRole("button", { name: "暫停顧客點餐" });
    await hydrated(pause);
    await pause.click();
    await page.getByRole("dialog").getByText("15 分鐘").click();
    await page.getByRole("button", { name: "開始暫停" }).click();
    await expect(notice).toBeVisible();
    await page.getByRole("link", { name: "廚房" }).click();
    await expect(page).toHaveURL(/kitchen/);
    await expect(notice).toBeVisible();
  });

  await test.step("Then 客人送單時知道要等到幾點，購物車還在", async () => {
    await send.click();
    await expect(guest.getByRole("alert").filter({ hasText: /\d\d:\d\d 之後才能送單/ })).toBeVisible();
    await expect(guest.getByText(/暫停點餐到 \d\d:\d\d/)).toBeVisible();
    await expect(guest.getByRole("region", { name: "購物車" })).toContainText("牛肉麵");
  });

  await test.step("Then 店員仍然可以代點", async () => {
    await page.goto(`${visitUrl}/order`);
    await quickAdd(page, "牛肉麵");
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await expect(page.getByText("合計 $180")).toBeVisible();
  });

  await test.step("When 店員提早恢復，Then 客人可以送出", async () => {
    await page.getByRole("button", { name: "現在恢復" }).click();
    await expect(notice).toBeHidden();
    await send.click();
    await expect(guest.getByRole("status").filter({ hasText: "訂單已送出" })).toBeVisible();
  });
});
