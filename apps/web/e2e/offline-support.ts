import { expect, type Page } from "@playwright/test";

import { addItem, addTable, clockIn, createBrand, dialog, hydrated, quickAdd, setUpCounter } from "./support";

export const UPLOADS = "**/pos/offline/records";

// 櫃台的平板是離線收銀機，資料也已經存好。
export async function prepareRegister(page: Page, prefix: string) {
  const brand = await createBrand(page, prefix);
  await addItem(page, brand, "牛肉麵", "180");
  await addTable(page, brand);
  await addTable(page, brand, "A2");
  await setUpCounter(page, brand);
  await dialog(page, "設為離線收銀機：櫃台", {});
  await clockIn(page);
  return brand;
}

// 等這台把現在的內容存好，再切斷網路。
export async function goOffline(page: Page) {
  await expect
    .poll(async () => {
      await page.goto("/pos/offline");
      await expect(page.getByRole("heading", { name: "現在連得上，不需要離線收銀" })).toBeVisible();
      return page.getByText("這台已經準備好了").isVisible();
    }, { timeout: 30_000 })
    .toBe(true);
  await page.goto("/pos/floor");
  await page.context().setOffline(true);
  // 斷網的瞬間頁面可能正在重新讀取，Next.js 讀取失敗會自己改成整頁載入，打斷這裡的重新整理。
  // 兩者都會到離線收銀。
  await page.reload().catch(() => undefined);
  await page.waitForURL("**/pos/offline");
  await choose(page);
}

export async function choose(page: Page) {
  const me = page.getByRole("button", { name: "小陳" });
  await hydrated(me);
  await me.click();
}

export async function orderNoodles(page: Page, count: number) {
  for (let i = 0; i < count; i++) {
    await quickAdd(page, "牛肉麵");
  }
  await page.getByRole("button", { name: /送出訂單/ }).click();
  await expect(page.getByRole("heading", { name: "請告訴廚房" })).toBeVisible();
  await expect(page.getByText(`牛肉麵 × ${count}`)).toBeVisible();
}

export async function takeCash(page: Page, received: string) {
  await page.getByRole("button", { name: "收現金" }).click();
  await page.getByRole("dialog").getByLabel("收到的金額").fill(received);
  await page.getByRole("dialog").getByRole("button", { name: /確認收到/ }).click();
}
