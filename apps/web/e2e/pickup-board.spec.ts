import type { Page } from "@playwright/test";

import { expect, test } from "./record";
import { addItem, addTable, clockIn, createBrand, fill, hydrated, quickAdd, seatAtA1, setUpCounter } from "./support";

// 店員在櫃台點一份牛肉麵外帶，送出後回到待出餐。
async function takeout(page: Page, customerName: string) {
  await page.goto("/pos/takeout");
  await quickAdd(page, "牛肉麵");
  await fill(page.locator("main"), { customerName });
  await page.getByRole("button", { name: /送出訂單/ }).click();
  await expect(page.getByText(`外帶 ${customerName}`)).toBeVisible();
}

const ticket = (page: Page, name: string) => page.getByRole("article").filter({ hasText: `外帶 ${name}` });

test("外帶做好了在店裡的看板叫號，取餐後消失", async ({ page }) => {
  await test.step("Given 店長打開外帶叫號，店員停在待出餐", async () => {
    const brand = await createBrand(page, "e2e-pickup");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await page.goto(`/${brand}/main/settings`);
    const use = page.getByRole("checkbox", { name: "使用外帶叫號" });
    await hydrated(use);
    await use.click();
    await page.getByRole("button", { name: "儲存外帶叫號" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
    await page.getByRole("heading", { name: "外帶叫號" }).scrollIntoViewIfNeeded();
    await setUpCounter(page, brand);
    await clockIn(page);
  });

  const board = await page.context().newPage();
  const preparing = board.getByRole("region", { name: "準備中" }).getByRole("listitem");
  const ready = board.getByRole("region", { name: "可以取餐" }).getByRole("listitem");
  const beeps = board.locator("html");

  await test.step("When 從待出餐打開叫號看板，Then 說明目前沒有外帶，也沒有店員的選單", async () => {
    // 記錄發出幾次聲音；測試的瀏覽器沒有喇叭。一次提示音有高低兩聲。
    await board.addInitScript(() => {
      const start = OscillatorNode.prototype.start;
      OscillatorNode.prototype.start = function (when) {
        document.documentElement.dataset.beeps = String(Number(document.documentElement.dataset.beeps ?? 0) + 1);
        start.call(this, when);
      };
    });
    await board.goto("/pos/orders");
    await board.getByRole("link", { name: "叫號看板" }).click();
    await expect(board.getByText("目前沒有外帶")).toBeVisible();
    await expect(board.getByRole("navigation")).toHaveCount(0);
    const sound = board.getByRole("button", { name: /提示音/ });
    await hydrated(sound);
    await sound.click();
    await expect(sound).toHaveAttribute("aria-pressed", "true");
  });

  await test.step("When 內用點了餐，又來了兩張外帶，Then 看板只有外帶的號碼，沒有稱呼與餐點", async () => {
    await seatAtA1(page);
    await page.getByRole("link", { name: "點餐", exact: true }).click();
    await quickAdd(page, "牛肉麵");
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await expect(page.getByText("#1", { exact: true })).toBeVisible();
    await takeout(page, "林先生");
    await takeout(page, "王小姐");
    await expect(preparing).toHaveText(["2", "3"]);
    await expect(ready).toHaveCount(0);
    await expect(board.getByText(/林先生|王小姐|牛肉麵/)).toHaveCount(0);
  });

  await test.step("When 林先生先付款、餐做好了，Then 2 號移到可以取餐並發出提示音，訂單留在待出餐", async () => {
    await expect(beeps).not.toHaveAttribute("data-beeps");
    await ticket(page, "林先生").getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByRole("dialog").getByRole("button", { name: /確認收到/ }).click();
    await expect(ticket(page, "林先生").getByText("已結帳", { exact: true })).toBeVisible();
    await ticket(page, "林先生").getByRole("button", { name: "牛肉麵 上菜" }).click();
    await expect(ready).toHaveText(["2"]);
    await expect(preparing).toHaveText(["3"]);
    await expect(beeps).toHaveAttribute("data-beeps", "2");
    await expect(page.getByRole("button", { name: "外帶 林先生已取餐" })).toBeVisible();
  });

  await test.step("When 3 號也做好了，Then 剛好的排在最前面", async () => {
    await ticket(page, "王小姐").getByRole("button", { name: "牛肉麵 上菜" }).click();
    await expect(ready).toHaveText(["3", "2"]);
    await expect(beeps).toHaveAttribute("data-beeps", "4");
  });

  await test.step("When 看板斷線，Then 說明畫面停在幾點，號碼還在；恢復後自動接上", async () => {
    const lost = board.getByRole("alert").filter({ hasText: "連線中斷" });
    // setOffline 不會切斷已經連上的長連線，所以擋下即時更新的請求再重新整理。
    const live = /\/pos\/live$/;
    await board.route(live, (route) => route.abort());
    await board.reload();
    await expect(lost).toBeVisible();
    await expect(ready).toHaveText(["3", "2"]);
    await board.unroute(live);
    await expect(lost).toBeHidden({ timeout: 30_000 });
  });

  await test.step("When 按錯了退回一份，Then 3 號回到準備中", async () => {
    await ticket(page, "王小姐").getByRole("button", { name: "牛肉麵 退回 1 份" }).click();
    await expect(preparing).toHaveText(["3"]);
    await expect(ready).toHaveText(["2"]);
  });

  await test.step("When 林先生取餐、王小姐整張取消，Then 號碼都消失", async () => {
    await page.getByRole("button", { name: "外帶 林先生已取餐" }).click();
    await expect(ready).toHaveCount(0);
    await ticket(page, "王小姐").getByRole("button", { name: "取消餐點" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "取消餐點" }).click();
    await expect(board.getByText("目前沒有外帶")).toBeVisible();
    await expect(ticket(page, "林先生")).toHaveCount(0);
  });

  await test.step("When 離開看板，Then 要輸入 PIN 才能操作", async () => {
    await board.getByRole("button", { name: "離開" }).click();
    await expect(board.getByText("誰要操作？")).toBeVisible();
  });
});
