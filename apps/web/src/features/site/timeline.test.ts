import { describe, expect, test } from "vitest";

import { cashSuggestions } from "@/lib/cash";

import {
  firstFrameOf,
  kitchenFrames,
  otherTables,
  otherTickets,
  pendingOf,
  steps,
  tabletFrames,
  totalOf,
} from "./timeline";

describe("平板示範", () => {
  test("步驟依序出現，每一步都跳得到", () => {
    const order = tabletFrames.map((f) => steps.indexOf(f.step));
    expect(order).toEqual([...order].sort((a, b) => a - b));
    expect(steps.map(firstFrameOf)).not.toContain(-1);
  });

  test("顧客掃碼後先看菜單、選好才加入購物車，送出的就是購物車的內容", () => {
    const phone = tabletFrames.filter((f) => f.phone);
    expect(phone.map((f) => f.phone).filter((p, i, all) => p !== all[i - 1])).toEqual(["menu", "options", "cart", "sent"]);
    expect(phone.filter((f) => f.phone === "menu" || f.phone === "options").every((f) => f.cart.length === 0)).toBe(true);
    const sent = phone.findIndex((f) => f.phone === "sent");
    expect(phone[sent].lines).toEqual(phone[sent - 1].cart);
  });

  test("其他桌在現場標示的未上份數，和待出餐的訂單一致", () => {
    for (const { name, pending } of otherTables) {
      const tickets = otherTickets.filter((ticket) => ticket.table === name);
      expect([name, pendingOf(tickets.flatMap((ticket) => ticket.lines))]).toEqual([name, pending]);
    }
  });

  test("結帳預設就是現金，不用再按一次", () => {
    expect(tabletFrames.map((f) => f.tap)).not.toContain("cash");
  });

  test("收到的金額夠付，結帳前餐點都上完了", () => {
    const paid = tabletFrames.find((f) => f.paid)!;
    expect(Number(paid.received)).toBeGreaterThanOrEqual(totalOf(paid.lines));
    expect(pendingOf(paid.lines)).toBe(0);
  });

  test("收到的金額是快速按鈕之一，找零按過「知道了」才讓客人離席", () => {
    const paid = tabletFrames.find((f) => f.paid)!;
    expect(cashSuggestions(totalOf(paid.lines))).toContain(Number(paid.received));
    expect(paid.change).toBe(true);
    expect(tabletFrames.find((f) => f.dialog === "end")!.change).toBe(false);
  });

  test("最後桌子空出來，接回第一格不會跳", () => {
    const last = tabletFrames.at(-1)!;
    expect([last.screen, last.seated, last.dialog]).toEqual(["floor", false, undefined]);
  });
});

describe("內場示範", () => {
  test("上完的訂單先顯示完成再消失，沒上完的不會消失", () => {
    kitchenFrames.slice(1).forEach((frame, i) => {
      for (const ticket of kitchenFrames[i].tickets) {
        const kept = frame.tickets.some((t) => t.number === ticket.number);
        expect(kept).toBe(!ticket.done);
      }
    });
  });

  test("畫面放得下：同時最多三張訂單", () => {
    expect(Math.max(...kitchenFrames.map((f) => f.tickets.length))).toBeLessThanOrEqual(3);
  });

  test("已上的數量不會超過點的數量", () => {
    for (const line of kitchenFrames.flatMap((f) => f.tickets).flatMap((t) => t.lines)) {
      expect(line.served).toBeLessThanOrEqual(line.quantity);
    }
  });
});
