import type { Locator, Page } from "@playwright/test";

import { goOffline, orderNoodles, prepareRegister } from "./offline-support";
import { expect, test } from "./record";
import { addItem, addTable, clockIn, createBrand, dialog, hydrated, quickAdd, seatAtA1, setAvailability, setUpCounter } from "./support";

const TABLET = { width: 1180, height: 820 }; // iPad 橫拿時瀏覽器可以用的大小
const PHONE = { width: 390, height: 844 };

// 測試的瀏覽器用滑鼠：櫃檯的觸控機有時也會回報成滑鼠，按鈕仍然要夠大。
test.use({ viewport: TABLET });

const fontSize = (text: Locator) => text.evaluate((el) => parseFloat(getComputedStyle(el).fontSize));
const overflowX = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
const pageHeight = (page: Page) => page.evaluate(() => document.documentElement.scrollHeight);

// 高度不到 44px 的按鈕、連結與輸入框。看不見的（給螢幕閱讀器的、藏起來的上一頁）不算。
async function tooSmall(page: Page) {
  const targets = await page.evaluate(() =>
    [...document.querySelectorAll<HTMLElement>("main button, main a[data-slot=button], main input, main select, header button, header a")]
      .filter((el) => el.checkVisibility() && !el.matches(".sr-only, [type=checkbox], [type=radio]"))
      .map((el) => ({ what: el.getAttribute("aria-label") ?? el.textContent, height: el.getBoundingClientRect().height }))
      .filter((x) => x.height > 0),
  );
  expect(targets.length).toBeGreaterThan(0); // 畫面還沒出現就量的話，什麼都量不到
  return targets.filter((x) => x.height < 44);
}

test("門市裝置的每一頁重點夠大、按得到，不用往下捲去找", async ({ page, browser }) => {
  const { brand, visit } = await test.step("Given A1 的客人點了 1 份，正在叫店員結帳", async () => {
    const brand = await createBrand(page, "e2e-terminal");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    const orderUrl = await seatAtA1(page);
    const visit = new URL(page.url()).pathname;
    await page.getByRole("link", { name: "點餐", exact: true }).click();
    await quickAdd(page, "牛肉麵");
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await expect(page.getByRole("button", { name: "結帳", exact: true })).toBeVisible();

    const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
    await guest.goto(orderUrl);
    const ask = guest.getByRole("button", { name: "要結帳" });
    await hydrated(ask);
    await ask.click();
    await expect(guest.getByText("已經通知店員：要結帳")).toBeVisible();

    await page.goto("/pos/waitlist");
    await dialog(page, "登記候位", { name: "陳小姐", phone: "0912-345-678" });
    await expect(page.getByRole("list", { name: "候位" })).toContainText("陳小姐");
    return { brand, visit };
  });

  await test.step("When 打開現場，Then 座位圖、等店員的客人與入座都在畫面內", async () => {
    await page.goto("/pos/floor");
    const map = page.getByRole("group", { name: "座位圖" });
    await expect(map).toBeInViewport({ ratio: 1 });
    await expect(page.getByRole("list", { name: "正在等店員的客人" })).toBeInViewport({ ratio: 1 });
    await expect(page.getByRole("link", { name: "入座", exact: true })).toBeInViewport({ ratio: 1 });
    expect(await pageHeight(page)).toBeLessThanOrEqual(TABLET.height);
    expect(await fontSize(map.getByText("A1", { exact: true }))).toBeGreaterThanOrEqual(20);
  });

  await test.step("When 打開入座，Then 座位圖與送出都在畫面內", async () => {
    await page.goto("/pos/seat");
    await expect(page.getByRole("group", { name: /桌位/ })).toBeInViewport({ ratio: 1 });
    await expect(page.locator("main").getByRole("button", { name: "入座" })).toBeInViewport({ ratio: 1 });
    expect(await pageHeight(page)).toBeLessThanOrEqual(TABLET.height);
  });

  await test.step("When 打開候位，Then 號碼與稱呼至少 20px", async () => {
    await page.goto("/pos/waitlist");
    const party = page.getByRole("list", { name: "候位" }).getByRole("listitem");
    expect(await fontSize(party.getByText("#1", { exact: true }))).toBeGreaterThanOrEqual(20);
    expect(await fontSize(party.getByText("陳小姐"))).toBeGreaterThanOrEqual(20);
  });

  await test.step("When 打開待出餐，Then 桌號、菜名至少 20px，寫出等了多久", async () => {
    await page.goto("/pos/orders");
    const order = page.getByRole("article").filter({ hasText: "A1" });
    await expect(page.getByRole("heading", { name: "1 張訂單，1 份未上" })).toBeVisible();
    expect(await fontSize(order.getByRole("heading", { name: "A1" }))).toBeGreaterThanOrEqual(20);
    expect(await fontSize(order.getByText("牛肉麵", { exact: true }))).toBeGreaterThanOrEqual(20);
    await expect(order.getByText(/^(剛到|\d 分)$/)).toBeVisible();
    expect(await pageHeight(page)).toBeLessThanOrEqual(TABLET.height);
  });

  const checkout = page.getByRole("button", { name: "結帳", exact: true });
  await test.step("When 打開來客頁，Then 合計最大，結帳不用捲動就按得到", async () => {
    await page.goto(visit);
    expect(await fontSize(page.getByText(/合計.*180/))).toBeGreaterThanOrEqual(28);
    await expect(checkout).toBeInViewport({ ratio: 1 });
    expect((await checkout.boundingBox())!.height).toBeGreaterThanOrEqual(56);
  });

  await test.step("When 結帳，Then 從應收、找零到送出都在畫面內", async () => {
    await hydrated(checkout);
    await checkout.click();
    const box = page.getByRole("dialog");
    await box.getByRole("button", { name: "$500" }).click();
    expect(await fontSize(box.getByRole("paragraph").filter({ hasText: /^\$180$/ }))).toBeGreaterThanOrEqual(40);
    expect(await fontSize(box.getByText("找零 $320"))).toBeGreaterThanOrEqual(32);
    await expect(box.getByRole("button", { name: /確認收到/ })).toBeInViewport({ ratio: 1 });
    await page.keyboard.press("Escape");
  });

  await test.step("When 替客人點餐，Then 菜名至少 18px，一列放得下 4 道", async () => {
    await page.goto(`${visit}/order`);
    const dish = page.getByRole("button", { name: /^牛肉麵/ });
    expect(await fontSize(dish.getByText("牛肉麵"))).toBeGreaterThanOrEqual(18);
    const menu = page.getByRole("list").filter({ has: dish });
    const columns = await menu.evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(" ").length);
    expect(columns).toBeGreaterThanOrEqual(4);
  });

  const pages = ["floor", "seat", "orders", "kitchen", "bills", "cash", "reservations", "menu", "takeout", "waitlist", "unconfirmed"].map((p) => `/pos/${p}`);
  pages.push(visit, `${visit}/order`, `${visit}/tables`);

  await test.step("Then 每一頁的按鈕用滑鼠也至少 44px 高", async () => {
    for (const path of pages) {
      await page.goto(path);
      await expect(page.locator("main h1").first()).toBeVisible();
      expect(await tooSmall(page), path).toEqual([]);
    }
  });

  await test.step("When 換成手機，Then 每一頁都不會左右超出畫面", async () => {
    await page.setViewportSize(PHONE);
    for (const path of pages) {
      await page.goto(path);
      await expect(page.locator("main h1").first()).toBeVisible();
      expect(await overflowX(page), path).toBeLessThanOrEqual(0);
    }
    await page.setViewportSize(TABLET);
  });

  await test.step("When 回到後台，Then 按鈕與字維持原本的大小", async () => {
    await page.goto(`/${brand}/main/menu`);
    const button = page.getByRole("button", { name: "售完", exact: true });
    await expect(button).toBeVisible();
    expect((await button.boundingBox())!.height).toBe(32);
    expect(await fontSize(button)).toBe(14);
  });
});

test("從廚房換到帳單照常往下捲；供應狀態按一下就改，沒網路時變回原本的", async ({ page }) => {
  await test.step("Given 店員正在看廚房", async () => {
    const brand = await createBrand(page, "e2e-terminal-nav");
    await addItem(page, brand, "牛肉麵", "180");
    await setUpCounter(page, brand);
    await clockIn(page);
    await page.setViewportSize({ width: 1180, height: 200 }); // 矮到帳單一定要捲動
    await page.goto("/pos/kitchen");
    await expect(page.getByText("目前沒有要做的餐點")).toBeVisible();
  });

  await test.step("When 按帳單再捲到最下面，Then 上方的導覽仍然看得到", async () => {
    const bills = page.getByRole("link", { name: "帳單", exact: true });
    await hydrated(bills);
    await bills.click();
    await expect(page.getByRole("heading", { name: "帳單" })).toBeVisible();
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
    await expect(bills).toBeInViewport({ ratio: 1 });
    await page.setViewportSize(TABLET);
  });

  const choice = (name: string) =>
    page.getByRole("group", { name: "「牛肉麵」的供應狀態" }).getByRole("button", { name, exact: true });

  await test.step("When 在供應狀態按售完，Then 重新整理後還是售完", async () => {
    await page.goto("/pos/menu");
    await setAvailability(page, "牛肉麵", "售完");
    await page.reload();
    await expect(choice("售完")).toHaveAttribute("aria-pressed", "true");
  });

  await test.step("When 沒有網路時按供應中，Then 變回售完", async () => {
    await hydrated(choice("供應中"));
    await page.context().setOffline(true);
    await choice("供應中").click();
    await expect(page.getByRole("alert").filter({ hasText: /./ }).first()).toBeVisible({ timeout: 30_000 });
    await expect(choice("售完")).toHaveAttribute("aria-pressed", "true");
    await page.context().setOffline(false);
  });
});

test("斷網時的收銀畫面也一樣夠大、按得到", async ({ page }) => {
  await test.step("Given 離線收銀機斷網了", async () => {
    await prepareRegister(page, "e2e-terminal-offline");
    await goOffline(page);
  });

  const table = page.getByRole("button", { name: /A1.*空桌/ });
  await test.step("Then 桌號至少 20px，按鈕至少 44px，手機上不會左右超出", async () => {
    expect(await fontSize(table.getByText("A1", { exact: true }))).toBeGreaterThanOrEqual(20);
    expect(await tooSmall(page)).toEqual([]);
    await page.setViewportSize(PHONE);
    expect(await overflowX(page)).toBeLessThanOrEqual(0);
  });

  await test.step("When 入座並點餐，Then 手機上也放得下", async () => {
    await table.click();
    await page.getByRole("button", { name: "入座並點餐" }).click();
    await expect(page.getByRole("button", { name: /^牛肉麵/ })).toBeVisible();
    expect(await overflowX(page)).toBeLessThanOrEqual(0);
    expect(await tooSmall(page)).toEqual([]);
    await page.setViewportSize(TABLET);
    await orderNoodles(page, 2);
  });

  await test.step("When 收現金，Then 合計、應收與找零都夠大，送出在畫面內", async () => {
    await page.getByRole("button", { name: "廚房知道了" }).click();
    expect(await fontSize(page.getByText(/合計.*360/))).toBeGreaterThanOrEqual(28);
    await page.getByRole("button", { name: "收現金" }).click();
    const box = page.getByRole("dialog");
    await box.getByRole("button", { name: "$500" }).click();
    expect(await fontSize(box.getByRole("paragraph").filter({ hasText: /^\$360$/ }))).toBeGreaterThanOrEqual(40);
    expect(await fontSize(box.getByText("找零 $140"))).toBeGreaterThanOrEqual(32);
    await expect(box.getByRole("button", { name: /確認收到/ })).toBeInViewport({ ratio: 1 });
  });
});
