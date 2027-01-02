import { expect, test } from "./record";
import { createBrand, dialog, hydrated } from "./support";

test("店長開放線上外帶，要先設定 LINE Pay", async ({ page }) => {
  const brand = await test.step("Given 還沒設定 LINE Pay 的門市，打開門市設定", async () => {
    const brand = await createBrand(page, "e2e-takeout");
    await page.goto(`/${brand}/main/settings`);
    await page.getByRole("heading", { name: "線上外帶" }).scrollIntoViewIfNeeded();
    await expect(page.getByText("這家門市還沒有設定 LINE Pay")).toBeVisible();
    return brand;
  });
  const allow = page.getByRole("checkbox", { name: "開放顧客線上點外帶" });
  const save = page.getByRole("button", { name: "儲存線上外帶" });

  await test.step("When 直接開放，Then 說明要先設定 LINE Pay", async () => {
    await hydrated(allow);
    await allow.click();
    await save.click();
    await expect(page.getByText("要先設定 LINE Pay 才能開放線上外帶。")).toBeVisible();
  });

  await test.step("When 設定 LINE Pay 之後再開放，Then 存下最快幾分鐘與每個時間幾張", async () => {
    await dialog(page, "設定 LINE Pay", { channelId: "1234567890", channelSecret: "local-line-pay-secret" });
    await expect(page.getByText("這家門市還沒有設定 LINE Pay")).toBeHidden();
    await page.reload();
    await hydrated(allow);
    await allow.click();
    await page.getByLabel("最快幾分鐘可以取餐").fill("45");
    await page.getByLabel("每個取餐時間最多幾張單").fill("3");
    await save.click();
    await expect(page.getByText("已儲存")).toBeVisible();
    await page.reload();
    await expect(allow).toBeChecked();
    await expect(page.getByLabel("最快幾分鐘可以取餐")).toHaveValue("45");
    await expect(page.getByLabel("每個取餐時間最多幾張單")).toHaveValue("3");
    await page.getByRole("heading", { name: "線上外帶" }).scrollIntoViewIfNeeded();
  });

  await test.step("Then 操作紀錄寫著開放了什麼", async () => {
    await page.goto(`/${brand}/activity`);
    await expect(page.getByText(/開放.*的線上外帶，最快 45 分鐘取餐，每個時間 3 張/)).toBeVisible();
  });
});
