import { describe, expect, it } from "vitest";

import { bookable, type Day, freeTables, holdOf, lateness, momentOf, peopleAt, periodFrom, type Reservation, startTime, timesOf } from "./day";

const at = (clock: string) => `2027-01-08T${clock}:00+08:00`;
const utc = (clock: string) => new Date(at(clock)).toISOString();

const table = (id: string, capacity: number) => ({
  id,
  name: id,
  capacity,
  onlineBookable: true,
  placement: { x: 0, y: 0, width: 1, height: 1, shape: "rectangle" as const },
});

const reservation = (id: string, start: string, end: string, partySize: number): Reservation => ({
  id,
  status: "confirmed",
  startsAt: utc(start),
  endsAt: utc(end),
  partySize,
  name: id,
  phone: "",
  note: "",
  tables: [],
  pastVisits: 0,
  pastNoShows: 0,
});

const hold = (tableId: string, r: Reservation) => ({
  tableId,
  startsAt: r.startsAt,
  endsAt: r.endsAt,
  partySize: r.partySize,
  reservationId: r.id,
});

const early = reservation("early", "18:00", "19:30", 6);
const late = reservation("late", "19:30", "21:00", 2);

const day: Day = {
  date: "2027-01-08",
  timeZone: "Asia/Taipei",
  now: at("09:00"),
  bookableFrom: at("08:30"),
  diningMinutes: 90,
  slots: ["18:00", "18:30", "19:00", "19:30"].map(at),
  plan: { columns: 8, rows: 6, fixtures: [] },
  tables: [table("A1", 2), table("A2", 4)],
  holds: [hold("A1", early), hold("A2", early), hold("A2", late)],
  reservations: [early, late],
  week: [],
};

const free = (start: string, editing?: Reservation) =>
  freeTables(day, periodFrom(day, at(start), editing), editing).map((t) => t.id);

describe("一天的訂位", () => {
  it("用餐時間會碰到下一組的桌子不算空桌", () => {
    expect(free("18:30")).toEqual([]);
    expect(free("19:30")).toEqual(["A1"]);
    expect(holdOf(day, "A2", periodFrom(day, at("19:00")))?.reservationId).toBe("early");
  });

  it("修改訂位時，自己的桌子可以選", () => {
    expect(free("18:00", early)).toEqual(["A1", "A2"]);
    expect(free("18:30", early)).toEqual(["A1"]); // 晚半小時會碰到 A2 的下一組
  });

  it("上一組坐超時，修改時仍然可以留在原桌，換時間就不行", () => {
    const overdue = { tableId: "A1", startsAt: at("17:30"), endsAt: at("20:00"), partySize: 2, visitId: "visit" };
    const crowded = { ...day, holds: [...day.holds, overdue] };
    const freeAt = (start: string) => freeTables(crowded, periodFrom(crowded, at(start), early), early).map((t) => t.id);
    expect(freeAt("18:00")).toEqual(["A1", "A2"]);
    expect(freeAt("18:30")).toEqual([]);
  });

  describe("客人遲到，訂位時間已經過了 20 分鐘", () => {
    const booked = reservation("booked", "18:00", "19:30", 2);
    const left = { tableId: "A2", startsAt: at("16:30"), endsAt: at("18:10"), partySize: 4, visitId: "left" };
    const now: Day = { ...day, now: at("18:20"), holds: [left, hold("A1", booked)], reservations: [booked] };
    const freeAt = (start: string, d = now) => freeTables(d, periodFrom(d, at(start), booked), booked).map((t) => t.id);

    it("可以換到剛空出來的桌子", () => {
      expect(freeAt("18:00")).toEqual(["A1", "A2"]);
    });

    it("還沒離席，或結束之前有下一組，就不能換", () => {
      expect(freeAt("18:00", { ...now, holds: [{ ...left, endsAt: at("19:00") }, hold("A1", booked)] })).toEqual(["A1"]);
      const next = reservation("next", "19:00", "20:30", 4);
      expect(freeAt("18:00", { ...now, holds: [...now.holds, hold("A2", next)] })).toEqual(["A1"]);
    });

    it("訂位還沒開始，或已經過了結束時間，整段時間都要空著", () => {
      expect(freeAt("18:00", { ...now, now: at("17:00") })).toEqual(["A1"]);
      expect(freeAt("18:00", { ...now, now: at("19:40") })).toEqual(["A1"]);
      // 訂位之前就會離開的客人不影響。
      const before = { ...now, now: at("17:00"), holds: [{ ...left, endsAt: at("17:50") }, hold("A1", booked)] };
      expect(freeAt("18:00", before)).toEqual(["A1", "A2"]);
    });

    it("換過去之後，座位圖上那張桌子是這組客人的，不是已經離開的", () => {
      const moved = { ...now, holds: [left, { ...hold("A2", booked), startsAt: at("18:20") }], now: at("18:25") };
      const period = periodFrom(moved, at("18:00"));
      expect(holdOf(moved, "A2", period)?.reservationId).toBe("booked");
      expect(momentOf(moved, period)).toBe(Date.parse(at("18:25")));
      expect(holdOf(now, "A2", period)?.visitId).toBe("left");
    });
  });

  it("併桌的客人只算一次人數，剛離開的不算", () => {
    expect(peopleAt(day, at("18:00"))).toBe(6);
    expect(peopleAt(day, at("19:30"))).toBe(2);
  });

  it("一開始看人最多的時間；今天營業中看現在", () => {
    expect(startTime(day, timesOf(day))).toBe(at("18:00"));
    expect(startTime({ ...day, now: at("19:10") }, timesOf(day))).toBe(at("19:00"));
    expect(startTime({ ...day, slots: [], reservations: [] }, [])).toBeUndefined();
  });

  it("不在時段裡的訂位也看得到，但只有它自己可以留在那個時間", () => {
    const odd = reservation("odd", "18:15", "19:45", 2);
    const changed = { ...day, reservations: [...day.reservations, odd] };
    expect(timesOf(changed)).toEqual([at("18:00"), odd.startsAt, at("18:30"), at("19:00"), at("19:30")]);
    expect(bookable(changed, odd.startsAt)).toBe(false);
    expect(bookable(changed, odd.startsAt, odd)).toBe(true);
  });

  it("已經過了的時段不能訂", () => {
    const evening = { ...day, bookableFrom: at("18:40") };
    expect(bookable(evening, at("18:30"))).toBe(false);
    expect(bookable(evening, at("19:00"))).toBe(true);
  });

  it("遲到與忘記處理", () => {
    expect(lateness(early, at("17:59"))).toBeUndefined();
    expect(lateness(early, at("18:12"))).toBe(12);
    expect(lateness(early, at("19:30"))).toBe("ended");
    expect(lateness({ ...early, status: "seated" }, at("18:12"))).toBeUndefined();
  });
});
