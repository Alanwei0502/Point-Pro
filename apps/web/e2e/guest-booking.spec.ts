import { type APIRequestContext, expect, type Page, test } from "@playwright/test";

import { createBrand, fill, hydrated, openEveryDay } from "./support";

const MAIL_URL = process.env.E2E_MAIL_URL ?? "http://localhost:8025";

// 顧客從訂位、收信到取消。線上訂位限制每個 IP 每小時 10 次，這個測試每次會用掉 2 次。
test("顧客訂到最後一張桌子，其他人訂不到，取消後又可以訂", async ({ page, browser, request }) => {
  const brand = await test.step("Given 門市每天營業，只有一張桌子", async () => {
    const brand = await createBrand(page, "e2e-book");
    await openEveryDay(page, brand);
    await page.goto(`/${brand}/main/floor-plan`);
    const addTable = page.getByRole("button", { name: "加入桌子" });
    await hydrated(addTable);
    await addTable.click();
    await page.getByRole("button", { name: "儲存" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
    return brand;
  });

  const [guest, other] = await Promise.all(
    [0, 1].map(async () => (await browser.newContext({ locale: "zh-TW" })).newPage()),
  );
  const bookingUrl = new URL(`/main/book?party=2&date=${inTwoDays()}`, page.url());
  bookingUrl.hostname = bookingUrl.hostname.replace(/^app\./, `${brand}.`);
  const email = `${brand}-guest@example.com`;

  await test.step("Given 兩位顧客同時打開訂位頁，18:00 都還可以訂", async () => {
    for (const customer of [guest, other]) {
      await customer.goto(bookingUrl.href);
      await expect(slot(customer)).toBeEnabled();
    }
  });

  await test.step("When 第一位訂 18:00，Then 看到已預訂", async () => {
    await book(guest, "王小明", email);
    await expect(guest.getByText("已預訂")).toBeVisible();
    await expect(guest.getByText("王小明")).toBeVisible();
    await expect(guest.getByText("2 位")).toBeVisible();
  });

  await test.step("When 第二位送出同一個時段，Then 客滿，而且不能再選", async () => {
    await book(other, "林小華", `${brand}-other@example.com`);
    await expect(other.getByText("這個時段剛剛客滿了")).toBeVisible();
    await expect(slot(other)).toBeDisabled();
  });

  await test.step("When 用確認信的連結取消，Then 變成已取消", async () => {
    await guest.goto(await linkInMail(request, email));
    const cancel = guest.getByRole("button", { name: "取消訂位" });
    await hydrated(cancel);
    await cancel.click();
    await guest.getByRole("dialog").getByRole("button", { name: "取消訂位" }).click();
    await expect(guest.getByText("已取消")).toBeVisible();
    await expect(guest.getByRole("button", { name: "取消訂位" })).toBeHidden();
  });

  await test.step("Then 18:00 又可以訂", async () => {
    await other.reload();
    await expect(slot(other)).toBeEnabled();
  });
});

const slot = (page: Page) => page.getByRole("radio", { name: "18:00" });

async function book(page: Page, name: string, email: string) {
  // 選項本身看不見，點的是時間的文字。
  await page.getByText("18:00", { exact: true }).click();
  await fill(page.locator("main"), { name, phone: "0912345678", email });
  await page.getByRole("button", { name: "確認訂位" }).click();
}

// 後天：不管幾點執行，18:00 都還沒過。
function inTwoDays() {
  const date = new Date(Date.now() + 2 * 24 * 60 * 60 * 1000);
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Taipei" }).format(date);
}

// 從 Mailpit（本機收信的服務）讀出寄給 email 的信，回傳信裡的連結。
async function linkInMail(request: APIRequestContext, email: string) {
  let link: string | undefined;
  await expect(async () => {
    const found = await request.get(`${MAIL_URL}/api/v1/search`, { params: { query: `to:${email}` } });
    const { messages } = await found.json();
    expect(messages).toHaveLength(1);
    const mail = await request.get(`${MAIL_URL}/api/v1/message/${messages[0].ID}`);
    link = (await mail.json()).Text.match(/https?:\/\/\S+/)?.[0];
    expect(link).toBeTruthy();
  }).toPass({ timeout: 15_000 });
  return link!;
}
