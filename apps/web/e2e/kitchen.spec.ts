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
  const beeps = async () => Number((await page.locator("html").getAttribute("data-beeps")) ?? 0); // 一次提示是兩聲
  const order = async (more = 0) => {
    const guest = await (await browser.newContext({ locale: "zh-TW", viewport: { width: 390, height: 844 } })).newPage();
    await guest.goto(orderUrl);
    await addToCart(guest, "牛肉麵");
    const cart = guest.getByRole("region", { name: "購物車" });
    if (more > 0) {
      await cart.getByRole("button", { name: "看購物車內容" }).click();
      await cart.getByRole("button", { name: "增加牛肉麵" }).click({ clickCount: more });
    }
    await guest.getByRole("button", { name: /送出訂單/ }).click();
  };

  await test.step("When 顧客點了 2 份，Then 訂單自己出現並發出提示音，沒有價格也沒有取消", async () => {
    expect(await beeps()).toBe(0);
    await order(1);

    await expect(ticket).toBeVisible();
    await expect.poll(beeps).toBeGreaterThanOrEqual(2);
    await expect(ticket).not.toContainText("$");
    await expect(ticket.getByRole("button", { name: /取消/ })).toHaveCount(0);
  });

  await test.step("When 沒有人處理，Then 標成新訂單，每 30 秒再響一次", async () => {
    await expect(ticket.getByText("新訂單")).toBeVisible();
    for (let again = 1; again <= 2; again++) {
      const before = await beeps();
      await page.clock.fastForward("00:31");
      await expect.poll(beeps).toBeGreaterThan(before);
    }
  });

  await test.step("When 有人碰一下畫面，Then 不再響，標示消失，訂單的位置不變", async () => {
    const place = await ticket.boundingBox();
    await page.getByRole("heading", { name: /廚房/ }).click();
    await expect(ticket.getByText("新訂單")).toHaveCount(0);
    expect(await ticket.boundingBox()).toEqual(place);
    const before = await beeps();
    await page.clock.fastForward("02:00");
    await expect(ticket).toBeVisible();
    expect(await beeps()).toBe(before);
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
    await expect(ticket.getByText(/^1\d 分$/)).toBeVisible(); // 前面已經快轉過幾分鐘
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
    const before = await beeps();
    await page.getByRole("button", { name: "復原" }).click();
    await expect(ticket).toBeVisible();
    await expect(ticket.getByText("新訂單")).toHaveCount(0);
    expect(await beeps()).toBe(before);
  });

  await test.step("When 剛碰過畫面就來了新訂單，Then 只響一次", async () => {
    const before = await beeps();
    await page.getByRole("heading", { name: /廚房/ }).click();
    await order();
    await expect(ticket.filter({ hasText: "新訂單" })).toHaveCount(1);
    await expect.poll(beeps).toBe(before + 2);
    await page.waitForTimeout(2_000); // 之後重新讀取頁面時也不能再響
    expect(await beeps()).toBe(before + 2);
    await ticket.filter({ hasText: "新訂單" }).getByRole("button", { name: "A1 全部上菜" }).click();
    await expect(ticket).toHaveCount(1);
  });

  await test.step("When 又有新訂單，從待出餐上了其中一份，Then 廚房也不再響", async () => {
    await order(1);
    const second = ticket.filter({ hasText: "新訂單" });
    await expect(second).toHaveCount(1);
    const counter = await page.context().newPage();
    await counter.goto("/pos/orders");
    const serveOne = counter.getByRole("button", { name: "牛肉麵 上 1 份" }).last();
    await hydrated(serveOne);
    await serveOne.click();
    await expect(second).toHaveCount(0);
    const before = await beeps();
    await page.clock.fastForward("01:00");
    expect(await beeps()).toBe(before);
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
