import { execFileSync } from "node:child_process";

import { expect, test } from "./record";
import { addItem, addTable, createBrand, hydrated } from "./support";

test("管理者下載整個品牌的資料", async ({ page }) => {
  const brand = await test.step("Given 品牌有桌位與菜單", async () => {
    const brand = await createBrand(page, "e2e-export");
    await addTable(page, brand);
    await addItem(page, brand, "宮保雞丁", "180");
    return brand;
  });
  const button = page.getByRole("button", { name: "下載全部資料" });

  await test.step("When 打開匯出資料，Then 說明裡面有什麼、要妥善保管", async () => {
    await page.goto(`/${brand}`);
    await page.getByRole("link", { name: "匯出資料" }).click();
    await expect(page.getByRole("heading", { name: "匯出資料" })).toBeVisible();
    await expect(page.getByText("檔案裡有顧客的姓名與電話")).toBeVisible();
  });

  await test.step("When 下載，Then 拿到完整的 ZIP，裡面有剛才的餐點與桌位", async () => {
    await hydrated(button);
    const [download] = await Promise.all([page.waitForEvent("download"), button.click()]);
    expect(download.suggestedFilename()).toMatch(new RegExp(`^${brand}-\\d{4}-\\d\\d-\\d\\d\\.zip$`));
    const contents = execFileSync("unzip", ["-p", await download.path()], { encoding: "utf8" });
    expect(contents).toContain("宮保雞丁");
    expect(contents).toContain(",桌位,A1,");
    expect(contents).toContain("用完就刪除");
  });

  await test.step("Then 操作紀錄寫下這次下載", async () => {
    await page.goto(`/${brand}/activity`);
    await expect(page.getByText("下載整個品牌的資料")).toBeVisible();
  });

  await test.step("When 帶著錯誤回到這一頁，Then 說明原因，仍然可以再下載", async () => {
    await page.goto(`/${brand}/export?error=export_in_progress`);
    await expect(page.getByRole("main").getByRole("alert")).toContainText("正在下載另一份資料");
    await hydrated(button);
    await Promise.all([page.waitForEvent("download"), button.click()]);
    await expect(page.getByRole("main").getByRole("alert")).toBeHidden();
  });
});
