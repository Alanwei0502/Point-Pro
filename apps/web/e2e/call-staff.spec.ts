import { expect, test } from "@playwright/test";

import { addItem, addTable, clockIn, createBrand, hydrated, seatAtA1, setUpCounter } from "./support";

test("客人用手機呼叫店員，店員處理後兩邊都更新", async ({ page, browser }) => {
  const { brand, orderUrl } = await test.step("Given 客人已經入座，店員停在待出餐的畫面", async () => {
    const brand = await createBrand(page, "e2e-call");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    const orderUrl = await seatAtA1(page);
    await page.goto("/pos/orders");
    return { brand, orderUrl };
  });
  const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
  const ask = guest.getByRole("button", { name: "要結帳" });
  const waiting = page.getByRole("list", { name: "正在等店員的客人" });

  await test.step("When 客人按要結帳，Then 店員不用重新整理就看得到是哪一桌", async () => {
    await guest.goto(orderUrl);
    await hydrated(ask);
    await ask.click();
    await expect(guest.getByText("已經通知店員：要結帳")).toBeVisible();
    await expect(ask).toBeDisabled();
    const floor = page.getByRole("link", { name: /現場.*1 筆客人呼叫還沒處理/ });
    await expect(floor).toBeVisible();
    await floor.click();
    await expect(waiting.getByRole("listitem")).toHaveText(/A1.*要結帳.*等了 0 分鐘/);
  });

  await test.step("When 店員按已處理，Then 提示消失，客人可以再按一次", async () => {
    const done = page.getByRole("button", { name: "A1 要結帳 已處理" });
    await hydrated(done);
    await done.click();
    await expect(waiting).toBeHidden();
    await expect(page.getByText(/筆客人呼叫還沒處理/)).toBeHidden();
    await expect(ask).toBeEnabled({ timeout: 30_000 });
  });

  await test.step("When 店長關閉這個功能，Then 客人看不到按鈕", async () => {
    await page.goto(`/${brand}/main/settings`);
    const allow = page.getByRole("checkbox", { name: "讓客人用手機呼叫店員" });
    await hydrated(allow);
    await allow.click();
    await page.getByRole("button", { name: "儲存呼叫店員" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
    await guest.reload();
    await expect(guest.getByRole("heading", { name: "桌位 A1" })).toBeVisible();
    await expect(ask).toBeHidden();
    await page.goto(`/${brand}/activity`);
    await expect(page.getByText(/關閉.*的客人用手機呼叫店員/)).toBeVisible();
  });
});
