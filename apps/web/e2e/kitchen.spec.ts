import { expect, test } from "@playwright/test";

import { addItem, addTable, addToCart, clockIn, createBrand, hydrated, seatAtA1, setUpCounter } from "./support";

test("廚房看得到要做什麼、等了多久，按錯可以復原", async ({ page, browser }) => {
  const orderUrl = await test.step("Given 客人坐在 A1，廚房開著畫面並打開提示音", async () => {
    const brand = await createBrand(page, "e2e-kitchen");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    const url = await seatAtA1(page);

    // 記錄發出幾次聲音；測試的瀏覽器沒有喇叭。
    await page.addInitScript(() => {
      const start = OscillatorNode.prototype.start;
      OscillatorNode.prototype.start = function (when) {
        document.documentElement.dataset.beeps = String(Number(document.documentElement.dataset.beeps ?? 0) + 1);
        start.call(this, when);
      };
    });
    await page.clock.install();
    await page.goto("/pos/kitchen");
    const sound = page.getByRole("button", { name: /提示音/ });
    await hydrated(sound);
    await sound.click();
    await expect(sound).toHaveAttribute("aria-pressed", "true");
    await expect(page.getByText("目前沒有要做的餐點")).toBeVisible();
    return url;
  });
  const ticket = page.getByRole("article", { name: /A1/ });

  await test.step("When 顧客點了 2 份，Then 訂單自己出現並發出提示音，沒有價格也沒有取消", async () => {
    await expect(page.locator("html[data-beeps]")).toHaveCount(0);
    const guest = await (await browser.newContext({ locale: "zh-TW", viewport: { width: 390, height: 844 } })).newPage();
    await guest.goto(orderUrl);
    await addToCart(guest, "牛肉麵");
    const cart = guest.getByRole("region", { name: "購物車" });
    await cart.getByRole("button", { name: "看購物車內容" }).click();
    await cart.getByRole("button", { name: "增加牛肉麵" }).click();
    await guest.getByRole("button", { name: /送出訂單/ }).click();

    await expect(ticket).toBeVisible();
    await expect(page.locator("html[data-beeps]")).toHaveCount(1);
    await expect(ticket).not.toContainText("$");
    await expect(ticket.getByRole("button", { name: /取消/ })).toHaveCount(0);
  });

  await test.step("When 過了 10 分鐘、20 分鐘，Then 顯示等了多久", async () => {
    await page.clock.fastForward("11:00");
    await expect(ticket.getByText(/^1[01] 分$/)).toBeVisible();
    // 快轉會讓即時更新重新連線、重新讀取頁面，改用伺服器真正的時間，等候時間又從 0 開始算。
    // 不一定什麼時候發生，所以這次快轉的時間自己就要超過 20 分鐘。
    await page.clock.fastForward("21:00");
    await expect(ticket.getByText(/^[23]\d 分$/)).toBeVisible();
  });

  await test.step("When 先上 1 份，Then 剩下的還在", async () => {
    await ticket.getByRole("button", { name: "牛肉麵 上 1 份" }).click();
    await expect(page.getByText("A1 牛肉麵 × 1 已上菜")).toBeVisible();
    await expect(ticket.getByRole("button", { name: "牛肉麵 上菜" })).toContainText("1");
  });

  await test.step("When 全部上菜，Then 訂單離開；按復原，Then 又回來", async () => {
    await ticket.getByRole("button", { name: "A1 全部上菜" }).click();
    await expect(ticket).toBeHidden();
    await page.getByRole("button", { name: "復原" }).click();
    await expect(ticket).toBeVisible();
    await expect(page.locator("html[data-beeps='2']")).toHaveCount(1); // 一次提示是兩聲，復原不會再響。
  });
});
