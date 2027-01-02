import { expect, test } from "./record";
import { addItem, addTable, clockIn, createBrand, dialog, hydrated, quickAdd, seatAtA1, setUpCounter } from "./support";

// 斷網時重新整理，平常會變成瀏覽器的錯誤頁，一桌點了什麼都看不到。
test("指定離線收銀機之後，斷網時仍然看得到每一桌要付多少", async ({ page }) => {
  const brand = await test.step("Given 店長把櫃台的平板設為離線收銀機", async () => {
    const brand = await createBrand(page, "e2e-offline-register");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await expect(page.getByText("還沒有指定離線收銀機")).toBeVisible();
    await dialog(page, "設為離線收銀機：櫃台", {});
    await expect(page.getByText("離線收銀機", { exact: true })).toBeVisible();
    return brand;
  });

  await test.step("Given A1 的客人點了一碗牛肉麵", async () => {
    await clockIn(page);
    await seatAtA1(page);
    await page.getByRole("link", { name: "點餐", exact: true }).click();
    await quickAdd(page, "牛肉麵");
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await expect(page.getByText("合計 $180")).toBeVisible();
  });

  await test.step("When 連得上時打開離線收銀，Then 說明不需要，並寫出已經準備好", async () => {
    await expect
      .poll(async () => {
        await page.goto("/pos/offline");
        await expect(page.getByRole("heading", { name: "現在連得上，不需要離線收銀" })).toBeVisible();
        return page.getByText("這台已經準備好了").isVisible();
      }, { timeout: 30_000 })
      .toBe(true);
    await page.getByRole("link", { name: "回到平常的畫面" }).click();
    await expect(page.getByRole("link", { name: "入座", exact: true })).toBeVisible();
  });

  await test.step("When 斷網後重新整理，Then 變成離線收銀，不是瀏覽器的錯誤頁", async () => {
    await page.context().setOffline(true);
    await page.reload();
    await expect(page.getByRole("heading", { name: "離線收銀" })).toBeVisible();
    await expect(page.getByText("店裡連不上網路")).toBeVisible();
  });

  await test.step("Then 看得到 A1 點了什麼、要付多少", async () => {
    const a1 = page.getByRole("button", { name: /A1.*180/ });
    await hydrated(a1);
    await a1.click();
    await expect(page.getByRole("dialog")).toContainText("牛肉麵 × 1");
    await expect(page.getByRole("dialog")).toContainText("合計 $180");
    await page.keyboard.press("Escape");
  });

  await test.step("Given 資料還沒存好就斷網，Then 請店員改用紙本", async () => {
    await page.evaluate(() => new Promise((done) => (indexedDB.deleteDatabase("takotable-offline").onsuccess = done)));
    await page.reload();
    await expect(page.getByRole("heading", { name: "連不上，這台也沒有準備好的資料" })).toBeVisible();
  });

  await test.step("When 恢復連線，Then 提醒可以回到平常的畫面", async () => {
    await page.context().setOffline(false);
    await expect(page.getByText("已經恢復連線")).toBeVisible({ timeout: 20_000 });
    await page.getByRole("link", { name: "回到平常的畫面" }).click();
    await expect(page.getByRole("link", { name: "入座", exact: true })).toBeVisible();
  });

  await test.step("When 店長取消，Then 這台存的資料都刪掉，斷網時也不會再出現", async () => {
    await page.goto(`/${brand}/main/team`);
    await dialog(page, "不再當離線收銀機：櫃台", {});
    await page.goto("/pos");
    await expect(page.getByRole("link", { name: "入座", exact: true })).toBeVisible();
    await expect.poll(() => page.evaluate(() => caches.keys())).toEqual([]);
    await page.goto("/pos/offline");
    await expect(page.getByText("這台不是離線收銀機")).toBeVisible();
  });
});
