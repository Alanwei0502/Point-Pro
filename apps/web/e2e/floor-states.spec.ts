import { expect, test } from "@playwright/test";

import { addItem, addTable, clockIn, createBrand, hydrated, quickAdd, setUpCounter } from "./support";

// iPad 橫拿時瀏覽器可以用的大小。
test.use({ viewport: { width: 1180, height: 820 } });

test("座位圖看得出每一桌需要什麼，下一步的按鈕最顯眼", async ({ page }) => {
  const map = page.getByRole("group", { name: "座位圖" });
  const floor = () => page.getByRole("link", { name: "現場" }).click();

  await test.step("Given 門市有一張空桌", async () => {
    const brand = await createBrand(page, "e2e-floor");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
  });

  await test.step("When 帶 4 位客人入座，Then 不用捲動就看得到座位圖和按鈕", async () => {
    await page.goto("/pos/seat");
    const more = page.getByRole("button", { name: "增加人數" });
    await hydrated(more);
    await more.click();
    await more.click();
    await expect(page.getByLabel("人數", { exact: true })).toHaveValue("4");
    await page.getByRole("group", { name: /桌位/ }).getByText("A1").click();
    await expect(page.getByRole("group", { name: /桌位/ })).toBeInViewport({ ratio: 1 });
    const submit = page.locator("main").getByRole("button", { name: "入座" });
    await expect(submit).toBeInViewport({ ratio: 1 });
    await submit.click();
    await expect(page.getByRole("heading", { name: "A1" })).toBeVisible();
  });

  await test.step("Then 在手機上，座位圖自己左右捲動，不會把整頁撐寬", async () => {
    const size = page.viewportSize()!;
    await page.setViewportSize({ width: 390, height: 844 });
    const visit = page.url();
    for (const path of ["/pos/seat", "/pos/floor"]) {
      await page.goto(path);
      await expect(page.getByRole("group", { name: /桌位|座位圖/ })).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    }
    await page.setViewportSize(size);
    await page.goto(visit);
  });

  await test.step("Then 主要按鈕是點餐，座位圖上寫著未點餐", async () => {
    await expect(page.getByRole("link", { name: "點餐", exact: true })).toHaveClass(/bg-primary/);
    await expect(page.getByRole("button", { name: "離席", exact: true })).not.toHaveClass(/bg-primary/);
    await floor();
    await expect(map.getByRole("link", { name: /A1.*未點餐.*4 位 · 0 分/ })).toBeVisible();
    await expect(map).toBeInViewport({ ratio: 1 });
  });

  await test.step("When 點了 1 份，Then 等餐；上完，Then 已上齊、主要按鈕是結帳", async () => {
    await map.getByRole("link", { name: /A1/ }).click();
    await page.getByRole("link", { name: "點餐", exact: true }).click();
    await quickAdd(page, "牛肉麵");
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await expect(page.getByRole("button", { name: "結帳", exact: true })).toHaveClass(/bg-primary/);
    await floor();
    await expect(map.getByRole("link", { name: /A1.*1 份未上/ })).toBeVisible();
    await map.getByRole("link", { name: /A1/ }).click();
    await page.getByRole("button", { name: "牛肉麵 上菜" }).click();
    await expect(page.getByRole("button", { name: "牛肉麵 上菜" })).toBeHidden();
    await floor();
    await expect(map.getByRole("link", { name: /A1.*已上齊/ })).toBeVisible();
  });

  await test.step("When 付清，Then 已結帳、主要按鈕是離席", async () => {
    await map.getByRole("link", { name: /A1/ }).click();
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByRole("button", { name: /確認收到/ }).click();
    await expect(page.getByRole("button", { name: "離席", exact: true })).toHaveClass(/bg-primary/);
    await floor();
    await expect(map.getByRole("link", { name: /A1.*已結帳/ })).toBeVisible();
  });
});
