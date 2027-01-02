import { expect, test } from "./record";
import { addTable, createBrand, fill, hydrated, openEveryDay } from "./support";

test("店長把桌子留給現場，顧客線上訂不到，店員仍然可以代訂", async ({ page, browser }) => {
  const brand = await test.step("Given 門市每天營業，A1、A2 都開放線上訂位", async () => {
    const brand = await createBrand(page, "e2e-walkin");
    await openEveryDay(page, brand);
    await addTable(page, brand, "A1");
    await addTable(page, brand, "A2");
    await expect(page.getByText("線上訂位開放 8 個座位，全部共 8 個")).toBeVisible();
    return brand;
  });
  const plan = page.getByRole("group", { name: "座位圖" });
  const online = page.getByRole("checkbox", { name: "開放線上訂位" });
  const date = inTwoDays();
  const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
  const bookingUrl = (party: number) => {
    const url = new URL(`/main/book?party=${party}&date=${date}`, page.url());
    url.hostname = url.hostname.replace(/^app\./, `${brand}.`);
    return url.href;
  };

  await test.step("When 把 A2 留給現場，Then 座位圖標示出來，重新整理後還在", async () => {
    await plan.getByRole("button", { name: /^A2/ }).click();
    await online.click();
    await expect(page.getByText("線上訂位開放 4 個座位，全部共 8 個")).toBeVisible();
    await page.getByRole("button", { name: "儲存" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
    await page.reload();
    await expect(plan.getByRole("button", { name: /^A2.*留給現場/ })).toBeVisible();
    await expect(plan.getByRole("button", { name: /^A1.*留給現場/ })).toBeHidden();
  });

  await test.step("Then 顧客可以訂 4 位，6 位要聯絡門市", async () => {
    await guest.goto(bookingUrl(4));
    await expect(guest.getByRole("radio", { name: "18:00" })).toBeEnabled();
    await guest.goto(bookingUrl(6));
    await expect(guest.getByText(/沒有可以線上訂位的時段.*直接聯絡門市/)).toBeVisible();
  });

  await test.step("When 連 A1 也留給現場，Then 提醒顧客沒辦法線上訂位，但可以儲存", async () => {
    const a1 = plan.getByRole("button", { name: /^A1/ });
    await hydrated(a1);
    await a1.click();
    await online.click();
    await expect(page.getByText("全部的桌子都留給現場")).toBeVisible();
    await page.getByRole("button", { name: "儲存" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
    await guest.goto(bookingUrl(2));
    await expect(guest.getByText(/沒有可以線上訂位的時段/)).toBeVisible();
  });

  await test.step("When 店員代訂時選標示「留給現場」的 A2，Then 訂位成立", async () => {
    await page.goto(`/${brand}/main/reservations?date=${date}`);
    const add = page.getByRole("button", { name: "新增訂位" });
    await hydrated(add);
    await add.click();
    const a2 = page.getByRole("button", { name: /^A2.*留給現場/ });
    await a2.click();
    await expect(page.getByText("A2（共 4 個座位）")).toBeVisible();
  });

  await test.step("Then 送出後看得到這筆訂位", async () => {
    await fill(page.locator("main"), { name: "林先生", phone: "0987654321" });
    await page.getByRole("button", { name: "新增訂位" }).click();
    await expect(page.getByRole("heading", { name: "林先生，2 位" })).toBeVisible();
  });
});

function inTwoDays() {
  const date = new Date(Date.now() + 2 * 24 * 60 * 60 * 1000);
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Taipei" }).format(date);
}
