import { readFile } from "node:fs/promises";

import { expect, test } from "./record";
import {
  addItem,
  addTable,
  addToCart,
  clockIn,
  createBrand,
  dialog,
  fill,
  hydrated,
  seatAtA1,
  setUpCounter,
} from "./support";

// 從出餐到打烊對帳：售完、上菜、刷卡、離席，最後發現付款方式記錯。
test("店員出餐、收款，打烊時把記錯的付款方式改正", async ({ page, browser }) => {
  const manager = { employeeNumber: "1", pin: "274913" };
  const { brand, orderUrl } = await test.step("Given 客人已經入座", async () => {
    const brand = await createBrand(page, "e2e-close");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await dialog(page, "設定員工編號與 PIN", manager);
    await clockIn(page);
    return { brand, orderUrl: await seatAtA1(page) };
  });
  const visit = page.url();
  const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();

  await test.step("When 店員標記售完，Then 顧客不能點；恢復供應後可以點", async () => {
    await page.goto("/pos/menu");
    const availability = page.getByLabel("「牛肉麵」的供應狀態");
    await hydrated(availability);
    await availability.selectOption("售完");
    await expect(availability).toHaveAttribute("aria-busy", "false");
    await guest.goto(orderUrl);
    await expect(guest.getByRole("button", { name: /牛肉麵.*售完/ })).toBeDisabled();

    await availability.selectOption("供應中");
    await expect(availability).toHaveAttribute("aria-busy", "false");
    await guest.reload();
    await addToCart(guest, "牛肉麵");
  });

  await test.step("When 店家改價，Then 顧客不用重新整理，就看到新的金額與原本的價格", async () => {
    await page.goto(`/${brand}/menu`);
    await page.getByRole("link", { name: "牛肉麵" }).click();
    await fill(page.locator("main:visible"), { price: "200" });
    await page.getByRole("button", { name: "儲存" }).click();

    const cart = guest.getByRole("region", { name: "購物車" });
    await expect(cart.getByRole("button", { name: /送出訂單.*200/ })).toBeVisible({ timeout: 30_000 });
    await expect(cart.getByText("有餐點剛剛改了價格")).toBeVisible();
    await expect(cart.getByText(/原本一份.*180/)).toBeVisible();
  });

  await test.step("When 店裡的網路斷線又恢復，Then 訂單只成立一張，待出餐自己更新", async () => {
    // 廚房的平板打開頁面後，即時更新一直連不上，直到訂單成立。
    const live = /\/pos\/live$/;
    await page.route(live, (route) => route.abort());
    await page.goto("/pos/orders");
    await expect(page.getByText("目前沒有要出的餐點")).toBeVisible();

    const submit = guest.getByRole("button", { name: /送出訂單/ });
    await guest.context().setOffline(true);
    await submit.click();
    await expect(guest.getByText("沒有收到回應")).toBeVisible();
    await guest.context().setOffline(false);
    await submit.click();
    await expect(guest.getByRole("status").filter({ hasText: "訂單已送出" })).toBeVisible();

    await page.unroute(live);
    await expect(page.getByRole("button", { name: "牛肉麵 上菜" })).toBeVisible();
    await page.goto(visit);
  });

  await test.step("When 還沒上菜就要讓客人離席，Then 提醒還有幾份沒上", async () => {
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByText("信用卡", { exact: true }).click();
    await page.getByRole("button", { name: /確認收到.*200/ }).click();
    await page.getByRole("button", { name: "離席", exact: true }).click();
    await expect(page.getByText("還有 1 份沒上")).toBeVisible();
    await page.keyboard.press("Escape");
  });

  await test.step("When 在待出餐按上菜，Then 訂單離開清單", async () => {
    await page.goto("/pos/orders");
    const serve = page.getByRole("button", { name: "牛肉麵 上菜" });
    await hydrated(serve);
    await serve.click();
    await expect(page.getByText("目前沒有要出的餐點")).toBeVisible();
  });

  await test.step("When 客人離席，Then 桌子空出來", async () => {
    await page.goto("/pos/floor");
    await page.getByRole("link", { name: /A1.*已結帳/ }).first().click();
    await dialog(page, "離席", {});
    await expect(page.getByText("目前沒有客人")).toBeVisible();
  });

  await test.step("When 打烊時店長核准作廢刷卡的帳單，Then 不計入實收", async () => {
    await page.goto("/pos/bills");
    await expect(page.getByText("實收 $200")).toBeVisible();
    await expect(page.getByText("信用卡 $200")).toBeVisible();
    const voidBill = page.getByRole("button", { name: /^作廢/ });
    await hydrated(voidBill);
    await voidBill.click();
    const box = page.getByRole("dialog");
    await fill(box, manager);
    await box.getByRole("button", { name: "作廢" }).click();
    await expect(page.getByText("已作廢")).toBeVisible();
    await expect(page.getByText("實收 $0")).toBeVisible();
  });

  await test.step("When 改用現金重新結帳，Then 當天的實收記在現金", async () => {
    await page.getByRole("link", { name: "A1" }).click();
    await expect(page.getByText("已離席")).toBeVisible();
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    await page.getByRole("button", { name: /確認收到.*200/ }).click();
    await expect(page.getByText("已結帳", { exact: true }).filter({ visible: true })).toBeVisible();
    await page.goto("/pos/bills");
    await expect(page.getByText("實收 $200")).toBeVisible();
    await expect(page.getByText("現金 $200")).toBeVisible();
  });

  await test.step("Then 店長在後台的總覽看到今天的營業額與熱銷餐點，作廢的那張不算", async () => {
    await page.goto(`/${brand}/main`);
    const sales = page.getByRole("region", { name: "營業額", exact: true });
    await expect(sales.getByRole("definition").filter({ hasText: "$200" }).first()).toBeVisible();
    await expect(sales.getByRole("listitem").filter({ hasText: "牛肉麵" })).toContainText("1 份");
    await expect(sales.getByRole("listitem").filter({ hasText: "現金" })).toContainText("100%");
    await expect(sales.getByText("信用卡")).toBeHidden();

    await sales.getByRole("link", { name: "今天" }).click();
    await expect(sales.getByRole("link", { name: "今天" })).toHaveAttribute("aria-current", "page");
    await expect(sales.getByRole("definition").filter({ hasText: "$200" }).first()).toBeVisible();
  });
  await test.step("When 店長下載帳單明細，Then 作廢的標示出來，其餘加起來等於營業額", async () => {
    const box = page.locator("#export");
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      box.getByRole("button", { name: "下載 CSV" }).click(),
    ]);
    expect(download.suggestedFilename()).toMatch(new RegExp(`^${brand}-main-\\d{4}-\\d\\d-01-.*\\.csv$`));
    const csv = await readFile(await download.path(), "utf8");
    expect(csv.startsWith("\ufeff門市,營業日,")).toBe(true);
    const rows = csv.trim().split("\r\n").slice(1);
    expect(rows).toHaveLength(2);
    expect(rows[0]).toMatch(/,內用 A1,.*,200,信用卡,.*,作廢,$/);
    expect(rows[1]).toMatch(/,內用 A1,.*,200,現金,.*,$/);
  });

  await test.step("When 選超過 92 天，Then 留在原本的頁面說明原因，選好的日期還在", async () => {
    const box = page.locator("#export");
    await box.getByLabel("從").fill("2026-01-01");
    await box.getByRole("button", { name: "下載 CSV" }).click();
    await expect(box.getByRole("alert")).toContainText("一次最多下載 92 天");
    await expect(box.getByLabel("從")).toHaveValue("2026-01-01");
  });

  await test.step("When 改成可以下載的範圍，Then 下載成功，不再顯示錯誤", async () => {
    const box = page.locator("#export");
    const from = box.getByLabel("從");
    await hydrated(from);
    await from.fill(await box.getByLabel("到").inputValue());
    await Promise.all([page.waitForEvent("download"), box.getByRole("button", { name: "下載 CSV" }).click()]);
    await expect(box.getByRole("alert")).toBeHidden();
  });
});
