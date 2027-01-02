import { type Browser } from "@playwright/test";

import { expect, test } from "./record";
import { createBrand, fill, hydrated, login } from "./support";

// 老闆、店長與平台管理者各自登入自己的瀏覽器。
test("邀請店長加入；平台停用品牌後只能查看，重新啟用就恢復", async ({ page, browser }) => {
  const brand = await createBrand(page, "e2e-team");

  const link = await test.step("Given 老闆邀請一位店長", async () => {
    await page.goto(`/${brand}/members`);
    const invite = page.getByRole("button", { name: "邀請成員" });
    await hydrated(invite);
    await invite.click();
    const box = page.getByRole("dialog");
    await fill(box, { displayName: "阿金" });
    await box.getByLabel("角色").selectOption("店長");
    await box.getByText("本店").click();
    await box.getByRole("button", { name: "產生邀請連結" }).click();
    return box.getByRole("textbox", { name: "邀請連結" }).inputValue();
  });

  const manager = await newPage(browser);
  await test.step("When 店長打開連結、登入並接受，Then 看得到門市，看不到品牌的菜單與成員", async () => {
    await manager.goto(link);
    await login(manager, `${brand}-manager@example.com`);
    await expect(manager.getByText("你會以「阿金」的名稱成為店長")).toBeVisible();
    const accept = manager.getByRole("button", { name: "接受邀請" });
    await hydrated(accept);
    await accept.click();
    await expect(manager.getByRole("link", { name: "本店" }).first()).toBeVisible();
    await expect(manager.getByRole("link", { name: "成員" })).toBeHidden();
    await manager.goto(`/${brand}/members`);
    await expect(manager.getByRole("heading", { name: "找不到這個頁面" })).toBeVisible();
  });

  const operator = await newPage(browser);
  const shop = new URL("/", page.url());
  shop.hostname = shop.hostname.replace(/^app\./, `${brand}.`);
  const row = operator.getByRole("row").filter({ hasText: brand });
  const change = async (action: string) => {
    const trigger = row.getByRole("button", { name: action });
    await hydrated(trigger);
    await trigger.click();
    await operator.getByRole("dialog").getByRole("button", { name: action, exact: true }).click();
  };

  // 公開菜單會快取，停用與恢復都要馬上反映出來。
  const menu = new URL("/main/menu", shop);
  await manager.goto(menu.href);
  await expect(manager.getByRole("heading", { name: "本店" })).toBeVisible();

  await test.step("When 平台管理者停用品牌，Then 後台顯示已停用，顧客頁暫停", async () => {
    await operator.goto("/platform");
    await login(operator, `${brand}-platform@example.com`, { platformAdmin: true });
    await change("停用");
    await expect(row.getByText("已停用")).toBeVisible();
    await page.goto(`/${brand}`);
    await expect(page.getByText("這個品牌已被停用")).toBeVisible();
    // 首頁會自己轉到「暫停服務」。先等它出現，才不會打斷下一次換頁，也才確定看的不是還沒載入的頁面。
    await manager.goto(shop.href);
    await expect(manager.getByRole("heading", { name: "暫停服務" })).toBeVisible();
    await expect(manager.getByRole("link", { name: /菜單|訂位/ })).toHaveCount(0);
    await manager.goto(menu.href);
    await expect(manager.getByRole("heading", { name: "暫停服務" })).toBeVisible();
  });

  await test.step("When 重新啟用，Then 恢復正常", async () => {
    await change("重新啟用");
    await expect(row.getByText("正常")).toBeVisible();
    await page.reload();
    await expect(page.getByText("這個品牌已被停用")).toBeHidden();
    await manager.goto(menu.href);
    await expect(manager.getByRole("heading", { name: "本店" })).toBeVisible();
  });
});

async function newPage(browser: Browser) {
  return (await browser.newContext({ locale: "zh-TW" })).newPage();
}
