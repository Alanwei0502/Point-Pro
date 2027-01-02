import { expect, type Locator, type Page } from "@playwright/test";

// 各個 E2E 測試共用的操作。

// 用新的帳號註冊並建立一個品牌，回傳品牌的網址代稱。每次執行都是新的品牌，不會動到其他資料。
export async function createBrand(page: Page, prefix: string, brand = `${prefix}-${Date.now().toString(36)}`) {
  await page.goto("/onboarding");
  await login(page, `${brand}@example.com`);
  await fill(page.locator("main"), {
    name: "測試食堂",
    slug: brand,
    locationName: "本店",
    locationSlug: "main",
    displayName: "店長",
  });
  await page.getByRole("button", { name: "建立品牌" }).click();
  await page.waitForURL(`**/${brand}`);
  return brand;
}

// 在本機的登入頁用 email 登入。
export async function login(page: Page, email: string, { platformAdmin = false } = {}) {
  await page.getByLabel("用其他 email 登入").fill(email);
  if (platformAdmin) {
    await page.getByLabel(/同時是平台管理者/).check();
  }
  await page.getByRole("button", { name: "登入", exact: true }).click();
}

// 在「主食」分類新增一道餐點。
export async function addItem(page: Page, brand: string, name: string, price: string) {
  await page.goto(`/${brand}/menu`);
  await dialog(page, "新增分類", { name: "主食" });
  await page.getByRole("link", { name: "新增餐點" }).click();
  await fill(page.locator("main"), { name, price });
  await page.getByRole("button", { name: "儲存" }).click();
  await expect(page.getByRole("link", { name })).toBeVisible();
}

export const staff = { employeeNumber: "101", pin: "640719" };

// 新增店員小陳，並把這個瀏覽器綁定成門市裝置。
export async function setUpCounter(page: Page, brand: string) {
  await page.goto(`/${brand}/main/team`);
  await dialog(page, "新增店員", { displayName: "小陳", ...staff });
  await dialog(page, "綁定這台裝置", { name: "櫃台" });
}

// 在座位圖加入一張桌子。
export async function addTable(page: Page, brand: string, name = "A1") {
  await page.goto(`/${brand}/main/floor-plan`);
  const add = page.getByRole("button", { name: "加入桌子" });
  await hydrated(add);
  await add.click();
  await page.getByLabel("桌號", { exact: true }).fill(name);
  await page.getByRole("button", { name: "儲存" }).click();
  await expect(page.getByText("已儲存")).toBeVisible();
}

// 小陳在門市裝置上輸入 PIN。
export async function clockIn(page: Page) {
  await page.goto("/pos");
  await fill(page.locator("main"), staff);
  await page.getByRole("button", { name: "開始操作" }).click();
  await expect(page.getByRole("link", { name: "入座", exact: true })).toBeVisible(); // 有客人的桌子也寫著幾點入座
}

// 讓客人坐到 A1，停在這組客人的頁面，回傳點餐 QR code 的網址。
export async function seatAtA1(page: Page) {
  await page.getByRole("link", { name: "入座" }).click();
  // 勾選框看不見，點的是桌子。要指定範圍：Next.js 會把上一頁藏在畫面裡，那裡也有 A1。
  await page.getByRole("group", { name: /桌位/ }).getByText("A1").click();
  await expect(page.getByRole("checkbox", { name: /A1/ })).toBeChecked();
  await page.getByRole("button", { name: "入座" }).click();
  await expect(page.getByRole("heading", { name: "A1" })).toBeVisible();
  // 入座後有時是整頁載入，React 還沒接手就按的話，視窗不會打開。
  const qr = page.getByRole("button", { name: "點餐 QR code" });
  await hydrated(qr);
  await qr.click();
  const url = await page.getByRole("link", { name: "在這台裝置打開" }).getAttribute("href");
  await page.keyboard.press("Escape");
  return url!;
}

// 把一份餐點放進購物車。
export async function addToCart(page: Page, name: string) {
  await page.getByRole("button", { name: new RegExp(name) }).click();
  await page.getByRole("dialog").getByRole("button", { name: /^加入/ }).click();
}

// 店員代點沒有選項的餐點：按一下就加入。
export async function quickAdd(page: Page, name: string) {
  const item = page.getByRole("button", { name: new RegExp(`^${name}`) });
  await hydrated(item);
  await item.click();
}

// 在供應狀態按一下就儲存。
export async function setAvailability(page: Page, name: string, value: "供應中" | "售完" | "不供應") {
  const group = page.getByRole("group", { name: `「${name}」的供應狀態` });
  const choice = group.getByRole("button", { name: value, exact: true });
  await hydrated(choice);
  await choice.click();
  await expect(group).toHaveAttribute("aria-busy", "false");
  await expect(choice).toHaveAttribute("aria-pressed", "true");
}

// 每天都營業。沒有指定就用預設的時間。
export async function openEveryDay(page: Page, brand: string, hours?: { opens: string; closes: string }) {
  await page.goto(`/${brand}/main/settings`);
  const addHours = page.getByRole("button", { name: /新增一段營業時間/ });
  await expect(addHours).toHaveCount(7);
  await hydrated(addHours.first());
  for (let weekday = 0; weekday < 7; weekday++) {
    await addHours.nth(weekday).click();
  }
  if (hours) {
    for (const [name, time] of [["開始", hours.opens], ["結束", hours.closes]] as const) {
      for (const input of await page.getByLabel(new RegExp(name)).and(page.locator("input[type=time]")).all()) {
        await input.fill(time);
      }
    }
  }
  await page.getByRole("button", { name: "儲存", exact: true }).click();
  await expect(page.getByText("已儲存")).toBeVisible();
}

export async function fill(scope: Locator, values: Record<string, string>) {
  for (const [name, value] of Object.entries(values)) {
    const field = scope.locator(`[name="${name}"]`);
    await hydrated(field);
    await field.fill(value);
  }
}

// 等 React 接手這個元素。在那之前畫面已經看得到，但按鈕沒有反應，
// 表單則會被瀏覽器直接送出而清空；機器忙的時候很容易發生。
export async function hydrated(element: Locator) {
  await expect
    .poll(() => element.evaluate((el) => Object.keys(el).some((key) => key.startsWith("__reactProps$"))), {
      message: "等 React 接手頁面",
      timeout: 60_000,
    })
    .toBe(true);
}

// 打開對話框、填寫並送出，等它關閉才算成功。
export async function dialog(page: Page, trigger: string, values: Record<string, string>) {
  await page.getByRole("button", { name: trigger, exact: true }).click();
  const box = page.getByRole("dialog");
  await fill(box, values);
  await box.locator("button[type=submit]").click();
  await expect(box).toBeHidden();
}
