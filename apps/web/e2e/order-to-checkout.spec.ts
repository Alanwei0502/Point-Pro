import { type Page } from "@playwright/test";

import { expect, test } from "./record";
import {
  addItem,
  addToCart,
  clockIn,
  createBrand,
  dialog,
  fill,
  hydrated,
  openEveryDay,
  quickAdd,
  seatAtA1,
  setUpCounter,
} from "./support";

// 從註冊品牌、點餐到結帳。每次執行都建立一個新的品牌，不會動到其他資料。
test("顧客掃碼點餐，用 LINE Pay 付款，店員結帳", async ({ page, browser }) => {
  const brand = await test.step("註冊並建立品牌", () => createBrand(page, "e2e"));

  await test.step("設定菜單、LINE Pay 與店員", async () => {
    await addItem(page, brand, "牛肉麵", "180");

    await page.goto(`/${brand}/main/settings`);
    // 模擬的 LINE Pay 只接受這組密鑰，見 apps/api/internal/devlinepay。
    await dialog(page, "設定 LINE Pay", { channelId: "1234567890", channelSecret: "local-line-pay-secret" });

    await setUpCounter(page, brand);
  });

  await test.step("在座位圖加入桌子，拖曳後儲存", async () => {
    await page.goto(`/${brand}/main/floor-plan`);
    await page.getByRole("button", { name: "加入桌子" }).click();
    await page.getByLabel("桌號", { exact: true }).fill("A1");
    const table = page.getByRole("group", { name: "座位圖" }).getByRole("button", { name: /^A1/ });
    const before = (await table.boundingBox())!;
    await drag(page, center(before), 120, 80);
    const moved = (await table.boundingBox())!;
    expect(moved.x).toBeGreaterThan(before.x + 60);
    expect(moved.y).toBeGreaterThan(before.y + 40);
    // 右下角的把手用來改變大小，位置不動。
    await drag(page, { x: moved.x + moved.width, y: moved.y + moved.height }, 100, 0);
    const resized = (await table.boundingBox())!;
    expect(resized.width).toBeGreaterThan(moved.width + 50);
    expect(resized.x).toBeCloseTo(moved.x, 0);

    await page.getByRole("button", { name: "儲存" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
    const label = await table.textContent();
    await page.reload();
    await expect(table).toHaveText(label!); // 包含給螢幕閱讀器的位置與大小
  });

  await test.step("在座位圖上選桌子訂位，再改到另一個時間", async () => {
    await openEveryDay(page, brand);

    await page.goto(`/${brand}/main/reservations`);
    await page.getByRole("link", { name: "下一週" }).click();
    await page.waitForURL(/\/reservations\?date=/);
    const board = page.locator("main:visible");
    await board.getByRole("button", { name: "18:00" }).click();
    await board.getByRole("group", { name: "18:00 的座位圖" }).getByRole("button", { name: /^A1/ }).click();
    await fill(board, { name: "王小明", phone: "0912345678", partySize: "3" });
    await board.getByRole("button", { name: "新增訂位" }).click();
    await expect(board.getByRole("heading", { name: "王小明，3 位" })).toBeVisible();

    await board.getByRole("button", { name: "修改訂位" }).click();
    await board.getByRole("button", { name: "19:00" }).click();
    await board.getByRole("button", { name: "儲存修改" }).click();
    await expect(board.getByText("19:00–20:30")).toBeVisible();
    await expect(
      board.getByRole("group", { name: "19:00 的座位圖" }).getByRole("button", { name: /A1.*王小明/ }),
    ).toBeVisible();
  });

  const orderUrl = await test.step("店員輸入 PIN，讓客人入座", async () => {
    await clockIn(page);
    return seatAtA1(page);
  });
  // 兩位客人用各自的手機，和店員的裝置分開。
  const [guest, friend] = await Promise.all(
    [0, 1].map(async () => (await browser.newContext({ locale: "zh-TW" })).newPage()),
  );
  await Promise.all([guest.goto(orderUrl), friend.goto(orderUrl)]);

  await test.step("沒有變動時，手機只查詢版本，不重新讀取頁面", async () => {
    await hydrated(friend.getByRole("button", { name: /牛肉麵/ }));
    const reads: string[] = [];
    friend.on("request", (request) => request.headers()["rsc"] && reads.push(request.url()));
    // 回到這個分頁時會立刻檢查，不用等 15 秒。第二次有回應時，第一次早就決定好要不要重新讀取。
    const check = async () => {
      const checked = friend.waitForResponse(/\/version$/, { timeout: 3_000 });
      await friend.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
      expect((await checked).status()).toBe(200);
    };
    // 按鈕可以按時，監聽這個事件的程式不一定已經開始，所以第一次要試到有回應為止。
    await expect(check).toPass();
    await check();
    expect(reads).toEqual([]);
  });

  await test.step("重新整理頁面後，購物車還在", async () => {
    await addToCart(guest, "牛肉麵");
    await guest.reload();
    await expect(guest.getByRole("button", { name: /送出訂單.*180/ })).toBeVisible();
  });

  await test.step("送出後，同桌與店員不用重新整理就看得到", async () => {
    await guest.getByRole("button", { name: /送出訂單/ }).click();
    await expect(guest.getByRole("status").filter({ hasText: "訂單已送出" })).toBeVisible();
    await expect(page.getByText(/合計.*180/)).toBeVisible();
    await expect(friend.getByText(/合計.*180/)).toBeVisible({ timeout: 20_000 });
    // 已經送出的內容不能在重新整理之後又回到購物車。
    await guest.reload();
    await expect(guest.getByText(/合計.*180/)).toBeVisible();
    await expect(guest.getByRole("region", { name: "購物車" })).toBeHidden();
  });

  await test.step("用 LINE Pay 付款後回到點餐頁", async () => {
    await guest.getByRole("button", { name: "用 LINE Pay 付款" }).click();
    await guest.getByRole("button", { name: "付款" }).click();
    await expect(guest.getByText("付款完成")).toBeVisible();
    await guest.getByRole("link", { name: "回到點餐頁" }).click();
    await expect(guest.getByText("已經結帳")).toBeVisible();
  });

  await test.step("店員看到已結帳，讓客人離席", async () => {
    await expect(page.getByText("已結帳", { exact: true }).filter({ visible: true })).toBeVisible();
    await dialog(page, "離席", {});
    await expect(page.getByText("目前沒有客人")).toBeVisible();
    await friend.reload();
    await expect(friend.getByRole("heading", { name: "用餐已結束" })).toBeVisible();
  });

  await test.step("外帶用現金結帳", async () => {
    await page.goto("/pos/takeout");
    await quickAdd(page, "牛肉麵");
    await fill(page.locator("main"), { customerName: "林先生" });
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByRole("button", { name: "$200", exact: true }).click();
    await expect(page.getByLabel("收到的金額")).toHaveValue("200");
    await page.getByRole("button", { name: /確認收到.*180/ }).click();
    await expect(page.getByText("已結帳", { exact: true }).filter({ visible: true })).toBeVisible();
  });

  await test.step("找零留在畫面上，換頁也還在，按「知道了」才消失", async () => {
    const change = page.getByRole("status").filter({ hasText: "找零 $20" });
    await expect(change).toContainText("外帶 林先生 收到 $200");
    await page.getByRole("link", { name: "現場" }).click();
    await expect(page.getByRole("heading", { name: "用餐中" })).toBeVisible();
    await change.getByRole("button", { name: "知道了" }).click();
    await expect(page.getByText("找零 $20")).toBeHidden();
  });
});

const center = (box: { x: number; y: number; width: number; height: number }) => ({
  x: box.x + box.width / 2,
  y: box.y + box.height / 2,
});

async function drag(page: Page, from: { x: number; y: number }, dx: number, dy: number) {
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move(from.x + dx, from.y + dy, { steps: 8 });
  await page.mouse.up();
}
