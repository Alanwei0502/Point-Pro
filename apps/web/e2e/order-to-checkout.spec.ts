import { expect, type Locator, type Page, test } from "@playwright/test";

// 從註冊品牌、點餐到結帳。每次執行都建立一個新的品牌，不會動到其他資料。
test("顧客掃碼點餐，用 LINE Pay 付款，店員結帳", async ({ page, browser }) => {
  const brand = `e2e-${Date.now().toString(36)}`;

  await test.step("註冊並建立品牌", async () => {
    await page.goto("/onboarding");
    await page.getByLabel("用其他 email 登入").fill(`${brand}@example.com`);
    await page.getByRole("button", { name: "登入", exact: true }).click();
    await fill(page.locator("main"), {
      name: "測試食堂",
      slug: brand,
      locationName: "本店",
      locationSlug: "main",
      displayName: "店長",
    });
    await page.getByRole("button", { name: "建立品牌" }).click();
    await page.waitForURL(`**/${brand}`);
  });

  await test.step("設定菜單、LINE Pay 與店員", async () => {
    await page.goto(`/${brand}/menu`);
    await dialog(page, "新增分類", { name: "主食" });
    await page.getByRole("link", { name: "新增餐點" }).click();
    await fill(page.locator("main"), { name: "牛肉麵", price: "180" });
    await page.getByRole("button", { name: "儲存" }).click();
    await expect(page.getByRole("link", { name: "牛肉麵" })).toBeVisible();

    await page.goto(`/${brand}/main/settings`);
    // 模擬的 LINE Pay 只接受這組密鑰，見 apps/api/internal/devlinepay。
    await dialog(page, "設定 LINE Pay", { channelId: "1234567890", channelSecret: "local-line-pay-secret" });

    await page.goto(`/${brand}/main/team`);
    await dialog(page, "新增店員", { displayName: "小陳", employeeNumber: "101", pin: "640719" });
    await dialog(page, "綁定這台裝置", { name: "櫃台" });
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
    await page.goto(`/${brand}/main/settings`);
    const addHours = page.getByRole("button", { name: /新增一段營業時間/ });
    await expect(addHours).toHaveCount(7);
    for (let weekday = 0; weekday < 7; weekday++) {
      await addHours.nth(weekday).click();
    }
    await page.getByRole("button", { name: "儲存", exact: true }).click();
    await expect(page.getByText("已儲存")).toBeVisible();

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

  await test.step("店員輸入 PIN，讓客人入座", async () => {
    await page.goto("/pos");
    await fill(page.locator("main"), { employeeNumber: "101", pin: "640719" });
    await page.getByRole("button", { name: "開始操作" }).click();
    await page.getByRole("link", { name: "入座" }).click();
    // 勾選框看不見，點的是桌子。要指定範圍：Next.js 會把上一頁藏在畫面裡，那裡也有 A1。
    await page.getByRole("group", { name: /桌位/ }).getByText("A1").click();
    await expect(page.getByRole("checkbox", { name: /A1/ })).toBeChecked();
    await page.getByRole("button", { name: "入座" }).click();
    await expect(page.getByRole("heading", { name: "A1" })).toBeVisible();
  });

  await page.getByRole("button", { name: "點餐 QR code" }).click();
  const orderUrl = await page.getByRole("link", { name: "在這台裝置打開" }).getAttribute("href");
  await page.keyboard.press("Escape");
  // 兩位客人用各自的手機，和店員的裝置分開。
  const [guest, friend] = await Promise.all(
    [0, 1].map(async () => (await browser.newContext({ locale: "zh-TW" })).newPage()),
  );
  await Promise.all([guest.goto(orderUrl!), friend.goto(orderUrl!)]);

  await test.step("重新整理頁面後，購物車還在", async () => {
    await addToCart(guest);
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
    await expect(page.getByText("已結帳", { exact: true })).toBeVisible();
    await dialog(page, "離席", {});
    await expect(page.getByText("目前沒有客人")).toBeVisible();
    await friend.reload();
    await expect(friend.getByRole("heading", { name: "用餐已結束" })).toBeVisible();
  });

  await test.step("外帶用現金結帳", async () => {
    await page.goto("/pos/takeout");
    await addToCart(page);
    await fill(page.locator("main"), { customerName: "林先生" });
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByLabel("收到的金額").fill("200");
    await expect(page.getByText(/找零.*20/)).toBeVisible();
    await page.getByRole("button", { name: /確認收到.*180/ }).click();
    await expect(page.getByText("已結帳", { exact: true })).toBeVisible();
  });
});

async function fill(scope: Locator, values: Record<string, string>) {
  for (const [name, value] of Object.entries(values)) {
    await scope.locator(`[name="${name}"]`).fill(value);
  }
}

// 打開對話框、填寫並送出，等它關閉才算成功。
async function dialog(page: Page, trigger: string, values: Record<string, string>) {
  await page.getByRole("button", { name: trigger, exact: true }).click();
  const box = page.getByRole("dialog");
  await fill(box, values);
  await box.locator("button[type=submit]").click();
  await expect(box).toBeHidden();
}

async function addToCart(page: Page) {
  await page.getByRole("button", { name: /牛肉麵/ }).click();
  await page.getByRole("dialog").getByRole("button", { name: /^加入/ }).click();
}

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
