import { type Page } from "@playwright/test";

import { expect, test } from "./record";
import { addItem, createBrand, dialog, fill, hydrated, openEveryDay } from "./support";

// 公開菜單由網站快取。快取的對錯只有整個網站一起跑才看得出來。
test("公開菜單平常用快取，修改之後下一次打開就是新的內容", async ({ page, browser, baseURL }) => {
  const brand = `e2e-menu-${Date.now().toString(36)}`;
  const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
  const open = async () => {
    const url = new URL("/main/menu", baseURL);
    url.hostname = url.hostname.replace(/^app\./, `${brand}.`);
    return (await guest.goto(url.href))!;
  };
  // 第一次打開之後，網站在背景準備好整頁，才會開始使用快取。
  const cached = async () =>
    expect.poll(async () => (await open()).headers()["x-nextjs-cache"], { message: "等快取準備好" }).toBe("HIT");

  await test.step("Given 有人先打開了還不存在的品牌，When 建立這個品牌，Then 看得到菜單", async () => {
    await open();
    await expect(guest.getByRole("heading", { name: "找不到這個頁面" })).toBeVisible();
    await createBrand(page, "e2e-menu", brand);
    await open();
    await expect(guest.getByRole("heading", { name: "本店" })).toBeVisible();
  });

  await test.step("Given 公開菜單已經快取，When 新增餐點，Then 看得到", async () => {
    await cached();
    await addItem(page, brand, "牛肉麵", "180");
    await open();
    await expect(guest.getByText("$180")).toBeVisible();
  });

  await test.step("When 修改和菜單無關的設定，Then 快取還在", async () => {
    await cached();
    await openEveryDay(page, brand);
    expect((await open()).headers()["x-nextjs-cache"]).toBe("HIT");
  });

  await test.step("When 改價，Then 看到新的價格", async () => {
    await page.goto(`/${brand}/menu`);
    await page.getByRole("link", { name: "牛肉麵" }).click();
    await page.waitForURL(/\/menu\/[0-9a-f-]{36}$/);
    await fill(page.locator("main:visible"), { price: "200" });
    await page.getByRole("button", { name: "儲存" }).click();
    await page.waitForURL(`**/${brand}/menu`);
    await open();
    await expect(guest.getByText("$200")).toBeVisible();
  });

  await test.step("When 標示售完，Then 看到售完", async () => {
    await cached();
    await soldOut(page, brand);
    await open();
    await expect(guest.getByText("售完")).toBeVisible();
  });

  await test.step("When 門市改名，Then 看到新的名稱", async () => {
    await cached();
    await page.goto(`/${brand}`);
    await dialog(page, "改名：本店", { name: "總店" });
    await open();
    await expect(guest.getByRole("heading", { name: "總店" })).toBeVisible();
  });
});

async function soldOut(page: Page, brand: string) {
  await page.goto(`/${brand}/main/menu`);
  const select = page.getByRole("combobox", { name: /牛肉麵/ });
  await hydrated(select);
  await select.selectOption({ label: "售完" });
  await expect(select).toHaveAttribute("aria-busy", "false");
}
