import { type Browser, type Page } from "@playwright/test";

import { expect, test } from "./record";
import { addItem, addTable, clockIn, createBrand, dialog, hydrated, quickAdd, seatAtA1, setUpCounter } from "./support";

const phone = async (browser: Browser, url: string) => {
  const guest = await (await browser.newContext({ locale: "zh-TW", viewport: { width: 390, height: 844 } })).newPage();
  await guest.goto(url);
  return guest;
};

// 店員替 A1 點餐，送出後回到這組客人的頁面。
async function order(page: Page, items: string[], total: string) {
  const link = page.getByRole("link", { name: "點餐", exact: true });
  await hydrated(link);
  await link.click();
  await page.waitForURL("**/order");
  for (const name of items) {
    await quickAdd(page, name);
  }
  await page.getByRole("button", { name: /送出訂單/ }).click();
  await expect(page.getByText(`合計 ${total}`)).toBeVisible();
}

async function pay(page: Page, share: string, amount: string, method?: string) {
  const button = page.getByRole("button", { name: `結帳：A1（${share}）` });
  await hydrated(button);
  await button.click();
  const box = page.getByRole("dialog");
  if (method) {
    await box.getByText(method, { exact: true }).click();
  }
  await box.getByRole("button", { name: `確認收到 ${amount}` }).click();
  await expect(box).toBeHidden();
}

async function openSplit(page: Page) {
  const button = page.getByRole("button", { name: "拆帳：A1" });
  await hydrated(button);
  await button.click();
  return page.getByRole("dialog");
}

test("三個人均分，全部付清才能離席，作廢一份只要補收那一份", async ({ page, browser }) => {
  const shares = page.getByRole("region", { name: /^拆帳/ });
  const { brand, orderUrl } = await test.step("Given A1 點了 $250 的餐點", async () => {
    const brand = await createBrand(page, "e2e-split");
    await addItem(page, brand, "牛肉麵", "250");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await dialog(page, "設定員工編號與 PIN", { employeeNumber: "1", pin: "274913" });
    await clockIn(page);
    const orderUrl = await seatAtA1(page);
    await order(page, ["牛肉麵"], "$250");
    return { brand, orderUrl };
  });
  const guest = await phone(browser, orderUrl);

  await test.step("When 選擇分成 3 份，Then 送出前看得到每份多少錢", async () => {
    const box = await openSplit(page);
    await box.getByRole("button", { name: "增加份數" }).click();
    await expect(box.getByText("第 1 份 $84，其他每份 $83")).toBeVisible();
  });

  await test.step("When 拆好，Then 顧客不能用手機付整桌", async () => {
    await page.getByRole("dialog").getByRole("button", { name: "分成 3 份" }).click();
    await expect(shares.getByRole("listitem")).toHaveCount(3);
    await expect(page.getByRole("button", { name: "結帳", exact: true })).toHaveCount(0);
    await expect(guest.getByText("店員正在分開結帳")).toBeVisible({ timeout: 30_000 });
  });

  await test.step("When 第一位付現，Then 還不能離席，也不能再點餐", async () => {
    await pay(page, "1／3", "$84");
    await expect(shares.getByRole("heading")).toHaveText("拆帳（已付 1／3）");
    await expect(page.getByRole("button", { name: "離席" })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "點餐", exact: true })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "取消拆帳" })).toHaveCount(0);
    await expect(guest.getByText("已經開始結帳。需要再點餐時，請找店員。")).toBeVisible({ timeout: 30_000 });
  });

  await test.step("Then 餐點上完後，座位圖顯示付了一部分", async () => {
    await page.getByRole("button", { name: "牛肉麵 上菜" }).click();
    await expect(page.getByText("已上 1/1")).toBeVisible();
    await page.goto("/pos/floor");
    await expect(page.getByRole("link", { name: /A1.*付了一部分/ }).first()).toBeVisible();
  });

  await test.step("When 其他兩位刷卡，Then 顯示已結帳，可以離席", async () => {
    await page.getByRole("link", { name: /A1/ }).first().click();
    await pay(page, "2／3", "$83", "信用卡");
    await pay(page, "3／3", "$83", "信用卡");
    await expect(shares.getByRole("heading")).toHaveText("拆帳（已付 3／3）");
    await expect(page.getByRole("button", { name: "離席" })).toBeVisible();
  });

  await test.step("When 作廢其中一份，Then 只有那一份要重新付", async () => {
    await page.goto("/pos/bills");
    await expect(page.getByText("實收 $250")).toBeVisible();
    const row = page.getByRole("listitem").filter({ hasText: "A1（2／3）" });
    const button = row.getByRole("button", { name: /^作廢/ });
    await hydrated(button);
    await dialogVoid(page, button);
    await expect(page.getByText("實收 $167")).toBeVisible();
    await row.getByRole("link").click();
    await expect(shares.getByRole("heading")).toHaveText("拆帳（已付 2／3）");
  });

  await test.step("When 補收之後離席，Then 營業額不變，牛肉麵只算一份", async () => {
    await pay(page, "2／3", "$83");
    await dialog(page, "離席", {});
    await page.goto(`/${brand}/main`);
    const sales = page.getByRole("region", { name: "營業額", exact: true });
    await expect(sales.getByRole("definition").filter({ hasText: "$250" }).first()).toBeVisible();
    await expect(sales.getByRole("listitem").filter({ hasText: "牛肉麵" })).toContainText("1 份");
  });
});

async function dialogVoid(page: Page, button: ReturnType<Page["locator"]>) {
  await button.click();
  const box = page.getByRole("dialog");
  await box.locator('[name="employeeNumber"]').fill("1");
  await box.locator('[name="pin"]').fill("274913");
  await box.getByRole("button", { name: "作廢" }).click();
  await expect(box).toBeHidden();
}

test("依餐點拆帳，折扣一起分攤；還沒付款時加點就要重新拆", async ({ page }) => {
  await test.step("Given A1 點了兩份牛肉麵和一杯紅茶，打九折", async () => {
    const brand = await createBrand(page, "e2e-split-item");
    await addItem(page, brand, "牛肉麵", "180");
    await page.getByRole("link", { name: "新增餐點" }).click();
    await page.locator('main [name="name"]').fill("紅茶");
    await page.locator('main [name="price"]').fill("40");
    await page.getByRole("button", { name: "儲存" }).click();
    await expect(page.getByRole("link", { name: "紅茶" })).toBeVisible();
    await addTable(page, brand);
    await page.goto(`/${brand}/main/settings`);
    await dialog(page, "新增折扣", { name: "九折", value: "10" });
    await setUpCounter(page, brand);
    await clockIn(page);
    await seatAtA1(page);
    await order(page, ["牛肉麵", "牛肉麵", "紅茶"], "$400");
    await page.getByRole("button", { name: "折扣：A1" }).click();
    await page.getByRole("dialog").getByText("九折", { exact: true }).click();
    await page.getByRole("dialog").getByRole("button", { name: "套用" }).click();
    await expect(page.getByText("合計 $360")).toBeVisible();
  });

  const submit = page.getByRole("dialog").getByRole("button", { name: "分成 2 份" });
  await test.step("When 第 1 份只拿一份牛肉麵，Then 還沒分完不能送出", async () => {
    const box = await openSplit(page);
    await box.getByText("依餐點", { exact: true }).click();
    await box.getByRole("button", { name: "增加牛肉麵" }).click();
    await expect(box.getByText("還有 2 份餐點沒分。")).toBeVisible();
    await expect(submit).toBeDisabled();
  });

  await test.step("When 剩下的都給第 2 份，Then 可以送出", async () => {
    const box = page.getByRole("dialog");
    await box.getByText("第 2 份", { exact: true }).click();
    await box.getByRole("button", { name: "剩下的都給第 2 份" }).click();
    await expect(box.getByText("全部分完了。")).toBeVisible();
    await expect(submit).toBeEnabled();
  });

  const rows = page.getByRole("region", { name: /^拆帳/ }).getByRole("listitem");
  await test.step("Then 折扣依金額分攤，加起來等於整桌的 $360", async () => {
    await submit.click();
    await expect(rows.nth(0)).toContainText("牛肉麵 × 1");
    await expect(rows.nth(0)).toContainText("$162");
    await expect(rows.nth(1)).toContainText("紅茶 × 1");
    await expect(rows.nth(1)).toContainText("$198");
  });

  await test.step("When 還沒有人付款又加點，Then 拆帳取消，可以重新拆", async () => {
    await order(page, ["紅茶"], "$396");
    await expect(rows).toHaveCount(0);
    await expect(page.getByRole("button", { name: "拆帳：A1" })).toBeVisible();
  });
});
