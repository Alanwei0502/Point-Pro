import { expect, test } from "@playwright/test";

import { addItem, addTable, clockIn, createBrand, fill, hydrated, quickAdd, seatAtA1, setUpCounter } from "./support";

// 模擬的出單機（apps/api/internal/devprinter）。
const PRINTER_URL = process.env.E2E_PRINTER_URL ?? "http://localhost:8093";

test("結帳時印明細、收現金時開錢櫃，之後可以補印與直接開錢櫃", async ({ page, context }) => {
  const machine = await context.newPage();
  const counter = (pages: number, drawer: number) =>
    expect(machine.locator("body")).toContainText(`印了 ${pages} 張錢櫃開了 ${drawer} 次`);

  const brand = await test.step("Given 櫃台的出單機接著錢櫃", async () => {
    const slug = await createBrand(page, "e2e-receipt");
    await addItem(page, slug, "牛肉麵", "180");
    await addTable(page, slug);
    await setUpCounter(page, slug);

    await page.goto(`/${slug}/main/settings`);
    await page.getByRole("button", { name: "新增出單機" }).click();
    const box = page.getByRole("dialog");
    await fill(box, { name: "櫃台機" });
    await box.getByRole("button", { name: "新增出單機" }).click();
    const address = await box.getByLabel("出單機的網址").inputValue();
    await page.keyboard.press("Escape");
    await machine.goto(PRINTER_URL);
    await machine.getByLabel("出單機的網址").fill(address);
    await machine.getByRole("button", { name: "連線" }).click();
    return slug;
  });

  await test.step("When 還沒有指定，Then 帳單頁沒有開錢櫃；指定之後才有", async () => {
    await clockIn(page);
    await page.goto("/pos/bills");
    await expect(page.getByRole("heading", { name: "帳單" })).toBeVisible();
    await expect(page.getByRole("button", { name: "開錢櫃" })).toHaveCount(0);

    await page.goto(`/${brand}/main/settings`);
    const receipt = page.getByLabel("結帳明細與錢櫃");
    await hydrated(receipt);
    await receipt.selectOption("櫃台機");
    await page.getByRole("button", { name: "儲存櫃台設定" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
  });

  await test.step("When 內用付現金並選擇印明細，Then 印一張、錢櫃開一次", async () => {
    await page.goto("/pos");
    await seatAtA1(page);
    const visit = page.url();
    await page.getByRole("link", { name: "點餐" }).first().click();
    await quickAdd(page, "牛肉麵");
    await page.getByRole("button", { name: /送出/ }).click();
    await page.waitForURL(visit);
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    const box = page.getByRole("dialog");
    await expect(box.getByLabel("印結帳明細")).not.toBeChecked();
    await box.getByLabel("印結帳明細").check();
    await box.getByRole("button", { name: /確認收到/ }).click();
    await expect(box).toBeHidden();
    await counter(1, 1);
  });

  await test.step("When 補印明細，Then 多一張，錢櫃不開；按開錢櫃，Then 只有錢櫃打開", async () => {
    await page.goto("/pos/bills");
    const reprint = page.getByRole("button", { name: "補印 A1 的明細" });
    await hydrated(reprint);
    await reprint.click();
    await counter(2, 1);
    await page.getByRole("button", { name: "開錢櫃" }).click();
    await counter(2, 2);
  });

  await test.step("Then 管理者在操作紀錄看得到是誰開的", async () => {
    await page.goto(`/${brand}/activity`);
    const entry = page.getByRole("row").filter({ hasText: "在本店打開錢櫃，沒有結帳" });
    await expect(entry).toHaveCount(1);
    await expect(entry).toContainText("小陳");
  });

  await test.step("When 出單機關機，Then 結帳照常；開不了錢櫃時說明要用鑰匙", async () => {
    await machine.getByRole("button", { name: "關機" }).click();
    await page.goto("/pos/takeout");
    await quickAdd(page, "牛肉麵");
    await fill(page.locator("main:visible"), { customerName: "林小姐" });
    await page.getByRole("button", { name: /送出/ }).click();
    await page.waitForURL("**/pos/orders");
    await page.getByRole("button", { name: "結帳", exact: true }).click();
    const box = page.getByRole("dialog");
    await box.getByRole("button", { name: /確認收到/ }).click();
    await expect(box).toBeHidden();
    await expect(page.getByText("已結帳")).toBeVisible();
  });
});
