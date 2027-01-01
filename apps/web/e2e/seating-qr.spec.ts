import { expect, test } from "@playwright/test";

import { addItem, addTable, clockIn, createBrand, fill, hydrated, seatAtA1, setUpCounter } from "./support";

// 模擬的出單機（apps/api/internal/devprinter）。
const PRINTER_URL = process.env.E2E_PRINTER_URL ?? "http://localhost:8093";

test("入座時自動印點餐 QR code，可以補印，螢幕上的照常能用", async ({ page, context }) => {
  const machine = await context.newPage();
  const printed = (pages: number) => expect(machine.locator("body")).toContainText(`印了 ${pages} 張`);

  await test.step("Given 店長選了出單機，並開啟入座時自動印", async () => {
    const brand = await createBrand(page, "e2e-seat-qr");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);

    await page.goto(`/${brand}/main/settings`);
    await page.getByRole("button", { name: "新增出單機" }).click();
    const box = page.getByRole("dialog");
    await fill(box, { name: "櫃台機" });
    await box.getByRole("button", { name: "新增出單機" }).click();
    const address = await box.getByLabel("出單機的網址").inputValue();
    await page.keyboard.press("Escape");
    await machine.goto(PRINTER_URL);
    await machine.getByLabel("出單機的網址").fill(address);
    await machine.getByRole("button", { name: "連線" }).click();

    const auto = page.getByLabel("入座時自動印一張");
    await hydrated(auto);
    await auto.check();
    await page.getByRole("button", { name: "儲存櫃台設定" }).click();
    await expect(page.getByRole("alert").filter({ hasText: "還沒有選擇印點餐 QR code 的出單機" })).toBeVisible();
    await page.getByLabel("點餐 QR code").selectOption("櫃台機");
    await auto.check();
    await page.getByRole("button", { name: "儲存櫃台設定" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
  });

  await test.step("When 客人入座，Then 印出一張", async () => {
    await clockIn(page);
    await seatAtA1(page);
    await printed(1);
  });

  await test.step("When 晚到的朋友也要，Then 可以再印一張，螢幕上的也能用", async () => {
    await page.getByRole("button", { name: "列印 QR code" }).click();
    await expect(page.getByText("已送出")).toBeVisible();
    await printed(2);
    await page.getByRole("button", { name: "點餐 QR code" }).click();
    await expect(page.getByRole("dialog").getByRole("link")).toBeVisible();
    await page.keyboard.press("Escape");
  });

  await test.step("When 離席，Then 不能再印", async () => {
    const visit = page.url();
    await page.getByRole("button", { name: "離席" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "離席" }).click();
    await page.waitForURL("**/pos/floor");
    await page.goto(visit);
    await expect(page.getByText("已離席")).toBeVisible();
    await expect(page.getByRole("button", { name: "列印 QR code" })).toHaveCount(0);
  });
});
