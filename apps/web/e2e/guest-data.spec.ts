import { expect, test } from "./record";
import { addTable, createBrand, fill, hydrated, openEveryDay } from "./support";

// 顧客打電話給店家，要求刪除自己的資料。線上訂位限制每個 IP 每小時 10 次，這個測試會用掉 1 次。
test("管理者依顧客的要求，用電話找出個資並刪除", async ({ page, browser }) => {
  const brand = await test.step("Given 門市每天營業，有一張桌子", async () => {
    const brand = await createBrand(page, "e2e-guest-data");
    await openEveryDay(page, brand);
    await addTable(page, brand);
    return brand;
  });
  const date = inTwoDays();
  const phone = page.getByLabel("電話");
  const erase = page.getByRole("button", { name: "刪除這位顧客的資料" });
  const search = async (value: string) => {
    await hydrated(phone);
    await phone.fill(value);
    await page.getByRole("button", { name: "搜尋" }).click();
  };

  await test.step("Given 顧客訂了後天的位子，訂位頁說明資料的用途與如何提早刪除", async () => {
    const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
    const url = new URL(`/main/book?party=2&date=${date}`, page.url());
    url.hostname = url.hostname.replace(/^app\./, `${brand}.`);
    await guest.goto(url.href);
    await expect(guest.getByText("想提早刪除請聯絡店家")).toBeVisible();
    await guest.getByText("18:00", { exact: true }).click();
    await fill(guest.locator("main"), {
      name: "王小明",
      phone: "0912345678",
      email: `${brand}-guest@example.com`,
      note: "對花生過敏",
    });
    await guest.getByRole("button", { name: "確認訂位" }).click();
    await expect(guest.getByText("已預訂")).toBeVisible();
  });

  await test.step("When 管理者用不同的寫法搜尋，Then 看到留下的資料，但訂位還沒結束所以不能刪除", async () => {
    await page.goto(`/${brand}`);
    await page.getByRole("link", { name: "顧客資料" }).click();
    await search("+886 912-345-678");
    const row = page.getByRole("row", { name: /王小明/ });
    await expect(row).toContainText("0912345678");
    await expect(row).toContainText(`${brand}-guest@example.com`);
    await expect(row).toContainText("對花生過敏");
    await expect(row).toContainText("進行中");
    await expect(page.getByText("要先取消或完成才能刪除")).toBeVisible();
    await expect(erase).toBeHidden();
  });

  await test.step("When 取消那筆訂位之後刪除，Then 說明刪除了幾筆", async () => {
    await page.goto(`/${brand}/main/reservations?date=${date}`);
    // 座位圖上也有這筆訂位，這裡點清單上的。
    const booking = page.getByRole("button", { name: /王小明，2 位/ });
    await hydrated(booking);
    await booking.click();
    await page.getByRole("button", { name: "取消訂位" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "取消訂位" }).click();
    await expect(page.getByRole("dialog")).toBeHidden();

    await page.goto(`/${brand}/guest-data`);
    await search("0912345678");
    await erase.click();
    const confirm = page.getByRole("dialog");
    await expect(confirm.getByText("無法復原")).toBeVisible();
    await confirm.getByRole("button", { name: "刪除這位顧客的資料" }).click();
    await expect(page.getByText("已刪除 1 筆資料。")).toBeVisible();
    await expect(page.getByText("王小明")).toBeHidden();
  });

  await test.step("Then 再搜尋一次就找不到了", async () => {
    await search("0912345678");
    await expect(page.getByText("沒有這支電話的資料。")).toBeVisible();
  });

  await test.step("Then 操作紀錄只有筆數，沒有姓名與電話", async () => {
    await page.goto(`/${brand}/activity`);
    await expect(page.getByText("依顧客要求刪除個資：訂位 1 筆、線上外帶 0 筆")).toBeVisible();
    await expect(page.locator("main")).not.toContainText("王小明");
    await expect(page.locator("main")).not.toContainText("0912345678");
  });
});

// 後天：不管幾點執行，18:00 都還沒過。
function inTwoDays() {
  const date = new Date(Date.now() + 2 * 24 * 60 * 60 * 1000);
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Taipei" }).format(date);
}
