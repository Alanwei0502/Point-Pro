import type { Page } from "@playwright/test";

import { expect, test } from "./record";
import { addItem, addTable, clockIn, createBrand, dialog, hydrated, quickAdd, seatAtA1, setUpCounter } from "./support";

const UPLOADS = "**/pos/offline/records";

// 櫃台的平板是離線收銀機，資料也已經存好。
async function prepareRegister(page: Page, prefix: string) {
  const brand = await createBrand(page, prefix);
  await addItem(page, brand, "牛肉麵", "180");
  await addTable(page, brand);
  await addTable(page, brand, "A2");
  await setUpCounter(page, brand);
  await dialog(page, "設為離線收銀機：櫃台", {});
  await clockIn(page);
  return brand;
}

// 等這台把現在的內容存好，再切斷網路。
async function goOffline(page: Page) {
  await expect
    .poll(async () => {
      await page.goto("/pos/offline");
      await expect(page.getByRole("heading", { name: "現在連得上，不需要離線收銀" })).toBeVisible();
      return page.getByText("這台已經準備好了").isVisible();
    }, { timeout: 30_000 })
    .toBe(true);
  await page.goto("/pos/floor");
  await page.context().setOffline(true);
  await page.reload();
  await choose(page);
}

async function choose(page: Page) {
  const me = page.getByRole("button", { name: "小陳" });
  await hydrated(me);
  await me.click();
}

async function orderNoodles(page: Page, count: number) {
  for (let i = 0; i < count; i++) {
    await quickAdd(page, "牛肉麵");
  }
  await page.getByRole("button", { name: /送出訂單/ }).click();
  await expect(page.getByRole("heading", { name: "請告訴廚房" })).toBeVisible();
  await expect(page.getByText(`牛肉麵 × ${count}`)).toBeVisible();
}

async function takeCash(page: Page, received: string) {
  await page.getByRole("button", { name: "收現金" }).click();
  await page.getByRole("dialog").getByLabel("收到的金額").fill(received);
  await page.getByRole("dialog").getByRole("button", { name: /確認收到/ }).click();
}

test("斷網時點餐、收現金，恢復後自己補上而且不會重複", async ({ page }) => {
  await test.step("Given 離線收銀機準備好了，A1 斷網前已經點了一碗", async () => {
    await prepareRegister(page, "e2e-offline-sales");
    await seatAtA1(page);
    await page.getByRole("link", { name: "點餐", exact: true }).click();
    await quickAdd(page, "牛肉麵");
    await page.getByRole("button", { name: /送出訂單/ }).click();
    await expect(page.getByText("合計 $180")).toBeVisible();
  });

  await test.step("When 斷網後選自己的名字，Then 看得到每一桌", async () => {
    await goOffline(page);
    await expect(page.getByRole("button", { name: /A1.*180/ })).toBeVisible();
    await expect(page.getByRole("button", { name: /A2.*空桌/ })).toBeVisible();
  });

  await test.step("When 替 A2 的現場客入座並點兩碗，Then 顯示給廚房看的單子", async () => {
    await page.getByRole("button", { name: /A2.*空桌/ }).click();
    await page.getByRole("button", { name: "入座並點餐" }).click();
    await orderNoodles(page, 2);
  });

  await test.step("When 客人給的錢不夠，Then 不能按確認收款", async () => {
    await page.getByRole("button", { name: "廚房知道了" }).click();
    await takeCash(page, "300");
    await expect(page.getByRole("dialog")).toBeVisible();
    await expect(page.getByText("已結帳")).toBeHidden();
  });

  await test.step("When 收 $500，Then 找 $140，桌子變成已結帳", async () => {
    await page.getByRole("dialog").getByLabel("收到的金額").fill("500");
    await page.getByRole("dialog").getByRole("button", { name: /確認收到/ }).click();
    await expect(page.getByRole("dialog")).toBeHidden();
    await expect(page.getByText("找零 $140")).toBeVisible();
    await expect(page.getByText("已結帳")).toBeVisible();
    await expect(page.getByRole("button", { name: /^取消/ })).toBeHidden(); // 收錢之後不能再取消
  });

  await test.step("Given A1 離線加點兩碗、取消點錯的一碗，Then 金額是斷網前後的合計", async () => {
    await page.getByRole("button", { name: "回到桌位" }).click();
    await page.getByRole("button", { name: /A1.*180/ }).click();
    await page.getByRole("button", { name: "點餐", exact: true }).click();
    await orderNoodles(page, 2);
    await page.getByRole("button", { name: "廚房知道了" }).click();
    await expect(page.getByText("合計 $540")).toBeVisible();
    await dialog(page, "取消：牛肉麵", { quantity: "1" });
    await expect(page.getByText("合計 $360")).toBeVisible();
  });

  await test.step("When 平板存不進去，Then 說明沒有成立，不會當成已經收錢", async () => {
    await page.evaluate(() => {
      const add = IDBObjectStore.prototype.add;
      IDBObjectStore.prototype.add = function () {
        IDBObjectStore.prototype.add = add;
        throw new DOMException("空間滿了", "QuotaExceededError");
      };
    });
    await takeCash(page, "400");
    await expect(page.getByText("沒有存到這台裝置")).toBeVisible();
    await expect(page.getByText("已結帳")).toBeHidden();
  });

  await test.step("When 再試一次並重新整理，Then 收過的錢還在", async () => {
    await page.getByRole("dialog").getByRole("button", { name: /確認收到/ }).click();
    await expect(page.getByRole("dialog")).toBeHidden(); // 找零在對話框裡就看得到，關閉才是存好了
    await expect(page.getByText("找零 $40")).toBeVisible();
    await page.reload();
    await choose(page);
    await expect(page.getByRole("button", { name: /A1.*360.*已結帳/ })).toBeVisible();
    await expect(page.getByRole("button", { name: /A2.*360.*已結帳/ })).toBeVisible();
  });

  await test.step("When 另一個分頁做了一張外帶，Then 兩邊看到相同的內容", async () => {
    const other = await page.context().newPage();
    await other.goto("/pos/offline");
    await choose(other);
    await other.getByRole("button", { name: "新增外帶" }).click();
    await other.getByLabel("取餐稱呼").fill("林小姐");
    await orderNoodles(other, 1);
    await other.getByRole("button", { name: "廚房知道了" }).click();
    await takeCash(other, "180");
    await expect(page.getByRole("button", { name: /林小姐.*180.*已結帳/ })).toBeVisible();
    await other.close();
  });

  await test.step("When 恢復時第一筆的回應又斷了，Then 會重送，不用店員處理", async () => {
    let lost = false;
    await page.route(UPLOADS, async (route) => {
      if (lost) {
        return route.continue();
      }
      lost = true;
      await route.fetch(); // 伺服器收到了，只是平板不知道
      await route.abort();
    });
    await page.context().setOffline(false);
    await expect(page.getByText("已經恢復連線。")).toBeVisible({ timeout: 40_000 });
    expect(lost).toBe(true);
  });

  await test.step("Then 平常的畫面有離線時收的三筆，沒有重複", async () => {
    await page.getByRole("link", { name: "回到平常的畫面" }).click();
    await expect(page.getByRole("link", { name: "入座", exact: true })).toBeVisible();
    await page.goto("/pos/bills");
    await expect(page.getByText("$360")).toHaveCount(2);
    await expect(page.getByText("林小姐")).toBeVisible();
  });
});

test("離線收了錢，裝置卻被撤銷時，寫出內容讓店長補登", async ({ page }) => {
  const brand = await test.step("Given 離線時收了一筆外帶", async () => {
    const brand = await prepareRegister(page, "e2e-offline-revoked");
    await goOffline(page);
    await page.getByRole("button", { name: "新增外帶" }).click();
    await page.getByLabel("取餐稱呼").fill("林小姐");
    await orderNoodles(page, 1);
    await page.getByRole("button", { name: "廚房知道了" }).click();
    await takeCash(page, "200");
    await expect(page.getByRole("dialog")).toBeHidden(); // 找零在對話框裡就看得到，關閉才是存好了
    await expect(page.getByText("找零 $20")).toBeVisible();
    return brand;
  });

  await test.step("When 還沒傳上去，店長就撤銷了這台", async () => {
    await page.route(UPLOADS, (route) => route.abort());
    await page.context().setOffline(false);
    await page.goto(`/${brand}/main/team`);
    await dialog(page, "撤銷：櫃台", {});
    await page.unroute(UPLOADS);
  });

  await test.step("Then 說明傳不上去，並列出點了什麼、收了多少", async () => {
    await page.goto("/pos");
    await page.getByRole("link", { name: "看內容並補登" }).click();
    await expect(page.getByText("這台裝置被撤銷了")).toBeVisible();
    await expect(page.getByText("這台不是離線收銀機")).toBeVisible();
    await expect(page.getByText(/林小姐.*點了 牛肉麵 × 1.*小陳/)).toBeVisible();
    await expect(page.getByText(/林小姐.*收現金 \$180.*小陳/)).toBeVisible();
  });

  await test.step("When 補登完一筆一筆移除，Then 清單清空，這台不再留著資料", async () => {
    await page.getByRole("button", { name: "已經補登" }).first().click();
    await page.getByRole("dialog").locator("button[type=submit]").click();
    await expect(page.getByRole("dialog")).toBeHidden();
    await dialog(page, "已經補登", {});
    await expect(page.getByText("這台裝置被撤銷了")).toBeHidden();
  });
});
