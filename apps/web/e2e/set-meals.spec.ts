import { type Locator, type Page } from "@playwright/test";

import { expect, test } from "./record";
import { addItem, addTable, clockIn, createBrand, dialog, fill, hydrated, seatAtA1, setUpCounter } from "./support";

// 在同一個分類再加一道餐點。
async function addAnother(page: Page, name: string, price: string) {
  await page.getByRole("link", { name: "新增餐點" }).click();
  await fill(page.locator("main"), { name, price });
  await page.getByRole("button", { name: "儲存" }).click();
  await expect(page.getByRole("link", { name })).toBeVisible();
}

// 填寫套餐的一個分組：名稱、可以選的餐點與加價。
async function fillGroup(group: Locator, name: string, choices: [string, string][]) {
  await group.getByLabel("分組名稱").fill(name);
  for (const [i, [item, price]] of choices.entries()) {
    if (i > 0) {
      await group.getByRole("button", { name: "新增可以選的餐點" }).click();
    }
    await group.getByLabel("可以選的餐點").nth(i).selectOption(item);
    await group.getByLabel("加價").nth(i).fill(price);
  }
}

async function setAvailability(page: Page, name: string, value: string) {
  const select = page.getByLabel(`「${name}」的供應狀態`);
  await hydrated(select);
  await select.selectOption(value);
}

test("店長設定套餐，客人選好內容，廚房一道一道做，整份一起取消", async ({ page, browser }) => {
  const brand = await test.step("Given 菜單上有牛肉麵、紅茶與咖啡", async () => {
    const brand = await createBrand(page, "e2e-set");
    await addItem(page, brand, "牛肉麵", "180");
    await addAnother(page, "紅茶", "30");
    await addAnother(page, "咖啡", "60");
    return brand;
  });

  await test.step("When 店長把它們組成商業午餐，主餐固定、飲料二選一", async () => {
    await page.getByRole("link", { name: "新增餐點" }).click();
    await fill(page.locator("main"), { name: "商業午餐", price: "250" });
    await page.getByText("套餐", { exact: true }).click();
    const groups = page.getByRole("group", { name: "套餐內容" }).locator("[role=group]");
    await fillGroup(groups.nth(0), "主餐", [["牛肉麵", "0"]]);
    await page.getByRole("button", { name: "新增分組" }).click();
    await fillGroup(groups.nth(1), "飲料", [
      ["紅茶", "0"],
      ["咖啡", "20"],
    ]);
  });

  await test.step("Then 菜單上標示是套餐", async () => {
    await page.getByRole("button", { name: "儲存" }).click();
    await expect(page.getByRole("listitem").filter({ hasText: "商業午餐" })).toContainText("套餐");
  });

  await test.step("When 刪除還在套餐裡的牛肉麵，Then 說明是哪個套餐", async () => {
    const row = page.getByRole("listitem").filter({ has: page.getByRole("link", { name: "牛肉麵" }) });
    await row.getByRole("button", { name: /刪除/ }).click();
    await page.getByRole("dialog").getByRole("button", { name: "刪除" }).click();
    await expect(page.getByText("「商業午餐」還可以選到這道餐點")).toBeVisible();
    await page.keyboard.press("Escape");
  });

  const guest = await test.step("Given 客人坐在 A1，打開點餐頁", async () => {
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    const url = await seatAtA1(page);
    const guest = await (await browser.newContext({ locale: "zh-TW", viewport: { width: 390, height: 844 } })).newPage();
    await guest.goto(url);
    await expect(guest.getByRole("heading", { name: "桌位 A1" })).toBeVisible();
    return guest;
  });
  const box = guest.getByRole("dialog");
  const add = box.getByRole("button", { name: /^加入/ });

  await test.step("When 客人點商業午餐，Then 還沒選飲料不能加入", async () => {
    const button = guest.getByRole("button", { name: /商業午餐/ });
    await hydrated(button);
    await button.click();
    await expect(box.getByRole("radio", { name: "牛肉麵" })).toBeChecked(); // 只有一個選擇，直接選好
    await expect(add).toBeDisabled();
  });

  await test.step("When 選咖啡，Then 價格是套餐價加上加價", async () => {
    await box.getByText("咖啡").click();
    await expect(add).toHaveText(/\$270/);
  });

  await test.step("When 送出，Then 看得到套餐的內容", async () => {
    await add.click();
    await guest.getByRole("button", { name: /送出訂單.*\$270/ }).click();
    // 訂單出現的那一刻，購物車裡相同的文字可能還沒清掉。
    await expect(guest.getByRole("paragraph").filter({ hasText: "牛肉麵、咖啡" })).toBeVisible();
    await expect(guest.getByRole("region", { name: "購物車" }).getByText("牛肉麵、咖啡")).toHaveCount(0);
    await expect(guest.getByText("合計 $270")).toBeVisible();
  });

  await test.step("Then 廚房看到的是裡面的每一道", async () => {
    await page.goto("/pos/kitchen");
    const ticket = page.getByRole("article", { name: /A1/ });
    await expect(ticket.getByText("商業午餐")).toHaveCount(1); // 裡面有兩道，套餐名稱只寫一次
    await expect(ticket.getByRole("button", { name: "咖啡 上菜" })).toHaveAccessibleDescription(/商業午餐/);
    const noodles = ticket.getByRole("button", { name: "牛肉麵 上菜" });
    await hydrated(noodles);
    await noodles.click();
    await expect(noodles).toHaveCount(0);
  });

  await test.step("When 已經上了牛肉麵，Then 整份套餐不能取消", async () => {
    await page.goto("/pos/floor");
    await page.getByRole("link", { name: /A1/ }).first().click();
    await expect(page.getByText("已上 1/1")).toBeVisible();
    await expect(page.getByRole("button", { name: /取消餐點/ })).toHaveCount(0);
  });

  await test.step("When 退回牛肉麵，Then 可以整份取消，兩道一起消失", async () => {
    const undo = page.getByRole("button", { name: /退回/ });
    await hydrated(undo);
    await undo.click();
    await dialog(page, "取消餐點：商業午餐", {});
    await expect(page.getByText("取消 1", { exact: true })).toBeVisible();
    await expect(page.getByRole("button", { name: /上菜/ })).toHaveCount(0);
  });

  await test.step("When 紅茶售完，Then 套餐裡不能選紅茶，還可以選咖啡", async () => {
    await page.goto("/pos/menu");
    await setAvailability(page, "紅茶", "售完");
    const button = guest.getByRole("button", { name: /商業午餐/ });
    await expect(guest.getByRole("button", { name: /紅茶.*售完/ })).toBeDisabled({ timeout: 30_000 });
    await button.click();
    await expect(box.getByRole("radio", { name: /紅茶/ })).toBeDisabled();
    await expect(box.getByRole("radio", { name: /咖啡/ })).toBeEnabled();
  });

  await test.step("When 咖啡也售完，Then 整份套餐不能點", async () => {
    await guest.keyboard.press("Escape");
    await setAvailability(page, "咖啡", "售完");
    await expect(guest.getByRole("button", { name: /商業午餐.*售完/ })).toBeDisabled({ timeout: 30_000 });
  });

  await test.step("When 恢復供應、重新點餐並結帳，Then 熱銷餐點只有套餐一列", async () => {
    await setAvailability(page, "咖啡", "供應中");
    const button = guest.getByRole("button", { name: /商業午餐/ });
    await expect(button).toBeEnabled({ timeout: 30_000 });
    await button.click();
    await box.getByText("咖啡").click();
    await add.click();
    await guest.getByRole("button", { name: /送出訂單.*\$270/ }).click();
    await expect(guest.getByText("合計 $270")).toBeVisible();
    await page.goto("/pos/floor");
    await page.getByRole("link", { name: /A1/ }).first().click();
    const checkout = page.getByRole("button", { name: "結帳", exact: true });
    await hydrated(checkout);
    await checkout.click();
    await page.getByRole("button", { name: "確認收到 $270" }).click();
    await expect(page.getByRole("button", { name: "離席" })).toBeVisible();
    await page.goto(`/${brand}/main`);
    const sales = page.getByRole("region", { name: "營業額", exact: true });
    await expect(sales.getByRole("listitem").filter({ hasText: "商業午餐" })).toContainText("1 份");
    await expect(sales.getByRole("listitem").filter({ hasText: "牛肉麵" })).toHaveCount(0);
  });
});
