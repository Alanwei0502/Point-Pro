import { type Page } from "@playwright/test";

import { expect, test } from "./record";
import { addTable, clockIn, createBrand, hydrated, setUpCounter, staff } from "./support";

async function press(page: Page, digits: string) {
  const keypad = page.getByRole("group", { name: "數字鍵" });
  await hydrated(keypad.getByRole("button", { name: "1", exact: true }));
  for (const digit of digits) {
    await keypad.getByRole("button", { name: digit, exact: true }).click();
  }
}

test("換人只要點名字和 PIN，沒人用時自動鎖定", async ({ page }) => {
  const lock = () => page.getByRole("heading", { name: "誰要操作？" });

  await test.step("Given 還沒有人在這台裝置上操作過，Then 不會列出名字", async () => {
    const brand = await createBrand(page, "e2e-operator");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await page.goto("/pos");
    await expect(page.getByLabel("員工編號")).toBeVisible();
    await expect(page.getByRole("button", { name: "小陳" })).toHaveCount(0);
    await clockIn(page);
  });

  await test.step("When 換人並按錯 PIN，Then 顯示錯誤並清空", async () => {
    await page.getByRole("button", { name: "換人" }).click();
    await expect(lock()).toBeVisible();
    await page.getByRole("button", { name: "小陳" }).click();
    await press(page, [...staff.pin].reverse().join(""));
    await expect(page.getByRole("alert").filter({ hasText: "PIN" })).toBeVisible();
    await expect(page.getByLabel(/^PIN/)).toHaveValue("");
  });

  await test.step("When 按對 6 位，Then 直接進去", async () => {
    await press(page, staff.pin);
    await expect(page.getByRole("link", { name: "入座" })).toBeVisible();
  });

  await test.step("Given 廚房畫面，When 很久沒有人碰，Then 不鎖定", async () => {
    await page.clock.install();
    await page.goto("/pos/kitchen");
    await expect(page.getByText("目前沒有要做的餐點")).toBeVisible();
    await hydrated(page.getByRole("button", { name: /提示音/ }));
    await page.clock.runFor("01:00");
    await page.clock.fastForward("30:00");
    await page.clock.runFor("01:00");
    await expect(page.getByText("目前沒有要做的餐點")).toBeVisible();
    await expect(page).toHaveURL(/kitchen/);
  });

  await test.step("When 回到現場後 10 分鐘沒有人碰，Then 要重新輸入 PIN", async () => {
    await page.getByRole("link", { name: "現場" }).click();
    await expect(page.getByRole("link", { name: "入座" })).toBeVisible();
    await page.clock.fastForward("10:30");
    await expect(lock()).toBeVisible();
    await page.goto("/pos/floor");
    await expect(lock()).toBeVisible();
  });
});
