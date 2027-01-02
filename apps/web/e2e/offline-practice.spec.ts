import { expect, test } from "./record";
import { choose, orderNoodles, prepareRegister, takeCash } from "./offline-support";
import { hydrated } from "./support";

// 斷網時才第一次用一定會出錯，所以平常就要能練習，而且不能弄髒真的帳。
test("練習離線收銀，不會變成真的帳；真的斷網時要先結束練習", async ({ page }) => {
  const brand = await test.step("Given 離線收銀機還沒有練習過", async () => {
    const brand = await prepareRegister(page, "e2e-offline-practice");
    await page.goto(`/${brand}/main/team`);
    await expect(page.getByText("還沒有練習過離線收銀")).toBeVisible();
    return brand;
  });
  const start = async () => {
    const button = page.getByRole("button", { name: "練習", exact: true });
    await expect
      .poll(async () => {
        await page.goto("/pos/offline");
        await expect(page.getByRole("heading", { name: "現在連得上，不需要離線收銀" })).toBeVisible();
        return button.isVisible();
      }, { timeout: 40_000 })
      .toBe(true);
    await hydrated(button);
    await button.click();
    await choose(page);
  };
  const practising = page.getByText("練習中：不會上傳，不算營業額");

  await test.step("When 練習入座、點餐、收現金，Then 操作和真的一樣，全程標示練習中", async () => {
    await page.goto("/pos/floor");
    await start();
    await expect(practising).toBeVisible();
    await page.getByRole("button", { name: /A1.*空桌/ }).click();
    await page.getByRole("button", { name: "入座並點餐" }).click();
    await orderNoodles(page, 1);
    await page.getByRole("button", { name: "廚房知道了" }).click();
    await takeCash(page, "200");
    await expect(page.getByRole("dialog")).toBeHidden();
    await expect(page.getByText("找零 $20")).toBeVisible();
    await expect(practising).toBeVisible();
  });

  await test.step("When 重新整理，Then 仍然在練習，不會變成真的", async () => {
    await page.reload();
    await expect(practising).toBeVisible();
    await choose(page);
    await expect(page.getByRole("button", { name: /A1.*180.*已結帳/ })).toBeVisible();
  });

  await test.step("When 結束練習，Then 內容清掉，桌位與帳單都沒有變", async () => {
    await page.getByRole("button", { name: "結束練習" }).click();
    await expect(page.getByRole("heading", { name: "現在連得上，不需要離線收銀" })).toBeVisible();
    await page.goto("/pos/bills");
    await expect(page.getByText("這一天沒有帳單。")).toBeVisible();
    await page.goto("/pos/floor");
    await expect(page.getByText("位 · ")).toBeHidden();
  });

  await test.step("Then 後台寫出上次練習的時間", async () => {
    await page.goto(`/${brand}/main/team`);
    await expect(page.getByText("上次練習：")).toBeVisible();
    await expect(page.getByText("還沒有練習過離線收銀")).toBeHidden();
  });

  await test.step("When 練習到一半真的斷網，Then 不能繼續練習，要先開始真的離線收銀", async () => {
    await page.goto("/pos/floor");
    await start();
    await page.getByRole("button", { name: /A1.*空桌/ }).click();
    await page.getByRole("button", { name: "入座並點餐" }).click();
    await orderNoodles(page, 1);
    await page.context().setOffline(true);
    await expect(page.getByRole("heading", { name: "店裡真的斷網了" })).toBeVisible({ timeout: 40_000 });
  });

  await test.step("When 開始離線收銀，Then 是乾淨的桌位，收到的錢恢復後會上傳", async () => {
    await page.getByRole("button", { name: "結束練習，開始離線收銀" }).click();
    await choose(page);
    await expect(practising).toBeHidden();
    await page.getByRole("button", { name: /A1.*空桌/ }).click();
    await page.getByRole("button", { name: "入座並點餐" }).click();
    await orderNoodles(page, 2);
    await page.getByRole("button", { name: "廚房知道了" }).click();
    await takeCash(page, "360");
    await expect(page.getByText("已結帳")).toBeVisible();
    await page.context().setOffline(false);
    await expect(page.getByText("已經恢復連線。")).toBeVisible({ timeout: 40_000 });
    await page.goto("/pos/bills");
    await expect(page.getByText("實收 $360")).toBeVisible();
  });
});
