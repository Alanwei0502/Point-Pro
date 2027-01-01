import { type Page } from "@playwright/test";

import { expect, test } from "./record";
import {
  addItem,
  addTable,
  addToCart,
  clockIn,
  createBrand,
  dialog,
  fill,
  quickAdd,
  seatAtA1,
  setUpCounter,
} from "./support";

// 應付金額不只是餐點的總和：服務費要讓店員、顧客與帳單看到同一個數字。
test("內用加收服務費，顧客、店員與帳單的金額一致", async ({ page, browser }) => {
  const { brand, orderUrl } = await test.step("Given 門市收一成服務費，客人已經入座", async () => {
    const brand = await createBrand(page, "e2e-charge");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await page.goto(`/${brand}/main/settings`);
    await fill(page.locator("main"), { percent: "10" });
    await page.getByRole("button", { name: "儲存服務費" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
    await setUpCounter(page, brand);
    await clockIn(page);
    return { brand, orderUrl: await seatAtA1(page) };
  });

  await test.step("Then 顧客點餐前就知道要加收多少，點完看得到明細", async () => {
    const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
    await guest.goto(orderUrl);
    await expect(guest.getByText("內用另外加收 10% 服務費。")).toBeVisible();
    await addToCart(guest, "牛肉麵");
    await guest.getByRole("button", { name: /送出訂單/ }).click();
    await expect(guest.getByText("合計 $198")).toBeVisible();
    await expect(guest.getByRole("definition").filter({ hasText: "$18" }).last()).toBeVisible();
  });

  await test.step("When 店員結帳，Then 收的是包含服務費的金額", async () => {
    await expect(page.getByText("合計 $198")).toBeVisible({ timeout: 30_000 });
    await expect(page.getByText("服務費 10%")).toBeVisible();
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByRole("button", { name: "確認收到 $198" }).click();
    await expect(page.getByRole("paragraph").filter({ hasText: "合計 $198 已結帳" })).toBeVisible();
    await page.goto("/pos/bills");
    await expect(page.getByText(/含服務費 \$18/)).toBeVisible();
    await page.goto(`/${brand}/main`);
    await expect(page.getByText("含服務費 $18")).toBeVisible();
  });
});

test("店員套用店長設定的折扣，折到 0 元也留下帳單", async ({ page, browser }) => {
  const { brand, orderUrl } = await test.step("Given 店長設定了九折與招待，客人已經入座", async () => {
    const brand = await createBrand(page, "e2e-discount");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await page.goto(`/${brand}/main/settings`);
    await dialog(page, "新增折扣", { name: "九折", value: "10" });
    await expect(page.getByRole("listitem").filter({ hasText: "九折" })).toContainText("-10%");
    await page.getByRole("button", { name: "新增折扣" }).click();
    const box = page.getByRole("dialog");
    await box.getByLabel("怎麼折").selectOption("折多少元");
    await fill(box, { name: "招待", value: "1000" });
    await box.getByRole("button", { name: "新增折扣" }).click();
    await expect(page.getByRole("listitem").filter({ hasText: "招待" })).toContainText("-$1,000");
    await setUpCounter(page, brand);
    await clockIn(page);
    return { brand, orderUrl: await seatAtA1(page) };
  });

  const guest = await (await browser.newContext({ locale: "zh-TW", viewport: { width: 390, height: 844 } })).newPage();
  await test.step("When 店員選九折，Then 顧客的手機也是折扣後的金額", async () => {
    await guest.goto(orderUrl);
    await addToCart(guest, "牛肉麵");
    await guest.getByRole("button", { name: /送出訂單/ }).click();
    await expect(guest.getByText("合計 $180")).toBeVisible();
    await expect(page.getByText("合計 $180")).toBeVisible({ timeout: 30_000 });
    await chooseDiscount(page, "折扣：A1", "九折");
    await expect(page.getByText("合計 $162")).toBeVisible();
    await expect(guest.getByText("合計 $162")).toBeVisible({ timeout: 30_000 });
  });

  await test.step("When 結帳，Then 帳單寫出折扣", async () => {
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByRole("button", { name: "確認收到 $162" }).click();
    await expect(page.getByRole("paragraph").filter({ hasText: "合計 $162 已結帳" })).toBeVisible();
    await expect(page.getByRole("button", { name: /折扣/ })).toHaveCount(0);
  });

  await test.step("When 外帶折到 0 元，Then 不用收錢但仍然有帳單", async () => {
    await page.goto("/pos/takeout");
    await quickAdd(page, "牛肉麵");
    await fill(page.locator("main"), { customerName: "林小姐" });
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await page.waitForURL("**/pos/orders");
    const order = page.getByRole("article").filter({ hasText: "林小姐" });
    await chooseDiscount(page, /^折扣：.*林小姐/, "招待");
    await expect(order.getByText("合計 $0")).toBeVisible();
    await order.getByRole("button", { name: "結帳" }).click();
    await page.getByRole("button", { name: "完成結帳" }).click();
    await expect(order.getByText("已結帳")).toBeVisible();
    await page.goto("/pos/bills");
    await expect(page.getByText(/招待 -\$180/)).toBeVisible();
    await expect(page.getByText(/九折 -\$18/)).toBeVisible();
    await page.goto(`/${brand}/main`);
    await expect(page.getByText("已扣掉折扣 $198")).toBeVisible();
  });
});

async function chooseDiscount(page: Page, trigger: string | RegExp, name: string) {
  await page.getByRole("button", { name: trigger }).click();
  await page.getByRole("dialog").getByText(name, { exact: true }).click();
  await page.getByRole("button", { name: "套用" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
}
