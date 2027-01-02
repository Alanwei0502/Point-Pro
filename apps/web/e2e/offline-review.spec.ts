import { expect, test } from "./record";
import { goOffline, prepareRegister, takeCash, UPLOADS } from "./offline-support";
import { dialog, fill, quickAdd, seatAtA1, staff } from "./support";

const manager = { employeeNumber: "900", pin: "804271" };

// 客人在斷網時用手機付了錢，店員又收了一次現金：錢要兜得起來，就要有人看到並處理。
test("離線時重複收的錢，店長看得到、處理完才移除", async ({ page }) => {
  await test.step("Given A1 點了一碗牛肉麵，店長設定好自己的 PIN", async () => {
    const brand = await prepareRegister(page, "e2e-offline-review");
    await page.goto(`/${brand}/main/team`);
    await dialog(page, "設定員工編號與 PIN", manager);
    await page.goto("/pos");
    await seatAtA1(page);
    await page.getByRole("link", { name: "點餐", exact: true }).click();
    await quickAdd(page, "牛肉麵");
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await expect(page.getByText("合計 $180")).toBeVisible();
  });
  const visit = page.url();

  await test.step("Given 斷網時離線收了 $180，還沒上傳時又在系統上結了一次帳", async () => {
    await goOffline(page);
    await page.getByRole("button", { name: /A1.*180/ }).click();
    await takeCash(page, "180");
    await expect(page.getByText("已結帳")).toBeVisible();
    await page.route(UPLOADS, (route) => route.abort());
    await page.context().setOffline(false);
    await page.goto(visit);
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByRole("dialog").getByText("信用卡", { exact: true }).click();
    await page.getByRole("dialog").getByRole("button", { name: /確認收到/ }).click();
    await expect(page.getByRole("dialog")).toBeHidden();
  });

  await test.step("When 離線的那一筆補傳上來，Then 每一頁上方都提醒", async () => {
    await page.unroute(UPLOADS);
    await expect(page.getByText("有 1 筆斷網時的紀錄對不上")).toBeVisible({ timeout: 45_000 });
  });

  await test.step("Then 清點現金時寫出錢櫃裡多了多少", async () => {
    await page.goto("/pos/cash");
    await expect(page.getByText("錢櫃裡有 $180 是離線時重複收的")).toBeVisible();
  });

  await test.step("When 打開清單，Then 寫出哪一桌、收了多少、該怎麼處理", async () => {
    await page.getByRole("link", { name: "看清單" }).click();
    await expect(page.getByText("這一組已經付過了，離線時又收了現金 $180")).toBeVisible();
    await expect(page.getByRole("link", { name: "到這一組客人" })).toBeVisible();
  });

  await test.step("When 店員用自己的 PIN，Then 不能標示處理好", async () => {
    await page.getByRole("button", { name: "處理好了：A1" }).click();
    await fill(page.getByRole("dialog"), staff);
    await page.getByRole("dialog").locator("button[type=submit]").click();
    await expect(page.getByRole("dialog").getByRole("alert")).toBeVisible();
  });

  await test.step("When 店長核准，Then 從清單移除，提醒也消失", async () => {
    await fill(page.getByRole("dialog"), manager);
    await page.getByRole("dialog").locator("button[type=submit]").click();
    await expect(page.getByText("沒有待確認的。")).toBeVisible();
    await expect(page.getByText("筆斷網時的紀錄對不上")).toBeHidden();
  });
});

test("帳單標示哪一張是離線時收的", async ({ page }) => {
  await test.step("Given 離線時收了一筆外帶，恢復後自動上傳", async () => {
    await prepareRegister(page, "e2e-offline-bills");
    await goOffline(page);
    await page.getByRole("button", { name: "新增外帶" }).click();
    await page.getByLabel("取餐稱呼").fill("林小姐");
    await quickAdd(page, "牛肉麵");
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await page.getByRole("button", { name: "廚房知道了" }).click();
    await takeCash(page, "180");
    await page.context().setOffline(false);
    await expect(page.getByText("已經恢復連線。")).toBeVisible({ timeout: 40_000 });
  });

  await test.step("Then 「帳單」寫出離線收銀", async () => {
    await page.goto("/pos/bills");
    await expect(page.getByText(/現金 · 小陳 · 離線收銀/)).toBeVisible();
  });
});
