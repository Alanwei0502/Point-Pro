import { type Page } from "@playwright/test";

import { expect, test } from "./record";
import { addTable, createBrand, fill, hydrated, openEveryDay } from "./support";

test("店長把一張桌子留給現場，顧客線上訂不到，店員還可以代訂", async ({ page, browser }) => {
  const brand = await test.step("Given 門市每天營業，有 A1 與 A2", async () => {
    const brand = await createBrand(page, "e2e-online");
    await openEveryDay(page, brand);
    await addTable(page, brand, "A1");
    await addTable(page, brand, "A2");
    await expect(page.getByText("線上訂位開放 8／8 個座位")).toBeVisible();
    return brand;
  });
  const date = inTwoDays();
  const bookingUrl = new URL(`/main/book?party=2&date=${date}`, page.url());
  bookingUrl.hostname = bookingUrl.hostname.replace(/^app\./, `${brand}.`);

  await test.step("When 店長把 A2 留給現場，Then 座位圖標示出來，重新打開還在", async () => {
    await keepForWalkIns(page, "A2");
    await expect(page.getByText("線上訂位開放 4／8 個座位")).toBeVisible();
    await save(page);
    await page.reload();
    await expect(table(page, "A2")).toContainText("留給現場");
    await expect(table(page, "A1")).not.toContainText("留給現場");
  });

  const [guest, other] = await Promise.all(
    [0, 1].map(async () => (await browser.newContext({ locale: "zh-TW" })).newPage()),
  );
  await test.step("Given 兩位顧客都看到 18:00 可以訂", async () => {
    for (const customer of [guest, other]) {
      await customer.goto(bookingUrl.href);
      await expect(slot(customer)).toBeEnabled();
    }
  });

  await test.step("When 第一位訂到 A1，Then 第二位看到客滿，可以改聯絡門市", async () => {
    await book(guest, "王小明", `${brand}-guest@example.com`);
    await expect(guest.getByText("已預訂")).toBeVisible();
    await book(other, "林小華", `${brand}-other@example.com`);
    await expect(other.getByText("這個時段剛剛客滿了")).toBeVisible();
    await expect(slot(other)).toBeDisabled();
    await expect(other.getByText("也可以直接聯絡門市")).toBeVisible();
  });

  await test.step("When 店員打開同一個時段代訂，Then 座位圖標示 A2 留給現場", async () => {
    await page.goto(`/${brand}/main/reservations?date=${date}`);
    const time = page.getByRole("group", { name: "時間" }).getByRole("button", { name: /^18:00/ });
    await hydrated(time);
    await time.click();
    await page.getByRole("button", { name: "新增訂位" }).click();
    await expect(table(page, "A2")).toContainText("留給現場");
    await expect(table(page, "A1")).toBeDisabled();
  });

  await test.step("When 店員沒有選桌子就送出，Then 得到 A2", async () => {
    await fill(page.locator("main"), { name: "陳先生", phone: "0922333444" });
    await page.locator("form").getByRole("button", { name: "新增訂位" }).click();
    await expect(page.getByRole("heading", { name: "陳先生，2 位" })).toBeVisible();
    await expect(table(page, "A2")).toContainText("陳先生");
  });

  await test.step("When 店長把 A1 也留給現場，Then 提醒線上訂不到，仍然可以儲存", async () => {
    await page.goto(`/${brand}/main/floor-plan`);
    await keepForWalkIns(page, "A1");
    await expect(page.getByText("沒有桌子開放線上訂位")).toBeVisible();
    await save(page);
  });

  await test.step("Then 顧客隔天的時段也全部客滿", async () => {
    await other.goto(bookingUrl.href.replace(date, inTwoDays(1)));
    await expect(other.getByText("這一天沒有可以訂位的時段")).toBeVisible();
    await expect(other.getByText("也可以直接聯絡門市")).toBeVisible();
  });
});

const table = (page: Page, name: string) => page.getByRole("button", { name: new RegExp(`^${name}`) });
const slot = (page: Page) => page.getByRole("radio", { name: "18:00" });

async function keepForWalkIns(page: Page, name: string) {
  await hydrated(table(page, name));
  await table(page, name).click();
  await page.getByRole("checkbox", { name: "開放線上訂位" }).uncheck();
  await expect(table(page, name)).toContainText("留給現場");
}

async function save(page: Page) {
  await page.getByRole("button", { name: "儲存" }).click();
  await expect(page.getByText("已儲存")).toBeVisible();
}

async function book(page: Page, name: string, email: string) {
  await page.getByText("18:00", { exact: true }).click();
  await fill(page.locator("main"), { name, phone: "0912345678", email });
  await page.getByRole("button", { name: "確認訂位" }).click();
}

function inTwoDays(more = 0) {
  const date = new Date(Date.now() + (2 + more) * 24 * 60 * 60 * 1000);
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Taipei" }).format(date);
}
