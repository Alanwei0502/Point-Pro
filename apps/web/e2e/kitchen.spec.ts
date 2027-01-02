import { expect, test } from "./record";
import { addItem, addTable, addToCart, clockIn, createBrand, hydrated, seatAtA1, setUpCounter } from "./support";

const TABLET = { width: 1180, height: 820 }; // 廚房橫放的平板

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

  await test.step("Then 在平板上，菜名至少 24px、按鈕戴手套也按得到，整頁不用往下捲", async () => {
    await page.setViewportSize(TABLET);
    const size = await ticket.getByText("牛肉麵", { exact: true }).evaluate((el) => parseFloat(getComputedStyle(el).fontSize));
    expect(size).toBeGreaterThanOrEqual(24);
    for (const button of await ticket.getByRole("button").all()) {
      const box = (await button.boundingBox())!;
      expect(Math.min(box.width, box.height)).toBeGreaterThanOrEqual(48);
    }
    expect(await page.evaluate(() => document.documentElement.scrollHeight)).toBeLessThanOrEqual(TABLET.height);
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
    // 復原一直留著，不能蓋住還沒做的餐點。
    const undo = (await page.getByRole("button", { name: "復原" }).boundingBox())!;
    expect(undo.y + undo.height).toBeLessThanOrEqual((await ticket.boundingBox())!.y);
  });

  await test.step("When 全部上菜，Then 訂單離開；按復原，Then 又回來", async () => {
    await ticket.getByRole("button", { name: "A1 全部上菜" }).click();
    await expect(ticket).toBeHidden();
    await page.getByRole("button", { name: "復原" }).click();
    await expect(ticket).toBeVisible();
    await expect(page.locator("html[data-beeps='2']")).toHaveCount(1); // 一次提示是兩聲，復原不會再響。
  });
});

test("訂單多到一個畫面放不下時，廚房知道還有幾張沒看到", async ({ page, browser }) => {
  await test.step("Given 顧客分三次點餐，廚房的畫面只放得下兩張", async () => {
    const brand = await createBrand(page, "e2e-kitchen-many");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    const url = await seatAtA1(page);
    const guest = await (await browser.newContext({ locale: "zh-TW", viewport: { width: 390, height: 844 } })).newPage();
    for (let sent = 1; sent <= 3; sent++) {
      await guest.goto(url);
      await addToCart(guest, "牛肉麵");
      await guest.getByRole("button", { name: /送出訂單/ }).click();
      await expect(guest.getByRole("button", { name: /送出訂單/ })).toHaveCount(0);
    }
    await page.setViewportSize({ width: 820, height: 400 });
    await page.goto("/pos/kitchen");
    await expect(page.getByRole("article")).toHaveCount(3);
  });
  const ticket = page.getByRole("article");
  const after = page.getByRole("button", { name: "後面還有 1 張訂單" });
  const before = page.getByRole("button", { name: /^前面還有 \d 張訂單$/ });

  await test.step("Then 先點的在畫面上，寫出後面還有 1 張", async () => {
    await expect(ticket.first()).toBeInViewport({ ratio: 1 });
    await expect(ticket.last()).not.toBeInViewport();
    await expect(after).toBeVisible();
    await expect(before).toHaveCount(0);
  });

  await test.step("When 按下去，Then 看到最後一張，改成寫前面還有幾張；再按就回來", async () => {
    await hydrated(after);
    await after.click();
    await expect(ticket.last()).toBeInViewport({ ratio: 1 });
    await expect(after).toHaveCount(0);
    await before.click();
    await expect(ticket.first()).toBeInViewport({ ratio: 1 });
    await expect(before).toHaveCount(0);
  });

  await test.step("When 上完一張，Then 都放得下，不再提示", async () => {
    await ticket.first().getByRole("button", { name: /全部上菜/ }).click();
    await expect(ticket).toHaveCount(2);
    await expect(after).toHaveCount(0);
  });
});
