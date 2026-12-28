import { expect, type Locator, type Page } from "@playwright/test";

// 各個 E2E 測試共用的操作。

// 用新的帳號註冊並建立一個品牌，回傳品牌的網址代稱。每次執行都是新的品牌，不會動到其他資料。
export async function createBrand(page: Page, prefix: string) {
  const brand = `${prefix}-${Date.now().toString(36)}`;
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
  return brand;
}

// 每天都用預設的時間營業。
export async function openEveryDay(page: Page, brand: string) {
  await page.goto(`/${brand}/main/settings`);
  const addHours = page.getByRole("button", { name: /新增一段營業時間/ });
  await expect(addHours).toHaveCount(7);
  await hydrated(addHours.first());
  for (let weekday = 0; weekday < 7; weekday++) {
    await addHours.nth(weekday).click();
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
