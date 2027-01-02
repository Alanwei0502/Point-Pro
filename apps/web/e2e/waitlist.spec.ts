import { expect, test } from "./record";
import { addTable, clockIn, createBrand, dialog, fill, hydrated, seatAtA1, setUpCounter } from "./support";

// 情境見 https://github.com/Alanwei0502/takotable/issues/248。
test("客滿時登記候位，空出桌子後叫號入座，不一定照順序", async ({ page }) => {
  const list = page.getByRole("list", { name: "候位" });
  const party = (name: string) => list.getByRole("listitem").filter({ hasText: name });

  await test.step("Given 只有一張桌子，而且有人坐", async () => {
    const brand = await createBrand(page, "e2e-wait");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    await seatAtA1(page);
  });

  await test.step("When 店員登記兩組客人，Then 各有號碼，依先後排列", async () => {
    await page.goto("/pos/floor");
    await page.getByRole("link", { name: "候位", exact: true }).click();
    await expect(page.getByText("目前沒有人候位。")).toBeVisible();
    for (const [name, partySize, phone] of [["陳小姐", "4", "0912-345-678"], ["林先生", "2", ""]]) {
      const join = page.getByRole("button", { name: "登記候位" });
      await hydrated(join);
      await join.click();
      const box = page.getByRole("dialog");
      await fill(box, { partySize, name, phone });
      await box.getByRole("button", { name: "登記", exact: true }).click();
      await expect(box).toBeHidden();
    }
    await expect(list.getByRole("listitem")).toHaveText([/#1陳小姐4 位.*等了 0 分鐘.*0912-345-678/, /#2林先生2 位/]);
  });

  await test.step("When 先叫兩位的客人，Then 標示已叫號，下一步變成入座", async () => {
    const call = party("林先生").getByRole("button", { name: "叫號：#2 林先生" });
    await hydrated(call);
    await call.click();
    await expect(party("林先生")).toContainText("已叫號 0 分鐘");
    await expect(party("陳小姐")).not.toContainText("已叫號");
  });

  await test.step("When 桌子還有人坐，Then 選桌時不能選，客人仍然在候位", async () => {
    await party("林先生").getByRole("link", { name: "入座：#2 林先生" }).click();
    await expect(page.getByRole("heading", { name: "候位客人入座" })).toBeVisible();
    await expect(page.getByRole("spinbutton", { name: "人數" })).toHaveValue("2");
    await expect(page.getByRole("checkbox", { name: /A1/ })).toBeDisabled();
  });

  await test.step("When 上一組離席，候位的客人入座，Then 離開清單並開始用餐", async () => {
    await page.goto("/pos/floor");
    await page.getByRole("link", { name: /^A1/ }).first().click();
    const leave = page.getByRole("button", { name: "離席" });
    await hydrated(leave);
    await dialog(page, "離席", {});
    await page.goto("/pos/floor");
    await page.getByRole("link", { name: "候位（2 組）" }).click();
    await party("林先生").getByRole("link", { name: "入座：#2 林先生" }).click();
    await page.getByRole("group", { name: /桌位/ }).getByText("A1").click();
    await page.getByRole("button", { name: "入座" }).click();
    await expect(page.getByRole("heading", { name: "A1" })).toBeVisible();
    await page.goto("/pos/waitlist");
    await expect(list.getByRole("listitem")).toHaveText([/陳小姐/]);
  });

  await test.step("When 另一組不等了，店員移除，Then 清單是空的", async () => {
    const remove = page.getByRole("button", { name: "移除：#1 陳小姐" });
    await hydrated(remove);
    await remove.click();
    await page.getByRole("dialog").getByRole("button", { name: "移除" }).click();
    await expect(page.getByText("目前沒有人候位。")).toBeVisible();
  });
});
