import { describe, expect, test } from "vitest";

import { boardOf, canClose, refusal } from "./board";
import type { Action, OfflineData, SavedRecord } from "./store";

const soup = (id: string, quantity = 1) => ({
  id, name: "貢丸湯", options: [], unitPrice: 50, note: "", quantity, servedQuantity: 0, cancelledQuantity: 0, version: 1, parts: [],
});
const data = {
  tables: [{ id: "a1", name: "A1", visitId: "v1" }, { id: "a2", name: "A2" }, { id: "a3", name: "A3", visitId: "v1" }],
  visits: [{ id: "v1", partySize: 2, seatedAt: "", serviceChargePercent: 10, paid: false, split: false, items: [soup("i1", 2)] }],
  takeouts: [{ id: "t1", number: 7, customerName: "林", createdAt: "", items: [soup("i2")] }],
} as unknown as OfflineData;

const line = (id: string, quantity = 1) => ({ id, itemId: "soup", name: "貢丸湯", options: [], unitPrice: 50, quantity, note: "", parts: [] });
let seq = 0;
const record = (action: Partial<Action>, status: SavedRecord["status"] = "waiting"): SavedRecord => ({
  id: `r${++seq}`, at: "", operator: "小陳", seq, where: "", status, ...action,
});
const seat = record({ id: "v2", seat: { tableIds: ["a2"], partySize: 3, serviceChargePercent: 0 } });
const party = (records: SavedRecord[], id: string) => boardOf(data, records).parties.get(id);

describe("目前的桌況", () => {
  test("沒有離線紀錄時就是存下來的資料", () => {
    expect(party([], "v1")).toMatchObject({ name: "A1、A3", charges: { subtotal: 100, serviceCharge: 10, total: 110 } });
    expect(party([], "t1")).toMatchObject({ name: "林", number: 7, takeout: true, charges: { total: 50 } });
  });

  test("斷網前已經點了餐，離線加點之後是兩次的合計", () => {
    expect(party([record({ order: { visitId: "v1", lines: [line("l1")] } })], "v1")?.charges.total).toBe(165);
  });

  test("離線入座、點餐、取消、收錢、離席", () => {
    const records = [seat];
    expect(boardOf(data, records).tables[1].visitId).toBe("v2");
    records.push(record({ order: { visitId: "v2", lines: [line("l1", 3)] } }), record({ cancel: { lineId: "l1", quantity: 1 } }));
    expect(party(records, "v2")).toMatchObject({ name: "A2", partySize: 3, paid: false, charges: { total: 100 } });
    records.push(record({ pay: { visitId: "v2", total: 100, serviceCharge: 0 } }));
    expect(party(records, "v2")?.paid).toBe(true);
    records.push(record({ close: { visitId: "v2" } }));
    expect(boardOf(data, records).tables[1].visitId).toBeUndefined();
    expect(party(records, "v2")).toBeUndefined();
  });

  test("離線的外帶，拿走之後消失", () => {
    const order = record({ id: "t2", order: { customerName: "王", lines: [line("l1")] } });
    expect(party([order], "t2")).toMatchObject({ name: "王", charges: { total: 50 } });
    expect(party([order, record({ close: { orderId: "t2" } })], "t2")).toBeUndefined();
  });

  test("上傳成功但還沒拿到新資料時，仍然看得到", () => {
    expect(party([record({ order: { visitId: "v1", lines: [line("l1")] } }, "sent")], "v1")?.items).toHaveLength(2);
  });

  test("資料裡已經有了就不重複加，仍然可以取消", () => {
    const again = boardOf(data, [
      record({ id: "v1", seat: { tableIds: ["a1"], partySize: 2, serviceChargePercent: 10 } }),
      record({ order: { visitId: "v1", lines: [line("i1", 2)] } }),
      record({ id: "t1", order: { customerName: "林", lines: [line("i2")] } }),
    ]);
    expect(again.parties.size).toBe(2);
    expect(again.parties.get("v1")?.items).toMatchObject([{ id: "i1", offline: true }]);
    expect(again.parties.get("t1")?.charges.total).toBe(50);
  });

  test("資料裡已經有的來客，再套用一次入座不會清掉點過的餐", () => {
    const again = record({ id: "v1", seat: { tableIds: ["a1"], partySize: 2, serviceChargePercent: 10 } });
    expect(party([again], "v1")?.charges.total).toBe(110);
  });

  test("伺服器不收的不算在畫面上", () => {
    expect(party([record({ pay: { visitId: "v1", total: 110, serviceCharge: 10 } }, "refused")], "v1")?.paid).toBe(false);
  });

  test("不會改到原本的資料", () => {
    const before = JSON.stringify(data);
    boardOf(data, [seat, record({ cancel: { lineId: "i1", quantity: 1 } }), record({ close: { visitId: "v1" } })]);
    expect(JSON.stringify(data)).toBe(before);
  });
});

describe("兩個分頁同時操作時，後面那一個不能做", () => {
  const ordered = [seat, record({ order: { visitId: "v2", lines: [line("l1", 2)] } })];
  const pay = (total: number) => record({ pay: { visitId: "v2", total, serviceCharge: 0 } });
  const check = (records: SavedRecord[], action: Partial<Action>, from = data) => refusal(boardOf(from, records), record(action));

  test.each<[string, SavedRecord[], Partial<Action>, string | undefined]>([
    ["空桌可以入座", [], { seat: seat.seat }, undefined],
    ["桌子剛被用了", [seat], { seat: seat.seat }, "table_occupied"],
    ["金額相同可以收錢", ordered, pay(100), undefined],
    ["另一個分頁剛加點，金額變了", ordered, pay(50), "total_changed"],
    ["已經收過錢", [...ordered, pay(100)], pay(100), "already_paid"],
    ["收錢之後不能取消", [...ordered, pay(100)], { cancel: { lineId: "l1", quantity: 1 } }, "already_paid"],
    ["收錢之後不能加點", [...ordered, pay(100)], { order: { visitId: "v2", lines: [line("l2")] } }, "already_paid"],
    ["取消的比點的多", ordered, { cancel: { lineId: "l1", quantity: 3 } }, "quantity_exceeded"],
    ["斷網前點的不能取消", [], { cancel: { lineId: "i1", quantity: 1 } }, "visit_ended"],
    ["沒付錢不能離席", ordered, { close: { visitId: "v2" } }, "visit_unpaid"],
    ["付完可以離席", [...ordered, pay(100)], { close: { visitId: "v2" } }, undefined],
    ["已經離席了", [seat, record({ close: { visitId: "v2" } })], { order: { visitId: "v2", lines: [line("l2")] } }, "visit_ended"],
    ["外帶隨時可以新增", [], { order: { customerName: "王", lines: [line("l2")] } }, undefined],
  ])("%s", (_, records, action, want) => {
    expect(check(records, action)).toBe(want);
  });

  test("正在拆帳的不能整桌結帳", () => {
    const split = { ...data, visits: [{ ...data.visits[0], split: true }] };
    expect(check([], { pay: { visitId: "v1", total: 110, serviceCharge: 10 } }, split)).toBe("bill_split");
  });
});

test("沒有點餐就走的不用結帳", () => {
  expect(canClose(party([seat], "v2")!)).toBe(true);
  expect(canClose(party([], "v1")!)).toBe(false);
});
