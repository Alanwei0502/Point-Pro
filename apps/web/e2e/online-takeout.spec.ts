import type { Page } from "@playwright/test";

import { expect, test } from "./record";
import { addItem, addToCart, clockIn, createBrand, dialog, fill, hydrated, openEveryDay, setUpCounter } from "./support";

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

test("顧客線上點外帶，付款成功訂單才成立，做好後來取餐", async ({ page, browser }) => {
  // 取餐時間只有當天的，快到午夜時沒有時間可以選。
  const clock = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Taipei", timeStyle: "short" }).format(new Date());
  test.skip(clock >= "23:20", "快到午夜，今天已經沒有取餐時間");

  const brand = await test.step("Given 門市開放線上外帶，每個取餐時間只接一張，店員停在待出餐", async () => {
    const brand = await openTakeout(page, "e2e-online", 1);
    await expect(page.getByText("目前沒有要出的餐點。")).toBeVisible();
    return brand;
  });

  const phone = { locale: "zh-TW", viewport: { width: 390, height: 844 } };
  const [guest, other] = await Promise.all([0, 1].map(async () => (await browser.newContext(phone)).newPage()));
  const shop = new URL("/", page.url());
  shop.hostname = shop.hostname.replace(/^app\./, `${brand}.`);
  const pickup = (customer: Page) => customer.getByLabel("取餐時間");

  const time = await test.step("When 顧客從門市清單點外帶，選好餐點與取餐時間", async () => {
    await guest.goto(shop.href);
    await guest.getByRole("link", { name: "點外帶" }).click();
    await expect(guest.getByRole("heading", { name: "線上外帶" })).toBeVisible();
    const item = guest.getByRole("button", { name: /牛肉麵/ });
    await hydrated(item);
    await addToCart(guest, "牛肉麵");
    await guest.getByRole("button", { name: /下一步/ }).click();
    const option = pickup(guest).locator("option:not([disabled])").last();
    const time = (await option.textContent()) ?? "";
    await pickup(guest).selectOption({ label: time });
    await fill(guest.locator("main"), { name: "陳小姐", phone: "0912-345-678" });
    return time;
  });

  await test.step("When 在 LINE Pay 按取消，Then 沒有扣款，訂單還沒成立", async () => {
    await guest.getByRole("button", { name: /前往 LINE Pay 付款.*180/ }).click();
    await guest.getByRole("button", { name: "取消" }).click();
    await expect(guest.getByRole("heading", { name: "還沒付款" })).toBeVisible();
    await expect(guest.getByText("付款沒有完成，也沒有扣款。")).toBeVisible();
  });

  await test.step("Then 店員看不到這張單", async () => {
    await page.reload();
    await expect(page.getByText("目前沒有要出的餐點。")).toBeVisible();
  });

  await test.step("Then 保留期間，別的顧客不能選同一個時間", async () => {
    await other.goto(new URL("/main/takeout", shop).href);
    await hydrated(other.getByRole("button", { name: /牛肉麵/ }));
    await addToCart(other, "牛肉麵");
    await other.getByRole("button", { name: /下一步/ }).click();
    await expect(pickup(other).locator("option").filter({ hasText: `${time}（額滿）` })).toBeDisabled();
  });

  await test.step("When 再付一次並完成付款，Then 顧客拿到取餐號碼", async () => {
    await guest.getByRole("button", { name: "用 LINE Pay 付款" }).click();
    await guest.getByRole("button", { name: "付款" }).click();
    await expect(guest.getByRole("heading", { name: "店家收到訂單了" })).toBeVisible();
    await expect(guest.getByText("#1", { exact: true })).toBeVisible();
    await expect(guest.getByText(new RegExp(time))).toBeVisible();
  });

  await test.step("Then 店員不用重新整理就看得到稱呼、取餐時間與電話，已經結帳", async () => {
    await expect(page.getByText("外帶 陳小姐")).toBeVisible();
    await expect(page.getByText(`${time} 取餐 · 0912-345-678`)).toBeVisible();
    await expect(page.getByText("已結帳", { exact: true }).filter({ visible: true })).toBeVisible();
  });

  const kitchen = await page.context().newPage();
  await test.step("Then 廚房先看不到，到了該開始做的時間才出現，並寫明幾點取餐", async () => {
    await kitchen.clock.install();
    await kitchen.goto("/pos/kitchen");
    await expect(kitchen.getByText("目前沒有要做的餐點。")).toBeVisible();
    await hydrated(kitchen.getByRole("button", { name: /提示音/ }));
    // 準備時間是 5 分鐘，快轉到該開始做之後 2 分鐘。
    const today = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Taipei" }).format(new Date());
    const untilStarted = Date.parse(`${today}T${time}:00+08:00`) - 3 * 60_000 - Date.now();
    const ticket = kitchen.getByRole("article", { name: "#1 外帶 陳小姐" });
    // 畫面的計時器可能在快轉之後才啟動，那次快轉就不算，要再快轉一次。
    await expect(async () => {
      await kitchen.clock.fastForward(untilStarted);
      await expect(ticket.getByText(`${time} 取餐`)).toBeVisible({ timeout: 2_000 });
    }).toPass({ timeout: 30_000 });
    await expect(ticket.getByRole("button", { name: "牛肉麵 上菜" })).toBeVisible();
  });

  await test.step("When 店員上菜，Then 顧客的頁面自動變成可以取餐，訂單還留在待出餐", async () => {
    await kitchen.close();
    await page.getByRole("button", { name: "牛肉麵 上菜" }).click();
    await expect(page.getByRole("button", { name: "外帶 陳小姐已取餐" })).toBeVisible();
    await expect(guest.getByRole("heading", { name: "可以取餐了" })).toBeVisible({ timeout: 30_000 });
  });

  await test.step("When 店員按已取餐，Then 離開清單，顧客看到已經取餐", async () => {
    await page.getByRole("button", { name: "外帶 陳小姐已取餐" }).click();
    await expect(page.getByText("目前沒有要出的餐點。")).toBeVisible();
    await expect(guest.getByRole("heading", { name: "已經取餐" })).toBeVisible({ timeout: 30_000 });
  });

  await test.step("When 顧客回到點餐頁，Then 購物車已經清空", async () => {
    await guest.goto(new URL("/main/takeout", shop).href);
    await expect(guest.getByRole("button", { name: /牛肉麵/ })).toBeVisible();
    await expect(guest.getByRole("button", { name: /下一步/ })).toBeHidden();
  });
});

test("店家取消線上外帶，顧客看到原因並全額退款", async ({ page, browser }) => {
  const clock = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Taipei", timeStyle: "short" }).format(new Date());
  test.skip(clock >= "23:20", "快到午夜，今天已經沒有取餐時間");

  const brand = await test.step("Given 門市開放線上外帶，店員停在待出餐", async () => {
    const brand = await openTakeout(page, "e2e-refund");
    await expect(page.getByText("目前沒有要出的餐點。")).toBeVisible();
    return brand;
  });

  const guest = await (await browser.newContext({ locale: "zh-TW", viewport: { width: 390, height: 844 } })).newPage();
  await test.step("Given 顧客已經付款，訂單成立", async () => {
    const order = new URL("/main/takeout", page.url());
    order.hostname = order.hostname.replace(/^app\./, `${brand}.`);
    await guest.goto(order.href);
    await hydrated(guest.getByRole("button", { name: /牛肉麵/ }));
    await addToCart(guest, "牛肉麵");
    await guest.getByRole("button", { name: /下一步/ }).click();
    await guest.getByLabel("取餐時間").selectOption({ index: 1 });
    await fill(guest.locator("main"), { name: "陳小姐", phone: "0912-345-678" });
    await guest.getByRole("button", { name: /前往 LINE Pay 付款/ }).click();
    await guest.getByRole("button", { name: "付款" }).click();
    await expect(guest.getByText("#1", { exact: true })).toBeVisible();
  });

  await test.step("When 店員按取消並退款，寫下原因", async () => {
    await page.getByRole("button", { name: /取消並退款/ }).click();
    const box = page.getByRole("dialog");
    await expect(box.getByRole("heading", { name: "取消外帶 陳小姐，退款 $180" })).toBeVisible();
    await fill(box, { reason: "牛肉剛好用完了，很抱歉" });
  });

  await test.step("Then 訂單離開待出餐", async () => {
    await page.getByRole("dialog").getByRole("button", { name: "取消訂單並全額退款" }).click();
    await expect(page.getByText("目前沒有要出的餐點。")).toBeVisible();
  });

  await test.step("Then 顧客的頁面自動顯示原因與已經退款，可以重新點餐", async () => {
    await expect(guest.getByRole("heading", { name: "店家取消了訂單" })).toBeVisible({ timeout: 30_000 });
    await expect(guest.getByText("店家留言：牛肉剛好用完了，很抱歉")).toBeVisible();
    await expect(guest.getByText(/\$180 已經退回你的 LINE Pay/)).toBeVisible({ timeout: 30_000 });
    await expect(guest.getByRole("link", { name: "重新點餐" })).toBeVisible();
  });
});

// 每天整天營業、只接 LINE Pay 的門市，賣 180 元的牛肉麵。店員已經登入，停在待出餐。
async function openTakeout(page: Page, name: string, perTime = 5) {
  const brand = await createBrand(page, name);
  await addItem(page, brand, "牛肉麵", "180");
  await openEveryDay(page, brand, { opens: "00:00", closes: "23:59" });
  await dialog(page, "設定 LINE Pay", { channelId: "1234567890", channelSecret: "local-line-pay-secret" });
  await page.reload();
  const allow = page.getByRole("checkbox", { name: "開放顧客線上點外帶" });
  await hydrated(allow);
  await allow.click();
  await page.getByLabel("最快幾分鐘可以取餐").fill("5");
  await page.getByLabel("每個取餐時間最多幾張單").fill(String(perTime));
  await page.getByRole("button", { name: "儲存線上外帶" }).click();
  await expect(page.getByText("已儲存")).toBeVisible();
  await setUpCounter(page, brand);
  await clockIn(page);
  await page.goto("/pos/orders");
  return brand;
}
